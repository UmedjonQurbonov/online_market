package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func adminOrders(storeID string) string { return "/admin/stores/" + storeID + "/orders" }

func statusBody(from, to, reason string) string {
	encoded, _ := json.Marshal(fields{"from": from, "to": to, "reason": reason})
	return string(encoded)
}

// placeOrder создаёт заказ на количество quantity одного варианта по 75.00 и
// возвращает его ID.
func (s *shop) placeOrder(t *testing.T, n int, variantID, quantity, total string, changes fields) string {
	t.Helper()
	body := fields{"lines": []fields{{"variant_id": variantID, "quantity": quantity}}, "total": total, "phone": fmt.Sprintf("9000000%02d", n)}
	for name, value := range changes {
		body[name] = value
	}
	rec := s.order(t, guest(byte(n)), key(n), orderBody(variantID, body))
	var created createdOrderResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 201 {
		t.Fatalf("order = %d %s", rec.Code, rec.Body)
	}
	var id string
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT id::text FROM orders WHERE tenant_id = $1 AND number = $2", s.a, created.Number).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// orderCard - карточка заказа. Количество из JSON не читается, поэтому строки
// описаны отдельно.
type orderCard struct {
	orderResponse
	Lines []struct{ Price string } `json:"lines"`
}

func decodeOrder(t *testing.T, rec *httptest.ResponseRecorder) orderCard {
	t.Helper()
	var o orderCard
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != 200 {
		t.Fatalf("order = %d %s", rec.Code, rec.Body)
	}
	return o
}

func (s *shop) setStatus(t *testing.T, token, id, from, to string) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, token, "POST", adminOrders(s.a)+"/"+id+"/status", statusBody(from, to, ""))
}

func TestStaffOrderCard(t *testing.T) {
	s, token, category := openShop(t)
	size := addAttribute(t, s, token, s.a, category, choiceBody("Размер", "S"))
	p := sell(t, s, token, category, "10", fields{"name_ru": "Футболка", "name_tg": "Курта", "variants": []fields{
		{"sku": "T-1", "price": "75", "old_price": "100", "values": pick(size.ID, size.Options[0].ID)},
	}})
	id := s.placeOrder(t, 1, p.Variants[0].ID, "2", "165.50", fields{"method": "delivery", "address": "Айни, 5", "landmark": "У рынка", "comment": "Вечером", "lang": "tg"})
	s.exec(t, "UPDATE orders SET created_at = '2026-12-15T10:00:00Z'")
	s.exec(t, "UPDATE order_status_history SET created_at = '2026-12-15T10:00:00Z'")
	s.exec(t, "UPDATE stock_reservations SET expires_at = '2100-01-01T00:00:00Z'")
	want := `{"id":"` + id + `","number":1001,"status":"new","created_at":"2026-12-15T10:00:00Z","customer_name":"Фирдавс","customer_phone":"+992900000001",` +
		`"method":"delivery","total":"165.50","currency":"TJS","line_count":1,"reserve_expired":false`
	card := want + `,"comment":"Вечером","lang":"tg","address":"Айни, 5","landmark":"У рынка","subtotal":"150.00","discount":"50.00","shipping":"15.50",` +
		`"reserved_until":"2100-01-01T00:00:00Z","lines":[{"position":1,"product_id":"` + p.ID + `","name_ru":"Футболка","name_tg":"Курта","sku":"T-1",` +
		`"choices":[{"name_ru":"Размер","name_tg":"","value_ru":"S","value_tg":""}],"unit":"piece","quantity":"2","price":"75.00","old_price":"100.00","total":"150.00"}],` +
		`"history":[{"old_status":null,"new_status":"new","reason":"","user_phone":null,"created_at":"2026-12-15T10:00:00Z"}],"related":[]}`

	// Время база отдаёт в поясе сервера, поэтому сравнивается момент, а не запись.
	utc := func(rec *httptest.ResponseRecorder) string {
		t.Helper()
		var o any
		if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return normalizeTimes(t, o)
	}
	expected := func(text string) string {
		t.Helper()
		var o any
		if err := json.Unmarshal([]byte(text), &o); err != nil {
			t.Fatal(err)
		}
		return normalizeTimes(t, o)
	}
	if got := utc(s.call(t, token, "GET", adminOrders(s.a)+"/"+id, "")); got != expected(card) {
		t.Errorf("card:\n got %s\nwant %s", got, expected(card))
	}
	if got := utc(s.call(t, token, "GET", adminOrders(s.a), "")); got != expected(`{"orders":[`+want+`}],"next_cursor":null}`) {
		t.Errorf("list: %s", got)
	}
}

