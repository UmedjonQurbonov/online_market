package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/cleanup"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
)

const ordersPath = "/public/stores/store-a/orders"

// guest - гостевая сессия из 32 одинаковых байт, key - ключ запроса.
func guest(n byte) string {
	return base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{n}, 32))
}

func key(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// orderBody - самовывоз одного варианта за 75.00.
func orderBody(variantID string, changes fields) string {
	body := fields{
		"lines":  []fields{{"variant_id": variantID, "quantity": "1"}},
		"method": "pickup", "total": "75.00", "name": "Фирдавс", "phone": "900 00-00-01", "comment": "",
		"address": "", "landmark": "", "lang": "ru", "consent_version": "2026-12",
	}
	for name, value := range changes {
		body[name] = value
	}
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

func orderRequest(path, guest, key, body string) *http.Request {
	req := newRequest("POST", path, body, testInternalKey)
	req.Header.Set(guestSessionHeader, guest)
	req.Header.Set(idempotencyKeyHeader, key)
	return req
}

func (s *shop) order(t *testing.T, guest, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, s.router, orderRequest(ordersPath, guest, key, body))
}

func expectOrder(t *testing.T, rec *httptest.ResponseRecorder, status int, number int64, total string) createdOrderResponse {
	t.Helper()
	var created createdOrderResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != status || created.Number != number || created.Total != total {
		t.Fatalf("order = %d %s, want %d, number %d, total %s", rec.Code, rec.Body, status, number, total)
	}
	return created
}

// expectConflict проверяет код и то, что вместе с ним пришёл новый расчёт.
func expectConflict(t *testing.T, rec *httptest.ResponseRecorder, code, summary string) {
	t.Helper()
	var body struct {
		Code string
		Cart cart
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 409 || body.Code != code || body.Cart.summary() != summary {
		t.Errorf("order = %d %s, want %s %s", rec.Code, rec.Body, code, summary)
	}
}

// row возвращает строки запроса в виде JSON.
func (s *shop) row(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var text string
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT coalesce(json_agg(q)::text, '') FROM ("+sql+") q", args...).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

func TestCreateOrder(t *testing.T) {
	s, token, category := openShop(t)
	size := addAttribute(t, s, token, s.a, category, choiceBody("Размер", "S"))
	tile := sell(t, s, token, category, "10", fields{
		"name_ru": "Плитка", "name_tg": "Кошин", "unit": "m2", "min_quantity": "1.44", "quantity_step": "1.44",
		"variants": []fields{{"sku": "PL-1", "price": "33.33", "old_price": "40", "values": pick(size.ID, size.Options[0].ID)}},
	})
	cement := sell(t, s, token, category, "5", nil)
	tileID, cementID := tile.Variants[0].ID, cement.Variants[0].ID
	body := orderBody(tileID, fields{
		"lines":  []fields{{"variant_id": tileID, "quantity": "2.880"}, {"variant_id": cementID, "quantity": "2"}},
		"method": "delivery", "total": "261.49", "name": " Фирдавс ", "comment": " Позвоните\r\nвечером ",
		"address": " Айни, 5 ", "landmark": "У рынка", "lang": "tg",
	})
	rec := s.order(t, guest(1), key(1), body)
	created := expectOrder(t, rec, 201, 1001, "261.49")
	if rec.Header().Get("Cache-Control") != "no-store" || created.Currency != "TJS" {
		t.Errorf("response: %v %s", rec.Header(), rec.Body)
	}

	// 2.88 × 33.33 = 95.99, 2 × 75 = 150, доставка 15.50. Скидка 115.20 - 95.99.
	want := `[{"number":1001,"status":"new","customer_name":"Фирдавс","customer_phone":"+992900000001","comment":"Позвоните\nвечером","lang":"tg","consent_version":"2026-12",` +
		`"method":"delivery","address":"Айни, 5","landmark":"У рынка","subtotal_minor":24599,"discount_minor":1921,"shipping_minor":1550,"total_minor":26149,"currency_code":"TJS"}]`
	const orderSQL = `SELECT number, status, customer_name, customer_phone, comment, lang, consent_version, method, address, landmark,
		subtotal_minor, discount_minor, shipping_minor, total_minor, currency_code FROM orders`
	if got := s.row(t, orderSQL); got != want {
		t.Errorf("order:\n got %s\nwant %s", got, want)
	}
	const linesSQL = `SELECT position AS n, product_id = $1 AS tile, variant_id = $2 AS variant, name_ru, name_tg, sku, choices, unit, quantity,
		price_minor AS price, old_price_minor AS old, total_minor AS total FROM order_lines ORDER BY position`
	wantLines := `[{"n":1,"tile":true,"variant":true,"name_ru":"Плитка","name_tg":"Кошин","sku":"PL-1","choices":[{"name_ru": "Размер", "name_tg": "", "value_ru": "S", "value_tg": ""}],` +
		`"unit":"m2","quantity":2.880,"price":3333,"old":4000,"total":9599}, ` + "\n " +
		`{"n":2,"tile":false,"variant":false,"name_ru":"` + cement.NameRU + `","name_tg":"","sku":"` + cement.Variants[0].SKU + `","choices":[],"unit":"piece","quantity":2.000,"price":7500,"old":null,"total":15000}]`
	if got := s.row(t, linesSQL, tile.ID, tileID); got != wantLines {
		t.Errorf("lines:\n got %s\nwant %s", got, wantLines)
	}
	if got := s.row(t, "SELECT h.old_status, h.new_status, h.user_id, h.order_id = o.id AS same FROM order_status_history h, orders o"); got != `[{"old_status":null,"new_status":"new","user_id":null,"same":true}]` {
		t.Errorf("history: %s", got)
	}

	// Товар зарезервирован на 72 часа.
	if got := s.level(t, tileID) + " " + s.level(t, cementID); got != "10.000/2.880 5.000/2.000" {
		t.Errorf("stock: %s", got)
	}
	if got := s.row(t, "SELECT count(*) AS n FROM stock_reservations r, orders o WHERE r.request_key = 'order:' || o.id AND r.expires_at = o.created_at + interval '72 hours'"); got != `[{"n":2}]` {
		t.Errorf("reservations: %s", got)
	}

	// В базе нет ни токена, ни гостевой сессии, только хеши.
	hash := sha256.Sum256([]byte(created.Token))
	if got := s.row(t, "SELECT encode(l.token_hash, 'hex') AS hash, l.expires_at FROM order_links l JOIN orders o ON o.id = l.order_id"); got != `[{"hash":"`+hex.EncodeToString(hash[:])+`","expires_at":null}]` {
		t.Errorf("link: %s", got)
	}
	session := bytes.Repeat([]byte{1}, 32)
	sessionHash := sha256.Sum256(session)
	if got := s.row(t, "SELECT encode(guest_hash, 'hex') AS hash FROM orders"); got != `[{"hash":"`+hex.EncodeToString(sessionHash[:])+`"}]` {
		t.Errorf("guest: %s", got)
	}
	if got := s.row(t, "SELECT ip_network FROM order_ips"); got != `[{"ip_network":"2001:db8::/64"}]` {
		t.Errorf("ips: %s", got)
	}

	// Изменение товара заказ не меняет.
	s.exec(t, "UPDATE products SET name_ru = 'Другое'")
	s.exec(t, "UPDATE product_variants SET price_minor = 100, old_price_minor = NULL, sku = id::text")
	if s.row(t, orderSQL) != want || s.row(t, linesSQL, tile.ID, tileID) != wantLines {
		t.Error("order changed with the product")
	}
}

func TestRepeatedOrder(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "10", nil).Variants[0].ID
	body := orderBody(id, nil)
	first := expectOrder(t, s.order(t, guest(1), key(1), body), 201, 1001, "75.00")

	// Повтор возвращает тот же заказ и ту же ссылку, даже если цена уже другая.
	s.exec(t, "UPDATE product_variants SET price_minor = 100")
	if got := expectOrder(t, s.order(t, guest(1), key(1), body), 200, 1001, "75.00"); got != first {
		t.Errorf("repeated = %+v, want %+v", got, first)
	}
	s.exec(t, "UPDATE product_variants SET price_minor = 7500")
	// Номер в другой записи - то же содержимое.
	expectOrder(t, s.order(t, guest(1), key(1), orderBody(id, fields{"phone": "+992 900000001"})), 200, 1001, "75.00")
	for _, change := range []fields{
		{"name": "Другой"}, {"comment": "x"}, {"phone": "900000002"}, {"total": "75"}, {"lang": "tg"}, {"consent_version": "2"},
		{"lines": []fields{{"variant_id": id, "quantity": "2"}}}, {"method": "delivery", "address": "x"},
	} {
		expect(t, s.order(t, guest(1), key(1), orderBody(id, change)), 409, `{"code":"idempotency_conflict"}`)
	}
	if n := s.count(t, "orders"); n != 1 {
		t.Fatalf("%d orders", n)
	}

	// Другой ключ и другая сессия с тем же ключом - это новые заказы с другой ссылкой.
	second := expectOrder(t, s.order(t, guest(1), key(2), body), 201, 1002, "75.00")
	third := expectOrder(t, s.order(t, guest(2), key(1), body), 201, 1003, "75.00")
	if first.Token == second.Token || first.Token == third.Token || second.Token == third.Token {
		t.Error("tokens repeat")
	}
	if got := s.level(t, id); got != "10.000/3.000" {
		t.Errorf("level = %s", got)
	}
}

// У магазинов свои номера, ключи и ссылки.
func TestOrdersOfTwoStores(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "5", nil).Variants[0].ID
	ownerB := s.member(t, s.b, "owner")
	expectStatus(t, s.call(t, ownerB, "PUT", checkoutPath(s.b), fullCheckout), 200)
	other := addProduct(t, s, ownerB, s.b, addCategory(t, s, ownerB, s.b, "Цемент", ""), fields{"status": "active"}).Variants[0].ID
	expectStatus(t, s.call(t, ownerB, "PUT", stockPath(s.b, other), stockBody("0", "5")), 200)

	a := expectOrder(t, s.order(t, guest(1), key(1), orderBody(id, nil)), 201, 1001, "75.00")
	const pathB = "/public/stores/store-b/orders"
	b := expectOrder(t, do(t, s.router, orderRequest(pathB, guest(1), key(1), orderBody(other, nil))), 201, 1001, "75.00")
	if a.Token == b.Token {
		t.Error("one token for two stores")
	}
	// Товар чужого магазина заказать нельзя.
	expectConflict(t, do(t, s.router, orderRequest(pathB, guest(1), key(2), orderBody(id, nil))), "cart_changed", "unavailable/// | false 0.00-0.00 =0.00")
	if got := s.row(t, "SELECT count(*) AS n, count(DISTINCT tenant_id) AS stores FROM orders"); got != `[{"n":2,"stores":2}]` {
		t.Errorf("orders: %s", got)
	}
}

// Заказ не создаётся, если покупатель видел не то, что сейчас в магазине.
func TestOrderChanged(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "5", nil).Variants[0].ID
	spare := sell(t, s, token, category, "5", nil).Variants[0].ID
	for _, total := range []string{"74.99", "75", "0", "", "-75.00", "много"} {
		expectConflict(t, s.order(t, guest(1), key(1), orderBody(id, fields{"total": total})), "total_changed", "//75.00/ | true 75.00-0.00 =75.00")
	}
	expectConflict(t, s.order(t, guest(1), key(1), orderBody(id, fields{"method": "delivery", "address": "x"})), "total_changed", "//75.00/ | true 75.00-0.00 15.50=90.50")
	// Не хватает одной строки - не резервируется ни одна.
	expectConflict(t, s.order(t, guest(1), key(1), orderBody(id, fields{"lines": []fields{
		{"variant_id": spare, "quantity": "1"}, {"variant_id": id, "quantity": "6"},
	}})), "cart_changed", "//75.00/ not_enough/5// | false 75.00-0.00 =75.00")
	expectConflict(t, s.order(t, guest(1), key(1), orderBody(id, fields{"lines": []fields{{"variant_id": id, "quantity": "1.5"}}})),
		"cart_changed", "invalid_quantity/// | false 0.00-0.00 =0.00")
	s.exec(t, "UPDATE store_checkout SET pickup_enabled = false")
	expectConflict(t, s.order(t, guest(1), key(1), orderBody(id, nil)), "method_unavailable", "//75.00/ | true 75.00-0.00 =75.00")
	s.exec(t, "UPDATE store_checkout SET pickup_enabled = true, phone = ''")
	expectConflict(t, s.order(t, guest(1), key(1), orderBody(id, nil)), "method_unavailable", "//75.00/ | true 75.00-0.00 =75.00")

	for _, table := range []string{"orders", "order_lines", "order_links", "order_ips", "order_status_history", "stock_reservations"} {
		if n := s.count(t, table); n != 0 {
			t.Errorf("%s: %d rows after failed orders", table, n)
		}
	}
	if got := s.level(t, id) + " " + s.level(t, spare); got != "5.000/0.000 5.000/0.000" {
		t.Errorf("stock: %s", got)
	}
	// Неудачные попытки ключ не занимают и в лимит не входят.
	s.exec(t, "UPDATE store_checkout SET phone = '+992900000000'")
	expectOrder(t, s.order(t, guest(1), key(1), orderBody(id, nil)), 201, 1001, "75.00")
}

