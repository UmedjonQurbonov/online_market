package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
)

// openShop - магазин A опубликован, отдаёт заказы обоими способами.
func openShop(t *testing.T) (s *shop, token, category string) {
	t.Helper()
	s = newShop(t)
	s.exec(t, "UPDATE stores SET published_at = now()")
	token = s.member(t, s.a, "owner")
	expectStatus(t, s.call(t, token, "PUT", checkoutPath(s.a), fullCheckout), 200)
	return s, token, addCategory(t, s, token, s.a, "Цемент", "")
}

// sell создаёт активный товар с остатком первого варианта.
func sell(t *testing.T, s *shop, token, category, stock string, changes fields) product {
	t.Helper()
	body := fields{"status": "active"}
	for name, value := range changes {
		body[name] = value
	}
	created := addProduct(t, s, token, s.a, category, body)
	expectStatus(t, s.call(t, token, "PUT", stockPath(s.a, created.Variants[0].ID), stockBody("0", stock)), 200)
	return created
}

type cart struct {
	Lines []struct {
		Problem, Available, Total string
		OldTotal                  string `json:"old_total"`
		Product                   *struct{ Choices []choiceResponse }
	}
	Valid                                       bool
	Method, Subtotal, Discount, Shipping, Total string
	Pickup, Delivery                            *struct{}
}