// normalizeTimes записывает JSON с временем в UTC и ключами по алфавиту.
func normalizeTimes(t *testing.T, value any) string {
	t.Helper()
	var walk func(v any) any
	walk = func(v any) any {
		switch v := v.(type) {
		case map[string]any:
			for name := range v {
				v[name] = walk(v[name])
			}
		case []any:
			for i := range v {
				v[i] = walk(v[i])
			}
		case string:
			if moment, err := time.Parse(time.RFC3339Nano, v); err == nil {
				return moment.UTC().Format(time.RFC3339Nano)
			}
		}
		return v
	}
	encoded, err := json.Marshal(walk(value))
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// Полный путь заказа: резерв бессрочный, затем списание, история и аудит-лог.
func TestOrderStatuses(t *testing.T) {
	s, token, category := openShop(t)
	manager := s.member(t, s.a, "manager")
	variant := sell(t, s, token, category, "10", nil).Variants[0].ID
	id := s.placeOrder(t, 1, variant, "3", "225.00", nil)
	const links = "SELECT round(extract(epoch FROM expires_at - now()) / 86400) AS days FROM order_links"

	confirmed := decodeOrder(t, s.setStatus(t, manager, id, "new", "confirmed"))
	if confirmed.Status != "confirmed" || confirmed.ReservedUntil != nil || confirmed.ReserveExpired {
		t.Errorf("confirmed = %+v", confirmed)
	}
	if got := s.level(t, variant) + s.row(t, "SELECT status, expires_at FROM stock_reservations"); got != `10.000/3.000[{"status":"active","expires_at":null}]` {
		t.Errorf("after confirm: %s", got)
	}
	// Подтверждённый заказ резерв не теряет, даже когда создают другой.
	s.placeOrder(t, 2, variant, "7", "525.00", nil)
	expectConflict(t, s.order(t, guest(3), key(3), orderBody(variant, nil)), "cart_changed", "not_enough/0// | false 0.00-0.00 =0.00")

	if got := decodeOrder(t, s.setStatus(t, token, id, "confirmed", "ready")); got.Status != "ready" {
		t.Errorf("ready = %s", got.Status)
	}
	if got := s.row(t, links+" WHERE order_id = '"+id+"'"); got != `[{"days":null}]` {
		t.Errorf("open order link: %s", got)
	}
	done := decodeOrder(t, s.setStatus(t, manager, id, "ready", "completed"))
	if got := s.level(t, variant); got != "7.000/7.000" {
		t.Errorf("after complete: %s", got)
	}
	if got := s.row(t, links+" WHERE order_id = '"+id+"'"); got != `[{"days":30}]` {
		t.Errorf("closed order link: %s", got)
	}
	var history []string
	for _, event := range done.History {
		old, phone := "-", "-"
		if event.OldStatus != nil {
			old = string(*event.OldStatus)
		}
		if event.UserPhone != nil {
			phone = *event.UserPhone
		}
		history = append(history, old+">"+string(event.NewStatus)+" "+phone)
	}
	// openShop создаёт владельца первым, менеджер второй.
	if got := strings.Join(history, ", "); got != "->new -, new>confirmed +992918000002, confirmed>ready +992918000001, ready>completed +992918000002" {
		t.Errorf("history = %s", got)
	}
	var audit []string
	for _, entry := range auditLog(t, s.db) {
		if strings.Contains(entry, "order.status") {
			audit = append(audit, entry[strings.Index(entry, "{"):])
		}
	}
	if got := strings.Join(audit, " "); got != `{"status": {"new": "confirmed", "old": "new"}} {"status": {"new": "ready", "old": "confirmed"}} {"status": {"new": "completed", "old": "ready"}}` {
		t.Errorf("audit = %s", got)
	}
}

func TestCancelOrder(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "10", nil).Variants[0].ID
	path := adminOrders(s.a) + "/"
	for i, steps := range [][]string{{"new"}, {"new", "confirmed"}, {"new", "confirmed", "ready"}} {
		id := s.placeOrder(t, i+1, variant, "4", "300.00", nil)
		for j := 1; j < len(steps); j++ {
			expectStatus(t, s.setStatus(t, token, id, steps[j-1], steps[j]), 200)
		}
		last := steps[len(steps)-1]
		cancelled := decodeOrder(t, s.call(t, token, "POST", path+id+"/status", statusBody(last, "cancelled", " Не дозвонились\r\nдва раза ")))
		if event := cancelled.History[len(cancelled.History)-1]; event.Reason != "Не дозвонились\nдва раза" || cancelled.Status != "cancelled" {
			t.Errorf("cancelled = %+v", cancelled)
		}
		if got := s.level(t, variant); got != "10.000/0.000" {
			t.Errorf("after cancel from %s: %s", last, got)
		}
	}
	if n := s.count(t, "order_links WHERE expires_at > now() + interval '29 days'"); n != 3 {
		t.Errorf("%d links expire", n)
	}
	for _, entry := range auditLog(t, s.db) {
		if strings.Contains(entry, "дозвон") {
			t.Errorf("reason in the audit log: %s", entry)
		}
	}

	id := s.placeOrder(t, 9, variant, "1", "75.00", nil)
	for _, c := range []struct{ from, to, reason, code string }{
		{"new", "cancelled", strings.Repeat("я", 501), "invalid_reason"},
		{"new", "cancelled", "a\x00b", "invalid_reason"},
		{"new", "confirmed", "x", "invalid_reason"},
		{"new", "new", "", "invalid_status"},
		{"new", "ready", "", "invalid_status"},
		{"new", "completed", "", "invalid_status"},
		{"confirmed", "new", "", "invalid_status"},
		{"ready", "confirmed", "", "invalid_status"},
		{"completed", "cancelled", "", "invalid_status"},
		{"cancelled", "new", "", "invalid_status"},
		{"", "confirmed", "", "invalid_status"},
		{"new", "paid", "", "invalid_status"},
	} {
		expect(t, s.call(t, token, "POST", path+id+"/status", statusBody(c.from, c.to, c.reason)), 400, `{"code":"`+c.code+`"}`)
	}
	expect(t, s.call(t, token, "POST", path+id+"/status", `{"from":"new","to":"confirmed"}x`), 400, `{"code":"invalid_request"}`)
	// Сотрудник видел старый статус.
	for _, from := range []string{"confirmed", "ready"} {
		expect(t, s.setStatus(t, token, id, from, "cancelled"), 409, `{"code":"order_changed"}`)
	}
	expectStatus(t, s.call(t, token, "POST", path+id+"/status", statusBody("new", "cancelled", strings.Repeat("я", 500))), 200)
	expect(t, s.setStatus(t, token, id, "new", "cancelled"), 409, `{"code":"order_changed"}`)
}