func TestOrderRequest(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "5", nil).Variants[0].ID
	line := fields{"variant_id": id, "quantity": "1"}
	long := func(n int) string { return strings.Repeat("я", n) }
	delivery := func(address, landmark string) fields {
		return fields{"method": "delivery", "total": "90.50", "address": address, "landmark": landmark}
	}
	for _, c := range []struct {
		change fields
		code   string
	}{
		{fields{"lines": []fields{}}, "invalid_cart"},
		{fields{"lines": nil}, "invalid_cart"},
		{fields{"lines": []fields{line, line}}, "invalid_cart"},
		{fields{"lines": []fields{{"variant_id": "x", "quantity": "1"}}}, "invalid_cart"},
		{fields{"method": ""}, "invalid_request"},
		{fields{"method": "courier"}, "invalid_request"},
		{fields{"lang": "en"}, "invalid_request"},
		{fields{"price": "1"}, "invalid_request"},
		{fields{"total": 75}, "invalid_request"},
		{fields{"name": "  "}, "invalid_name"},
		{fields{"name": long(101)}, "invalid_name"},
		{fields{"name": "a\nb"}, "invalid_name"},
		{fields{"phone": "12"}, "invalid_phone"},
		{fields{"phone": "+7 900 000-00-00"}, "unsupported_country"},
		{fields{"comment": long(501)}, "invalid_comment"},
		{fields{"comment": "a\x00b"}, "invalid_comment"},
		{delivery(" ", ""), "invalid_address"},
		{delivery(long(301), ""), "invalid_address"},
		{delivery("x", long(301)), "invalid_address"},
		{delivery("x", "a\nb"), "invalid_address"},
		{fields{"consent_version": ""}, "consent_required"},
		{fields{"consent_version": "Да"}, "consent_required"},
		{fields{"comment": long(20000)}, "invalid_request"}, // тело больше лимита
	} {
		expect(t, s.order(t, guest(1), key(1), orderBody(id, c.change)), 400, `{"code":"`+c.code+`"}`)
	}
	for _, h := range [][2]string{
		{"", key(1)}, {"x", key(1)}, {guest(1) + "A", key(1)}, {guest(1) + "=", key(1)}, {guest(1)[:42], key(1)},
		{guest(1), ""}, {guest(1), "1"}, {guest(1), key(1) + "0"},
	} {
		expect(t, s.order(t, h[0], h[1], orderBody(id, nil)), 400, `{"code":"invalid_request"}`)
	}
	if n := s.count(t, "orders"); n != 0 {
		t.Fatalf("%d orders", n)
	}

	// Самые длинные тексты помещаются. Адрес при самовывозе не сохраняется.
	expectOrder(t, s.order(t, guest(1), key(1), orderBody(id, fields{"name": long(100), "comment": long(500), "address": "Айни, 5", "landmark": "x"})), 201, 1001, "75.00")
	expectOrder(t, s.order(t, guest(1), key(2), orderBody(id, delivery(long(300), long(300)))), 201, 1002, "90.50")
	if got := s.row(t, "SELECT address, landmark, char_length(comment) AS c FROM orders WHERE number = 1001"); got != `[{"address":"","landmark":"","c":500}]` {
		t.Errorf("pickup: %s", got)
	}

	// Закрытый магазин заказов не принимает и не отличается от несуществующего.
	for _, change := range []string{"published_at = NULL", "published_at = now(), status = 'suspended'"} {
		s.exec(t, "UPDATE stores SET "+change)
		expect(t, s.order(t, guest(1), key(3), orderBody(id, nil)), 404, notFound)
	}
	if rec := requestWithKey(t, s.router, "POST", ordersPath, orderBody(id, nil), "wrong"); rec.Code != 401 {
		t.Errorf("wrong key: %d", rec.Code)
	}
}

