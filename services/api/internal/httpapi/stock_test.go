package httpapi

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/stock"
)

func stockPath(storeID, variantID string) string {
	return "/admin/stores/" + storeID + "/variants/" + variantID + "/stock"
}

func stockBody(seen, onHand string) string {
	return `{"seen_on_hand":"` + seen + `","on_hand":"` + onHand + `"}`
}

func uuid(t *testing.T, text string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(text); err != nil {
		t.Fatal(err)
	}
	return id
}

func amount(t *testing.T, text string) decimal.Decimal {
	t.Helper()
	d, err := decimal.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// level возвращает "остаток/резерв" варианта прямо из базы.
func (s *shop) level(t *testing.T, variantID string) string {
	t.Helper()
	var level string
	err := s.db.Owner.QueryRow(t.Context(),
		`SELECT coalesce((SELECT on_hand::text || '/' || reserved::text FROM stock WHERE variant_id = $1), 'none')`, variantID).Scan(&level)
	if err != nil {
		t.Fatal(err)
	}
	return level
}

func TestStockFlow(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), productsPath(s.a)
	category := addCategory(t, s, token, s.a, "Цемент", "")
	created := addProduct(t, s, token, s.a, category, nil)
	variant := created.Variants[0].ID
	stocks := stock.NewService(s.db.App)
	storeA := uuid(t, s.a)

	expect(t, s.call(t, token, "PUT", stockPath(s.a, variant), stockBody("0", "10")), 200,
		`{"variant_id":"`+variant+`","on_hand":"10","reserved":"0","available":"10"}`)
	for _, tc := range []struct{ body, status, code string }{
		{stockBody("0", "5"), "409", "stock_changed"},
		{stockBody("10", "1.5"), "400", "invalid_stock"}, // мешки целые
		{stockBody("10", "-1"), "400", "invalid_stock"},
		{stockBody("10", "1000001"), "400", "invalid_stock"},
		{stockBody("10", "много"), "400", "invalid_stock"},
		{stockBody("", "1"), "400", "invalid_stock"},
		{`{"on_hand":"1","seen_on_hand":"10","reserved":"0"}`, "400", "invalid_request"},
	} {
		rec := s.call(t, token, "PUT", stockPath(s.a, variant), tc.body)
		if got := strings.TrimSpace(rec.Body.String()); got != `{"code":"`+tc.code+`"}` || rec.Code != map[string]int{"400": 400, "409": 409}[tc.status] {
			t.Errorf("%s: %d %s, want %s %s", tc.body, rec.Code, got, tc.status, tc.code)
		}
	}
	// Чужой и несуществующий вариант, роль без права.
	other := s.member(t, s.b, "owner")
	expect(t, s.call(t, other, "PUT", stockPath(s.b, variant), stockBody("10", "0")), 404, notFound)
	expect(t, s.call(t, token, "PUT", stockPath(s.a, missingID), stockBody("0", "1")), 404, notFound)
	expect(t, s.call(t, token, "PUT", stockPath(s.a, "x"), stockBody("0", "1")), 404, notFound)
	expect(t, s.call(t, s.member(t, s.a, "analyst"), "PUT", stockPath(s.a, variant), stockBody("10", "0")), 403, `{"code":"forbidden"}`)
	if got := s.level(t, variant); got != "10.000/0.000" {
		t.Fatalf("level = %s", got)
	}

	// Сохранение товара остаток не трогает и показывает его.
	update := productBody(category, fields{"version": 1, "variants": []fields{{"id": variant, "price": "80"}}})
	if got := s.call(t, token, "PUT", path+"/"+created.ID, update).Body.String(); !strings.Contains(got, `"on_hand":"10","reserved":"0"`) {
		t.Errorf("update = %s", got)
	}

	// Резерв уменьшает доступное, остаток ниже резерва записать нельзя.
	if err := stocks.Reserve(t.Context(), storeA, "order-1", []stock.Line{{VariantID: uuid(t, variant), Quantity: amount(t, "4")}}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	expect(t, s.call(t, token, "PUT", stockPath(s.a, variant), stockBody("10", "3")), 409, `{"code":"stock_below_reserved"}`)
	expect(t, s.call(t, token, "PUT", stockPath(s.a, variant), stockBody("10", "4")), 200,
		`{"variant_id":"`+variant+`","on_hand":"4","reserved":"4","available":"0"}`)

	// Пока есть остаток, единицу не сменить. Вариант с резервом не удалить.
	unit := productBody(category, fields{"version": 2, "unit": "kg", "variants": []fields{{"id": variant, "price": "80"}}})
	expect(t, s.call(t, token, "PUT", path+"/"+created.ID, unit), 409, `{"code":"unit_in_use"}`)
	replaced := productBody(category, fields{"version": 2, "variants": []fields{{"price": "80"}}})
	expect(t, s.call(t, token, "PUT", path+"/"+created.ID, replaced), 409, `{"code":"variant_reserved"}`)
	expect(t, s.call(t, token, "DELETE", path+"/"+created.ID, ""), 409, `{"code":"variant_reserved"}`)

	if err := stocks.Release(t.Context(), storeA, "order-1"); err != nil {
		t.Fatal(err)
	}
	expect(t, s.call(t, token, "PUT", path+"/"+created.ID, unit), 409, `{"code":"unit_in_use"}`) // остаток 4
	expectStatus(t, s.call(t, token, "PUT", stockPath(s.a, variant), stockBody("4", "0")), 200)
	expectStatus(t, s.call(t, token, "PUT", path+"/"+created.ID, unit), 200)
	expect(t, s.call(t, token, "DELETE", path+"/"+created.ID, ""), 204, "")
	if n := s.count(t, "stock") + s.count(t, "stock_reservations"); n != 0 {
		t.Errorf("%d stock rows left", n)
	}

	var changes []string
	for _, entry := range auditLog(t, s.db) {
		if strings.Contains(entry, "stock.update") {
			changes = append(changes, entry[strings.Index(entry, "{"):])
		}
	}
	if want := []string{
		`{"on_hand": {"new": "10", "old": "0"}}`, `{"on_hand": {"new": "4", "old": "10"}}`, `{"on_hand": {"new": "0", "old": "4"}}`,
	}; strings.Join(changes, "\n") != strings.Join(want, "\n") {
		t.Errorf("audit:\n%s", strings.Join(changes, "\n"))
	}
}

func TestReservations(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	category := addCategory(t, s, token, s.a, "Плитка", "")
	tile := addProduct(t, s, token, s.a, category, fields{"unit": "m2", "min_quantity": "1.44", "quantity_step": "1.44"}).Variants[0].ID
	bag := addProduct(t, s, token, s.a, category, fields{"name_ru": "Клей"}).Variants[0].ID
	expectStatus(t, s.call(t, token, "PUT", stockPath(s.a, tile), stockBody("0", "10")), 200)
	expectStatus(t, s.call(t, token, "PUT", stockPath(s.a, bag), stockBody("0", "3")), 200)
	stocks := stock.NewService(s.db.App)
	ctx, storeA, later := t.Context(), uuid(t, s.a), time.Now().Add(time.Hour)
	line := func(id, q string) stock.Line { return stock.Line{VariantID: uuid(t, id), Quantity: amount(t, q)} }

	for _, tc := range []struct {
		key   string
		lines []stock.Line
	}{
		{"", []stock.Line{line(bag, "1")}},
		{strings.Repeat("k", 101), []stock.Line{line(bag, "1")}},
		{"k", nil},
		{"k", []stock.Line{line(tile, "1")}},  // не кратно 1,44
		{"k", []stock.Line{line(tile, "0")}},  // меньше минимума
		{"k", []stock.Line{line(bag, "1.5")}}, // мешки целые
		{"k", []stock.Line{line(bag, "1"), line(bag, "1")}},
	} {
		if err := stocks.Reserve(ctx, storeA, tc.key, tc.lines, later); !errors.Is(err, stock.ErrInvalidReservation) {
			t.Errorf("%q %v: %v", tc.key, tc.lines, err)
		}
	}
	// Всё или ничего: клея не хватает, плитка тоже не резервируется.
	err := stocks.Reserve(ctx, storeA, "order-1", []stock.Line{line(tile, "2.88"), line(bag, "4")}, later)
	var notEnough *stock.NotEnoughError
	if !errors.As(err, &notEnough) || notEnough.VariantID != uuid(t, bag) {
		t.Fatalf("reserve = %v", err)
	}
	if got := s.level(t, tile) + " " + s.level(t, bag); got != "10.000/0.000 3.000/0.000" {
		t.Errorf("after failed reserve: %s", got)
	}
	// Повторная обработка того же запроса не резервирует дважды.
	for range 2 {
		if err := stocks.Reserve(ctx, storeA, "order-1", []stock.Line{line(bag, "3"), line(tile, "2.88")}, later); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.level(t, tile) + " " + s.level(t, bag); got != "10.000/2.880 3.000/3.000" {
		t.Errorf("after reserve: %s", got)
	}
	if err := stocks.Reserve(ctx, storeA, "order-2", []stock.Line{line(bag, "1")}, later); !errors.Is(err, stock.ErrNotEnough) {
		t.Errorf("nothing available: %v", err)
	}
	// Чужой магазин варианта не видит.
	if err := stocks.Reserve(ctx, uuid(t, s.b), "order-3", []stock.Line{line(bag, "1")}, later); !errors.Is(err, stock.ErrNotFound) {
		t.Errorf("foreign store: %v", err)
	}

	// Списание - один раз, после него освобождать нечего.
	for range 2 {
		if err := stocks.Complete(ctx, storeA, "order-1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := stocks.Release(ctx, storeA, "order-1"); err != nil {
		t.Fatal(err)
	}
	if got := s.level(t, tile) + " " + s.level(t, bag); got != "7.120/0.000 0.000/0.000" {
		t.Errorf("after complete: %s", got)
	}

	// Просроченный резерв освобождается, действующий остаётся.
	if err := stocks.Reserve(ctx, storeA, "old", []stock.Line{line(tile, "1.44")}, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := stocks.Reserve(ctx, storeA, "new", []stock.Line{line(tile, "1.44")}, later); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{1, 0} { // второй раз освобождать нечего
		count, err := stocks.ReleaseExpired(ctx, storeA, time.Now())
		if err != nil || count != want {
			t.Errorf("release expired = %d %v, want %d", count, err, want)
		}
	}
	if got := s.level(t, tile); got != "7.120/1.440" {
		t.Errorf("after expiry: %s", got)
	}
	if n := s.count(t, "stock_reservations WHERE status = 'released'"); n != 1 {
		t.Errorf("%d released", n)
	}
}

// Критерий этапа 5: 50 одновременных резервов при остатке 10 дают ровно 10
// успешных.
func TestParallelReservations(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	variant := addProduct(t, s, token, s.a, addCategory(t, s, token, s.a, "Цемент", ""), nil).Variants[0].ID
	expectStatus(t, s.call(t, token, "PUT", stockPath(s.a, variant), stockBody("0", "10")), 200)
	stocks := stock.NewService(s.db.App)
	line := []stock.Line{{VariantID: uuid(t, variant), Quantity: amount(t, "1")}}

	var wg sync.WaitGroup
	var mu sync.Mutex
	results := map[string]int{}
	for i := range 50 {
		wg.Go(func() {
			err := stocks.Reserve(t.Context(), uuid(t, s.a), "order-"+string(rune('A'+i)), line, time.Now().Add(time.Hour))
			result := "ok"
			if err != nil {
				result = err.Error()
				if errors.Is(err, stock.ErrNotEnough) {
					result = "not enough"
				}
			}
			mu.Lock()
			results[result]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if results["ok"] != 10 || results["not enough"] != 40 {
		t.Errorf("results = %v", results)
	}
	if got := s.level(t, variant); got != "10.000/10.000" {
		t.Errorf("level = %s", got)
	}

	// Два сотрудника видели один остаток: записывается только первый.
	codes := make(chan int, 2)
	for _, value := range []string{"20", "30"} {
		wg.Go(func() { codes <- s.call(t, token, "PUT", stockPath(s.a, variant), stockBody("10", value)).Code })
	}
	wg.Wait()
	close(codes)
	got := []int{<-codes, <-codes}
	if got[0]+got[1] != 200+409 {
		t.Errorf("parallel set = %v", got)
	}
}