// Резерв истёк: при подтверждении товар резервируется заново, а если его не
// хватает, сервер называет строки и ничего не меняет.
func TestConfirmAfterExpiry(t *testing.T) {
	s, token, category := openShop(t)
	first := sell(t, s, token, category, "5", nil)
	a, b := first.Variants[0].ID, sell(t, s, token, category, "5", nil).Variants[0].ID
	id := s.placeOrder(t, 1, a, "", "600.00", fields{"lines": []fields{{"variant_id": b, "quantity": "4"}, {"variant_id": a, "quantity": "4"}}})
	path := adminOrders(s.a) + "/" + id
	s.exec(t, "UPDATE stock_reservations SET expires_at = now()")
	if o := decodeOrder(t, s.call(t, token, "GET", path, "")); !o.ReserveExpired || o.ReservedUntil != nil || o.Status != "new" {
		t.Errorf("expired = %+v", o)
	}
	if got := s.call(t, token, "GET", adminOrders(s.a), "").Body.String(); !strings.Contains(got, `"reserve_expired":true`) {
		t.Errorf("list = %s", got)
	}

	// Товар забрал другой заказ.
	other := s.placeOrder(t, 2, a, "3", "225.00", nil)
	expect(t, s.setStatus(t, token, id, "new", "confirmed"), 409, `{"code":"not_enough_stock","shortages":[{"position":2,"available":"2"}]}`)
	if got := s.level(t, a) + " " + s.level(t, b); got != "5.000/3.000 5.000/0.000" {
		t.Errorf("after shortage: %s", got)
	}
	if o := decodeOrder(t, s.call(t, token, "GET", path, "")); o.Status != "new" || len(o.History) != 1 {
		t.Errorf("after shortage: %+v", o)
	}
	expectStatus(t, s.setStatus(t, token, other, "new", "cancelled"), 200)
	expectStatus(t, s.setStatus(t, token, id, "new", "confirmed"), 200)
	if got := s.level(t, a) + " " + s.level(t, b) + s.row(t, "SELECT count(*) AS n FROM stock_reservations WHERE status = 'active' AND expires_at IS NULL"); got != `5.000/4.000 5.000/4.000[{"n":2}]` {
		t.Errorf("after confirm: %s", got)
	}
	expectStatus(t, s.setStatus(t, token, id, "confirmed", "completed"), 200)
	if got := s.level(t, a) + " " + s.level(t, b); got != "1.000/0.000 1.000/0.000" {
		t.Errorf("after complete: %s", got)
	}

	// Минимум и шаг могли измениться после заказа, это подтверждению не мешает.
	third := s.placeOrder(t, 3, a, "1", "75.00", nil)
	s.exec(t, "UPDATE stock_reservations SET expires_at = now() WHERE status = 'active'")
	s.exec(t, "UPDATE products SET min_quantity = 10, quantity_step = 10")
	expectStatus(t, s.setStatus(t, token, third, "new", "confirmed"), 200)
	expectStatus(t, s.setStatus(t, token, third, "confirmed", "cancelled"), 200)
	s.exec(t, "UPDATE products SET min_quantity = 1, quantity_step = 1")

	// Другая единица - другое количество: 1 штука не превращается в 1 кг.
	fourth := s.placeOrder(t, 4, a, "1", "75.00", nil)
	s.exec(t, "UPDATE stock_reservations SET expires_at = now() WHERE status = 'active'")
	s.exec(t, "UPDATE products SET unit = 'kg'")
	const none = `{"code":"not_enough_stock","shortages":[{"position":1,"available":"0"}]}`
	expect(t, s.setStatus(t, token, fourth, "new", "confirmed"), 409, none)
	s.exec(t, "UPDATE products SET unit = 'piece'")

	// Вариант удалили: в заказе осталась копия, подтвердить нельзя, отменить можно.
	s.exec(t, "UPDATE stock_reservations SET status = 'released'")
	s.exec(t, "UPDATE stock SET reserved = 0")
	replaced := productBody(category, fields{"version": first.Version, "status": "active", "variants": []fields{{"price": "80"}}})
	expectStatus(t, s.call(t, token, "PUT", productsPath(s.a)+"/"+first.ID, replaced), 200)
	expect(t, s.setStatus(t, token, fourth, "new", "confirmed"), 409, none)
	if o := decodeOrder(t, s.setStatus(t, token, fourth, "new", "cancelled")); len(o.Lines) != 1 || o.Lines[0].Price != "75.00" {
		t.Errorf("order with a deleted variant = %+v", o)
	}
}