func cartBody(method string, pairs ...string) string {
	lines := []fields{}
	for i := 0; i < len(pairs); i += 2 {
		lines = append(lines, fields{"variant_id": pairs[i], "quantity": pairs[i+1]})
	}
	body := fields{"lines": lines, "method": nil}
	if method != "" {
		body["method"] = method
	}
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

func quoteCart(t *testing.T, s *shop, body string) cart {
	t.Helper()
	rec := post(t, s.router, "/public/stores/store-a/cart", body)
	var c cart
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != 200 {
		t.Fatalf("cart = %d %s", rec.Code, rec.Body)
	}
	return c
}

// summary записывает расчёт коротко: строки "проблема/доступно/итог/старый итог",
// затем суммы.
func (c cart) summary() string {
	var parts []string
	for _, line := range c.Lines {
		parts = append(parts, strings.Join([]string{line.Problem, line.Available, line.Total, line.OldTotal}, "/"))
	}
	return fmt.Sprintf("%s | %t %s-%s %s=%s", strings.Join(parts, " "), c.Valid, c.Subtotal, c.Discount, c.Shipping, c.Total)
}

func expectCart(t *testing.T, s *shop, body, want string) {
	t.Helper()
	if got := quoteCart(t, s, body).summary(); got != want {
		t.Errorf("%s:\n got %s\nwant %s", body, got, want)
	}
}

func TestQuoteCart(t *testing.T) {
	s, token, category := openShop(t)
	tile := sell(t, s, token, category, "10", fields{
		"name_ru": "Плитка", "name_tg": "Кошин", "unit": "m2", "min_quantity": "1.44", "quantity_step": "1.44",
		"variants": []fields{{"sku": "PL-1", "price": "33.33", "old_price": "40"}},
	})
	id := tile.Variants[0].ID
	// 2.88 × 33.33 = 95.9904, 2.88 × 40 = 115.2.
	expect(t, post(t, s.router, "/public/stores/store-a/cart", cartBody("delivery", id, "2.880")), 200,
		`{"lines":[{"variant_id":"`+id+`","quantity":"2.880","problem":null,"available":null,"product":{"id":"`+tile.ID+`","number":1,"name_ru":"Плитка","name_tg":"Кошин","sku":"PL-1",`+
			`"choices":[],"image":null,"unit":"m2","min_quantity":"1.44","quantity_step":"1.44","price":"33.33","old_price":"40.00"},"total":"95.99","old_total":"115.20"}],"valid":true,`+
			`"pickup":{"address_ru":"Рудаки, 1","address_tg":"Рӯдакӣ, 1"},"delivery":{"price":"15.50","terms_ru":"По городу","terms_tg":"Дар шаҳр"},"method":"delivery",`+
			`"subtotal":"95.99","discount":"19.21","shipping":"15.50","total":"111.49","currency":"TJS"}`)

	cement := sell(t, s, token, category, "5", nil).Variants[0].ID // 75.00 за штуку
	expectCart(t, s, cartBody("pickup", id, "1.44", cement, "2"), "//48.00/57.60 //150.00/ | true 198.00-9.60 =198.00")
	expectCart(t, s, cartBody("", id, "1.44"), "//48.00/57.60 | true 48.00-9.60 =48.00")
	expectCart(t, s, cartBody(""), " | false 0.00-0.00 =0.00")

	// Расчёт ничего не резервирует и не записывает.
	if n := s.count(t, "stock_reservations"); n != 0 {
		t.Errorf("%d reservations", n)
	}
}

// Проблема со строкой не мешает посчитать остальные, в суммы она не входит.
func TestQuoteCartProblems(t *testing.T) {
	s, token, category := openShop(t)
	cement := sell(t, s, token, category, "5", nil).Variants[0].ID
	cable := sell(t, s, token, category, "10", fields{
		"unit": "m", "min_quantity": "1.5", "quantity_step": "0.5", "variants": []fields{{"price": "2"}},
	}).Variants[0].ID
	dust := sell(t, s, token, category, "1", fields{
		"unit": "kg", "min_quantity": "0.001", "quantity_step": "0.001", "variants": []fields{{"price": "1"}},
	}).Variants[0].ID
	empty := addProduct(t, s, token, s.a, category, fields{"status": "active"}).Variants[0].ID
	draft := sell(t, s, token, category, "5", fields{"status": "draft"}).Variants[0].ID
	archived := sell(t, s, token, category, "5", fields{"status": "archived"}).Variants[0].ID
	ownerB := s.member(t, s.b, "owner")
	foreign := addProduct(t, s, ownerB, s.b, addCategory(t, s, ownerB, s.b, "Цемент", ""), fields{"status": "active"}).Variants[0].ID
	const unknown = "00000000-0000-7000-8000-000000000000"

	for _, c := range []struct{ id, quantity, want string }{
		{draft, "1", "unavailable///"}, {archived, "1", "unavailable///"}, {foreign, "1", "unavailable///"}, {unknown, "1", "unavailable///"},
		{cement, "", "invalid_quantity///"}, {cement, "0", "invalid_quantity///"}, {cement, "-1", "invalid_quantity///"}, {cement, "1.5", "invalid_quantity///"},
		{cement, "1,5", "invalid_quantity///"}, {cement, "1000001", "invalid_quantity///"}, {cable, "1", "invalid_quantity///"}, {cable, "1.7", "invalid_quantity///"},
		{dust, "0.001", "total_too_small///"},
		{cement, "6", "not_enough/5//"}, {empty, "1", "not_enough/0//"}, {cable, "10.5", "not_enough/10//"},
	} {
		expectCart(t, s, cartBody("delivery", c.id, c.quantity), c.want+" | false 0.00-0.00 15.50=15.50")
		if c.id != cement {
			expectCart(t, s, cartBody("", c.id, c.quantity, cement, "1"), c.want+" //75.00/ | false 75.00-0.00 =75.00")
		}
	}
	// О товаре, который не продаётся, не раскрывается ничего.
	if line := quoteCart(t, s, cartBody("", draft, "1")).Lines[0]; line.Product != nil {
		t.Errorf("draft is shown: %+v", line.Product)
	}

	// Доступное количество кратно шагу, а если не хватает на минимум - это ноль.
	for stock, want := range map[string]string{"4.7": "4.5", "1.5": "1.5", "1.4": "0"} {
		s.exec(t, "UPDATE stock SET on_hand = $1::numeric WHERE variant_id = $2", stock, cable)
		expectCart(t, s, cartBody("", cable, "5"), "not_enough/"+want+"// | false 0.00-0.00 =0.00")
	}
}

// Чужой резерв уменьшает доступное, а просроченный - уже нет: иначе покупатель
// видел бы «нет в наличии», хотя заказ бы прошёл.
func TestQuoteCartReservations(t *testing.T) {
	s, token, category := openShop(t)
	p := sell(t, s, token, category, "5", nil)
	id := p.Variants[0].ID
	s.exec(t, "UPDATE stock SET reserved = 3")
	s.exec(t, `INSERT INTO stock_reservations (tenant_id, product_id, variant_id, request_key, quantity, expires_at)
		VALUES ($1, $2, $3, 'k', 3, now() + interval '1 hour')`, s.a, p.ID, id)
	expectCart(t, s, cartBody("", id, "3"), "not_enough/2// | false 0.00-0.00 =0.00")
	expectCart(t, s, cartBody("", id, "2"), "//150.00/ | true 150.00-0.00 =150.00")
	s.exec(t, "UPDATE stock_reservations SET expires_at = now()")
	expectCart(t, s, cartBody("", id, "5"), "//375.00/ | true 375.00-0.00 =375.00")
	s.exec(t, "UPDATE stock_reservations SET status = 'released'")
	s.exec(t, "UPDATE stock SET reserved = 0")
	expectCart(t, s, cartBody("", id, "6"), "not_enough/5// | false 0.00-0.00 =0.00")
}

// Варианты одного товара отличаются значениями атрибутов, отличия идут по
// порядку категорий.
func TestQuoteCartChoices(t *testing.T) {
	s, token, clothes := openShop(t)
	shirts := addCategory(t, s, token, s.a, "Футболки", clothes)
	color := addAttribute(t, s, token, s.a, shirts, `{"type":"select","name_ru":"Цвет","name_tg":"Ранг","distinguishes_variants":true,"options":[{"name_ru":"Белый","name_tg":"Сафед"}]}`)
	size := addAttribute(t, s, token, s.a, clothes, choiceBody("Размер", "S", "M"))
	white := []string{color.ID, color.Options[0].ID}
	p := sell(t, s, token, shirts, "5", fields{"variants": []fields{
		{"price": "10", "values": pick(append(white, size.ID, size.Options[0].ID)...)},
		{"price": "20", "values": pick(append(white, size.ID, size.Options[1].ID)...)},
		{"price": "30", "values": pick(white...)},
	}})
	got := quoteCart(t, s, cartBody("", p.Variants[1].ID, "1", p.Variants[0].ID, "1", p.Variants[2].ID, "1"))
	want := [][]choiceResponse{
		{{"Размер", "", "M", ""}, {"Цвет", "Ранг", "Белый", "Сафед"}},
		{{"Размер", "", "S", ""}, {"Цвет", "Ранг", "Белый", "Сафед"}},
		{{"Цвет", "Ранг", "Белый", "Сафед"}},
	}
	for i, line := range got.Lines {
		if line.Product == nil || fmt.Sprint(line.Product.Choices) != fmt.Sprint(want[i]) {
			t.Errorf("line %d: %+v, want %v", i, line.Product, want[i])
		}
	}
	if got.Lines[1].Total != "10.00" || got.Lines[0].Problem != "not_enough" {
		t.Errorf("lines are mixed up: %s", got.summary())
	}
	// В корзине только один вариант товара из трёх.
	if line := quoteCart(t, s, cartBody("", p.Variants[0].ID, "1")).Lines[0]; fmt.Sprint(line.Product.Choices) != fmt.Sprint(want[1]) {
		t.Errorf("single variant: %+v", line.Product)
	}

	// Категорию перенесли, и атрибут ей больше не принадлежит: старое значение
	// хранится, но покупателю не показывается.
	tops := addCategory(t, s, token, s.a, "Майки", clothes)
	top := sell(t, s, token, tops, "5", fields{"variants": []fields{{"price": "10", "values": pick(size.ID, size.Options[0].ID)}}}).Variants[0].ID
	if line := quoteCart(t, s, cartBody("", top, "1")).Lines[0]; len(line.Product.Choices) != 1 {
		t.Errorf("before move: %+v", line.Product)
	}
	expectStatus(t, s.call(t, token, "PUT", categoriesPath(s.a)+"/"+tops, categoryBody("Майки", "", "")), 200)
	if line := quoteCart(t, s, cartBody("", top, "1")).Lines[0]; len(line.Product.Choices) != 0 {
		t.Errorf("after move: %+v", line.Product)
	}
}

func TestQuoteCartImage(t *testing.T) {
	s, token, category := openShop(t)
	p := sell(t, s, token, category, "5", nil)
	const first, main = "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"
	s.exec(t, `INSERT INTO product_images (tenant_id, id, product_id, position, width, height)
		VALUES ($1, $3, $2, 2, 10, 10), ($1, $4, $2, 1, 10, 10)`, s.a, p.ID, first, main)
	rec := post(t, s.router, "/public/stores/store-a/cart", cartBody("", p.Variants[0].ID, "1"))
	if want := `"thumb":"/files/stores/` + s.a + `/products/` + p.ID + `/` + main + `/thumb.webp"`; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("no %s in %s", want, rec.Body)
	}
}