func TestOrderLimits(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "100", nil).Variants[0].ID
	n := 0
	try := func(phone, ip string) *httptest.ResponseRecorder {
		t.Helper()
		n++
		req := orderRequest(ordersPath, guest(byte(n)), key(n), orderBody(id, fields{"phone": phone}))
		req.Header.Set(clientIPHeader, ip)
		return do(t, s.router, req)
	}
	limited := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		expect(t, rec, 429, `{"code":"too_many_requests"}`)
		if wait := rec.Header().Get("Retry-After"); len(wait) != 4 || wait > "3600" {
			t.Errorf("Retry-After = %s", wait)
		}
	}
	// С одного номера - 5 за час с любых адресов. Номер записан по-разному.
	for i := range 5 {
		expectStatus(t, try([]string{"900000001", "+992900000001"}[i%2], fmt.Sprintf("192.0.2.%d", i+1)), 201)
	}
	limited(try("900000001", "192.0.2.9"))
	expectStatus(t, try("900000002", "192.0.2.9"), 201)
	// Повтор уже созданного заказа под лимит не попадает.
	expectStatus(t, do(t, s.router, orderRequest(ordersPath, guest(1), key(1), orderBody(id, fields{"phone": "900000001"}))), 200)
	s.exec(t, "UPDATE orders SET created_at = created_at - interval '1 hour' WHERE number = 1001")
	expectStatus(t, try("900000001", "192.0.2.9"), 201)
	limited(try("900000001", "192.0.2.9"))

	// С одного IP - сколько задано в настройках, IPv6 считается по сети /64.
	s.exec(t, "DELETE FROM order_ips")
	s.router = NewRouter(Deps{DB: s.db.App, Stores: s.db.App, Orders: order.NewService(s.db.App, 3), InternalKey: testInternalKey})
	for i := range 3 {
		expectStatus(t, try(fmt.Sprintf("91000000%d", i), fmt.Sprintf("2001:db8::%d", i+1)), 201)
	}
	limited(try("910000009", "2001:db8::ffff"))
	expectStatus(t, try("910000009", "2001:db8:0:1::1"), 201)

	req := orderRequest(ordersPath, guest(1), key(99), orderBody(id, fields{"phone": "910000007"}))
	req.Header.Del(clientIPHeader)
	expect(t, do(t, s.router, req), 500, `{"code":"internal"}`)
}