func TestListOrders(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "1000", nil).Variants[0].ID
	ids := []string{""}
	for i := 1; i <= 4; i++ {
		ids = append(ids, s.placeOrder(t, i, variant, "1", "75.00", nil))
	}
	expectStatus(t, s.setStatus(t, token, ids[2], "new", "confirmed"), 200)
	list := func(query string) (string, *string) {
		t.Helper()
		rec := s.call(t, token, "GET", adminOrders(s.a)+query, "")
		var body orderListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		var numbers []string
		for _, o := range body.Orders {
			numbers = append(numbers, fmt.Sprint(o.Number))
		}
		return strings.Join(numbers, " "), body.NextCursor
	}
	for query, want := range map[string]string{
		"":                                      "1004 1003 1002 1001",
		"?status=confirmed":                     "1002",
		"?status=new":                           "1004 1003 1001",
		"?status=cancelled":                     "",
		"?q=1003":                               "1003",
		"?q=%E2%84%96%201003":                   "1003", // № 1003
		"?q=100":                                "",     // номер - только целиком
		"?q=900000002":                          "1002",
		"?q=" + url.QueryEscape("900 00-00-02"): "1002",
		"?q=" + url.QueryEscape("+992 (90) 0000002"): "1002",
		"?q=00992900000002":                          "1002",
		"?q=0000":                                    "1004 1003 1002 1001",
		"?q=0000&status=confirmed&cursor=1004":       "1002",
		"?cursor=1003":                               "1002 1001",
	} {
		if got, next := list(query); got != want || next != nil {
			t.Errorf("%s: %q, want %q, next %v", query, got, want, next)
		}
	}
	for query, code := range map[string]string{
		"?status=paid": "invalid_status", "?q=abc": "invalid_request", "?q=%25": "invalid_request", "?q=1%00": "invalid_request", "?q=--": "invalid_request",
		"?q=" + strings.Repeat("1", 21): "invalid_request", "?cursor=x": "invalid_request", "?cursor=0": "invalid_request", "?cursor=-1": "invalid_request",
	} {
		expect(t, s.call(t, token, "GET", adminOrders(s.a)+query, ""), 400, `{"code":"`+code+`"}`)
	}

	// Вторая страница продолжает первую.
	s.exec(t, `INSERT INTO orders (tenant_id, number, guest_hash, idempotency_key, request_hash, customer_name, customer_phone, comment, lang,
		consent_version, method, address, landmark, subtotal_minor, discount_minor, total_minor, currency_code)
		SELECT tenant_id, number + n, guest_hash, uuidv7(), request_hash, customer_name, customer_phone, comment, lang,
		consent_version, method, address, landmark, subtotal_minor, discount_minor, total_minor, currency_code
		FROM orders, generate_series(1, 47) n WHERE number = 1004`)
	page, next := list("")
	if numbers := strings.Fields(page); len(numbers) != 50 || numbers[0] != "1051" || numbers[49] != "1002" || next == nil || *next != "1002" {
		t.Fatalf("page = %s, next %v", page, next)
	}
	if page, next = list("?cursor=" + *next); page != "1001" || next != nil {
		t.Errorf("second page = %s, next %v", page, next)
	}
}