// Способ, который магазин не предлагает, не выбирается, а без телефона магазин
// не принимает заказы совсем.
func TestQuoteCartMethods(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "5", nil).Variants[0].ID
	for _, c := range []struct {
		change                     string
		pickup, delivery           bool
		pickupTotal, deliveryTotal string
	}{
		{"phone = phone", true, true, "pickup 75.00", "delivery 90.50"},
		{"delivery_price_minor = 0", true, true, "pickup 75.00", "delivery 75.00"},
		{"delivery_enabled = false", true, false, "pickup 75.00", " 75.00"},
		{"delivery_enabled = true, pickup_enabled = false", false, true, " 75.00", "delivery 75.00"},
		{"phone = '', pickup_enabled = true", false, false, " 75.00", " 75.00"},
	} {
		s.exec(t, "UPDATE store_checkout SET "+c.change)
		pickup, delivery := quoteCart(t, s, cartBody("pickup", id, "1")), quoteCart(t, s, cartBody("delivery", id, "1"))
		if (pickup.Pickup != nil) != c.pickup || (pickup.Delivery != nil) != c.delivery {
			t.Errorf("%s: pickup %v, delivery %v", c.change, pickup.Pickup, pickup.Delivery)
		}
		if got := pickup.Method + " " + pickup.Total; got != c.pickupTotal {
			t.Errorf("%s: pickup = %q, want %q", c.change, got, c.pickupTotal)
		}
		if got := delivery.Method + " " + delivery.Total; got != c.deliveryTotal {
			t.Errorf("%s: delivery = %q, want %q", c.change, got, c.deliveryTotal)
		}
	}
	s.exec(t, "DELETE FROM store_checkout")
	if got := quoteCart(t, s, cartBody("pickup", id, "1")); got.Pickup != nil || got.Delivery != nil || got.Total != "75.00" {
		t.Errorf("no settings: %+v", got)
	}
}