// Просроченный резерв освобождается перед созданием заказа, действующий - нет.
func TestOrderReleasesExpired(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "1", nil).Variants[0].ID
	expectOrder(t, s.order(t, guest(1), key(1), orderBody(id, nil)), 201, 1001, "75.00")
	expectConflict(t, s.order(t, guest(1), key(2), orderBody(id, nil)), "cart_changed", "not_enough/0// | false 0.00-0.00 =0.00")
	s.exec(t, "UPDATE stock_reservations SET expires_at = now()")
	expectOrder(t, s.order(t, guest(1), key(2), orderBody(id, nil)), 201, 1002, "75.00")
	if got := s.level(t, id) + s.row(t, "SELECT status, count(*) AS n FROM stock_reservations GROUP BY 1 ORDER BY 1"); got != "1.000/1.000"+`[{"status":"active","n":1}, `+"\n "+`{"status":"released","n":1}]` {
		t.Errorf("after expiry: %s", got)
	}
	if got := s.row(t, "SELECT status FROM orders WHERE number = 1001"); got != `[{"status":"new"}]` {
		t.Errorf("expired order: %s", got)
	}
}

// Фоновая очистка делает то же, не дожидаясь следующего заказа.
func TestCleanupReleasesExpired(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "3", nil).Variants[0].ID
	s.placeOrder(t, 1, id, "1", "75.00", nil)
	s.exec(t, "UPDATE stock_reservations SET expires_at = now()")
	s.placeOrder(t, 2, id, "1", "75.00", nil) // освобождает первый резерв сам
	s.exec(t, "UPDATE stock_reservations SET expires_at = now() WHERE status = 'active'")
	kept := s.placeOrder(t, 3, id, "1", "75.00", nil)
	expectStatus(t, s.setStatus(t, token, kept, "new", "confirmed"), 200) // бессрочный
	s.placeOrder(t, 4, id, "1", "75.00", nil)
	s.exec(t, "UPDATE stock_reservations SET expires_at = now() WHERE expires_at IS NOT NULL AND status = 'active'")
	if got := s.level(t, id); got != "3.000/2.000" {
		t.Errorf("before: %s", got)
	}
	for range 2 {
		cleanup.ReleaseReservations(t.Context(), s.db.App)
		if got := s.level(t, id); got != "3.000/1.000" {
			t.Errorf("after: %s", got)
		}
	}
}