func TestRelatedOrders(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "100", nil).Variants[0].ID
	same := fields{"phone": "900000001"}
	ids := []string{""}
	for i := 1; i <= 4; i++ {
		ids = append(ids, s.placeOrder(t, i, variant, "1", "75.00", same))
	}
	s.placeOrder(t, 5, variant, "1", "75.00", nil) // другой номер
	s.exec(t, "UPDATE orders SET created_at = created_at - interval '25 hours' WHERE number = 1001")
	s.exec(t, "UPDATE orders SET created_at = created_at - interval '2 hours' WHERE number = 1002")
	for i, want := range map[int]string{1: "1002", 2: "1004 1003 1001", 3: "1004 1002"} {
		var numbers []string
		for _, o := range decodeOrder(t, s.call(t, token, "GET", adminOrders(s.a)+"/"+ids[i], "")).Related {
			numbers = append(numbers, fmt.Sprint(o.Number))
		}
		if got := strings.Join(numbers, " "); got != want {
			t.Errorf("order %d: related %q, want %q", 1000+i, got, want)
		}
	}
}

func TestOrderAccess(t *testing.T) {
	s, owner, category := openShop(t)
	variant := sell(t, s, owner, category, "5", nil).Variants[0].ID
	id := s.placeOrder(t, 1, variant, "1", "75.00", nil)
	path := adminOrders(s.a) + "/" + id
	for role, allowed := range map[string]bool{"admin": true, "manager": true, "catalog_manager": false, "analyst": false} {
		token := s.member(t, s.a, role)
		for _, get := range []string{adminOrders(s.a), path} {
			if rec := s.call(t, token, "GET", get, ""); (rec.Code == 200) != allowed || (!allowed && rec.Code != 403) {
				t.Errorf("%s: GET %s = %d", role, get, rec.Code)
			}
		}
		if !allowed {
			expect(t, s.setStatus(t, token, id, "new", "cancelled"), 403, forbidden)
		}
	}
	// Заказ чужого магазина не найти и не изменить через свой.
	ownerB := s.member(t, s.b, "owner")
	foreign := adminOrders(s.b) + "/" + id
	expect(t, s.call(t, ownerB, "GET", foreign, ""), 404, notFound)
	expect(t, s.call(t, ownerB, "POST", foreign+"/status", statusBody("new", "cancelled", "")), 404, notFound)
	expect(t, s.call(t, ownerB, "GET", adminOrders(s.b), ""), 200, `{"orders":[],"next_cursor":null}`)
	for _, bad := range []string{missingID, "x"} {
		expect(t, s.call(t, owner, "GET", adminOrders(s.a)+"/"+bad, ""), 404, notFound)
		expect(t, s.setStatus(t, owner, bad, "new", "cancelled"), 404, notFound)
	}
	// В заблокированном магазине заказы видны, но не меняются.
	s.exec(t, "UPDATE stores SET status = 'suspended'")
	expectStatus(t, s.call(t, owner, "GET", path, ""), 200)
	expect(t, s.setStatus(t, owner, id, "new", "cancelled"), 403, `{"code":"store_inactive"}`)
	if got := s.row(t, "SELECT status FROM orders"); got != `[{"status":"new"}]` {
		t.Errorf("order = %s", got)
	}
}