func TestQuoteCartRequest(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "5", nil).Variants[0].ID
	many := func(n int) string {
		pairs := []string{}
		for i := range n {
			pairs = append(pairs, fmt.Sprintf("00000000-0000-7000-8000-%012d", i), "1")
		}
		return cartBody("", pairs...)
	}
	for body, code := range map[string]string{
		many(51):                       "invalid_cart",
		cartBody("", id, "1", id, "2"): "invalid_cart",
		cartBody("", id, "1", strings.ToUpper(id), "2"): "invalid_cart",
		cartBody("", "x", "1"):                          "invalid_cart",
		cartBody("courier", id, "1"):                    "invalid_request",
		`{"lines":[{"variant_id":"` + id + `","quantity":"1","price":"0.01"}],"method":null}`: "invalid_request",
		`{"lines":[],"method":null,"total":"1"}`:                                              "invalid_request",
		`{"lines":[{"variant_id":"` + id + `","quantity":1}],"method":null}`:                  "invalid_request",
		many(1000): "invalid_request",
	} {
		expect(t, post(t, s.router, "/public/stores/store-a/cart", body), 400, `{"code":"`+code+`"}`)
	}
	if got := quoteCart(t, s, many(50)); len(got.Lines) != 50 {
		t.Errorf("%d lines, want 50", len(got.Lines))
	}
	// Закрытый магазин не отличается от несуществующего.
	body := cartBody("", id, "1")
	for _, change := range []string{"published_at = NULL", "published_at = now(), status = 'suspended'"} {
		s.exec(t, "UPDATE stores SET "+change)
		expect(t, post(t, s.router, "/public/stores/store-a/cart", body), 404, notFound)
	}
	for _, slug := range []string{"unknown", "A", "%27%20OR%201=1"} {
		expect(t, post(t, s.router, "/public/stores/"+slug+"/cart", body), 404, notFound)
	}
	if rec := requestWithKey(t, s.router, "POST", "/public/stores/store-a/cart", body, "wrong"); rec.Code != 401 {
		t.Errorf("wrong key: %d", rec.Code)
	}
}

type brokenOrders struct{ Orders }

func (brokenOrders) Quote(context.Context, pgtype.UUID, []order.CartLine, order.Method) (order.Quote, error) {
	return order.Quote{}, errors.New("secret details")
}

func (brokenOrders) Create(context.Context, pgtype.UUID, order.Request, order.Input) (order.Created, error) {
	return order.Created{}, errors.New("secret details")
}

func TestQuoteCartDatabaseError(t *testing.T) {
	s, _, _ := openShop(t)
	router := NewRouter(Deps{DB: s.db.App, Stores: s.db.App, Orders: brokenOrders{}, InternalKey: testInternalKey})
	expect(t, post(t, router, "/public/stores/store-a/cart", cartBody("")), 500, `{"code":"internal"}`)
}