// Критерий этапа 6: 50 одновременных заказов при остатке 10 дают 10 заказов.
// А 20 одновременных отправок одной формы - один заказ.
func TestParallelOrders(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "10", nil).Variants[0].ID
	run := func(n int, send func(i int) *httptest.ResponseRecorder) map[int]int {
		var wg sync.WaitGroup
		var mu sync.Mutex
		codes := map[int]int{}
		for i := range n {
			wg.Go(func() {
				code := send(i).Code
				mu.Lock()
				codes[code]++
				mu.Unlock()
			})
		}
		wg.Wait()
		return codes
	}
	codes := run(50, func(i int) *httptest.ResponseRecorder {
		return s.order(t, guest(byte(i)), key(i), orderBody(id, fields{"phone": fmt.Sprintf("9000000%02d", i)}))
	})
	if codes[201] != 10 || codes[409] != 40 {
		t.Errorf("codes = %v", codes)
	}
	if got := s.level(t, id) + s.row(t, "SELECT count(*) AS n, min(number), max(number) FROM orders"); got != `10.000/10.000[{"n":10,"min":1001,"max":1010}]` {
		t.Errorf("orders: %s", got)
	}

	other := sell(t, s, token, category, "10", nil).Variants[0].ID
	codes = run(20, func(int) *httptest.ResponseRecorder {
		return s.order(t, guest(200), key(200), orderBody(other, fields{"phone": "910000000"}))
	})
	if codes[201] != 1 || codes[200] != 19 || s.level(t, other) != "10.000/1.000" {
		t.Errorf("repeated: %v, level %s", codes, s.level(t, other))
	}
	codes = run(20, func(i int) *httptest.ResponseRecorder {
		return s.order(t, guest(byte(i)), key(300+i), orderBody(other, fields{"phone": "920000000"}))
	})
	if codes[201] != 5 || codes[429] != 15 {
		t.Errorf("one phone: %v", codes)
	}
}