// Двое меняют статус одновременно: удаётся одному, товар списывается один раз.
func TestParallelStatuses(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "10", nil).Variants[0].ID
	run := func(from string, targets ...string) map[int]int {
		id := s.placeOrder(t, len(from), variant, "1", "75.00", nil)
		if from == "confirmed" {
			expectStatus(t, s.setStatus(t, token, id, "new", from), 200)
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		codes := map[int]int{}
		for i := range 10 {
			wg.Go(func() {
				code := s.setStatus(t, token, id, from, targets[i%len(targets)]).Code
				mu.Lock()
				codes[code]++
				mu.Unlock()
			})
		}
		wg.Wait()
		return codes
	}
	if codes := run("confirmed", "completed"); codes[200] != 1 || codes[409] != 9 || s.level(t, variant) != "9.000/0.000" {
		t.Errorf("complete: %v, %s", codes, s.level(t, variant))
	}
	if codes := run("new", "cancelled", "confirmed"); codes[200] != 1 || codes[409] != 9 {
		t.Errorf("cancel or confirm: %v", codes)
	}
	if got := s.level(t, variant); got != "9.000/0.000" && got != "9.000/1.000" {
		t.Errorf("level = %s", got)
	}
	if n := s.count(t, "order_status_history WHERE old_status IS NOT NULL"); n != 3 {
		t.Errorf("%d changes", n)
	}
}

// Товар из заказа удалить нельзя даже после отмены, а отдельный вариант можно.
func TestOrderedProductIsKept(t *testing.T) {
	s, token, category := openShop(t)
	p := sell(t, s, token, category, "5", nil)
	id := s.placeOrder(t, 1, p.Variants[0].ID, "1", "75.00", nil)
	path := productsPath(s.a) + "/" + p.ID
	const inOrders = `{"code":"product_in_orders"}`
	expect(t, s.call(t, token, "DELETE", path, ""), 409, inOrders)
	expectStatus(t, s.setStatus(t, token, id, "new", "cancelled"), 200)
	expect(t, s.call(t, token, "DELETE", path, ""), 409, inOrders)
	expectStatus(t, s.call(t, token, "GET", path, ""), 200)

	spare := sell(t, s, token, category, "5", nil)
	expect(t, s.call(t, token, "DELETE", productsPath(s.a)+"/"+spare.ID, ""), 204, "")
}

func TestStaffOrdersDatabaseError(t *testing.T) {
	s, token, category := openShop(t)
	id := s.placeOrder(t, 1, sell(t, s, token, category, "5", nil).Variants[0].ID, "1", "75.00", nil)
	// История не записалась - статус и резерв прежние.
	s.exec(t, "ALTER TABLE order_status_history ADD CONSTRAINT broken CHECK (new_status <> 'cancelled')")
	expect(t, s.setStatus(t, token, id, "new", "cancelled"), http.StatusInternalServerError, `{"code":"internal"}`)
	if got := s.row(t, "SELECT status FROM orders") + s.row(t, "SELECT status FROM stock_reservations"); got != `[{"status":"new"}][{"status":"active"}]` {
		t.Errorf("after failure: %s", got)
	}
}