// Сотрудник меняет товар в ту же секунду: заказ ждёт и считается по новым
// данным, а не по старой цене и не с ошибкой сервера.
func TestOrderWaitsForStaff(t *testing.T) {
	s, token, category := openShop(t)
	id := sell(t, s, token, category, "5", nil).Variants[0].ID
	for _, c := range []struct{ lock, change, code, summary string }{
		{"SELECT FROM products FOR UPDATE", "UPDATE product_variants SET price_minor = 8000", "total_changed", "//80.00/ | true 80.00-0.00 =80.00"},
		{"SELECT FROM stock FOR UPDATE", "UPDATE stock SET on_hand = 0", "cart_changed", "not_enough/0// | false 0.00-0.00 =0.00"},
	} {
		tx, err := s.db.Owner.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(t.Context()) // иначе после провала база теста не закроется
		for _, sql := range []string{c.lock, c.change} {
			if _, err := tx.Exec(t.Context(), sql); err != nil {
				t.Fatal(err)
			}
		}
		done := make(chan *httptest.ResponseRecorder)
		go func() { done <- s.order(t, guest(1), key(1), orderBody(id, nil)) }()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if s.count(t, "pg_locks WHERE NOT granted AND pid IN (SELECT pid FROM pg_stat_activity WHERE datname = current_database())") > 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Error("order does not wait")
				break
			}
		}
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		expectConflict(t, <-done, c.code, c.summary)
	}
}

// Телефон, имя, токен и гостевая сессия не попадают в лог даже при сбое.
func TestOrderLogs(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	s, token, category := openShop(t)
	id := sell(t, s, token, category, "5", nil).Variants[0].ID
	created := expectOrder(t, s.order(t, guest(1), key(1), orderBody(id, nil)), 201, 1001, "75.00")
	s.exec(t, "ALTER TABLE orders ADD CONSTRAINT broken CHECK (false) NOT VALID")
	expect(t, s.order(t, guest(1), key(2), orderBody(id, nil)), 500, `{"code":"internal"}`)
	if !strings.Contains(logs.String(), "create order") {
		t.Errorf("failure is not logged: %s", logs.String())
	}
	s.exec(t, "ALTER TABLE store_checkout RENAME TO moved")
	expect(t, s.guestView(t, "store-a", created.Token), 500, `{"code":"internal"}`)
	if !strings.Contains(logs.String(), "get order status") {
		t.Errorf("failure is not logged: %s", logs.String())
	}
	for _, secret := range []string{"900000001", "900 00", "Фирдавс", created.Token, guest(1)} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log contains %q: %s", secret, logs.String())
		}
	}
	if got := s.level(t, id); got != "5.000/1.000" {
		t.Errorf("failed order left a reservation: %s", got)
	}
}
