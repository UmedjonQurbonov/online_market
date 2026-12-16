package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
)

const linkExpired = `{"code":"link_expired"}`

// guestView открывает страницу статуса на сайте магазина slug.
func (s *shop) guestView(t *testing.T, slug, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := newRequest("GET", "/public/stores/"+slug+"/order", "", testInternalKey)
	req.Header.Set(orderTokenHeader, token)
	rec := do(t, s.router, req)
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%d response can be cached", rec.Code)
	}
	return rec
}

func TestGuestOrder(t *testing.T) {
	s, token, category := openShop(t)
	size := addAttribute(t, s, token, s.a, category, choiceBody("Размер", "S"))
	p := sell(t, s, token, category, "10", fields{"name_ru": "Футболка", "name_tg": "Курта", "variants": []fields{
		{"sku": "T-1", "price": "75", "old_price": "100", "values": pick(size.ID, size.Options[0].ID)},
	}})
	variant := p.Variants[0].ID
	delivery := expectOrder(t, s.order(t, guest(1), key(1), orderBody(variant, fields{
		"lines": []fields{{"variant_id": variant, "quantity": "2"}}, "total": "165.50", "method": "delivery", "phone": "918230757",
		"address": "Айни, 5, кв. 12", "landmark": "У рынка", "comment": "Вечером", "lang": "tg",
	})), 201, 1001, "165.50")
	pickup := expectOrder(t, s.order(t, guest(2), key(2), orderBody(variant, nil)), 201, 1002, "75.00")
	s.exec(t, "UPDATE orders SET created_at = '2026-12-15T10:00:00Z'")
	s.exec(t, "UPDATE store_checkout SET phone = '+992372210000', pickup_address_ru = 'Рудаки, 1', pickup_address_tg = 'Рӯдакӣ, 1'")

	// Товар и цена уже другие, а в заказе остаётся копия.
	s.exec(t, "UPDATE products SET name_ru = 'Другое'")
	s.exec(t, "UPDATE product_variants SET price_minor = 100, old_price_minor = NULL")

	line := func(quantity, total string) string {
		return `"lines":[{"name_ru":"Футболка","name_tg":"Курта","choices":[{"name_ru":"Размер","name_tg":"","value_ru":"S","value_tg":""}],` +
			`"unit":"piece","quantity":"` + quantity + `","price":"75.00","old_price":"100.00","total":"` + total + `"}]`
	}
	for _, c := range []struct{ token, want string }{
		{delivery.Token, `{"number":1001,"status":"new","created_at":"2026-12-15T10:00:00Z","lang":"tg","method":"delivery",` +
			`"masked_phone":"+992 •• ••• •7 57","masked_address":"Айни,•••",` + line("2", "150.00") +
			`,"subtotal":"150.00","discount":"50.00","shipping":"15.50","total":"165.50","currency":"TJS",` +
			`"store":{"name":"store-a","phone":"+992372210000","pickup_address_ru":"","pickup_address_tg":"",` + defaultBranding + `}}`},
		{pickup.Token, `{"number":1002,"status":"new","created_at":"2026-12-15T10:00:00Z","lang":"ru","method":"pickup",` +
			`"masked_phone":"+992 •• ••• •0 01","masked_address":"",` + line("1", "75.00") +
			`,"subtotal":"75.00","discount":"25.00","shipping":null,"total":"75.00","currency":"TJS",` +
			`"store":{"name":"store-a","phone":"+992372210000","pickup_address_ru":"Рудаки, 1","pickup_address_tg":"Рӯдакӣ, 1",` + defaultBranding + `}}`},
	} {
		rec := s.guestView(t, "store-a", c.token)
		var got, want any
		if err := json.Unmarshal([]byte(c.want), &want); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if got, want := normalizeTimes(t, got), normalizeTimes(t, want); got != want {
			t.Errorf("order:\n got %s\nwant %s", got, want)
		}
	}
}

// Токен не подходит другому магазину, а неверный ничего не открывает.
func TestGuestOrderToken(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "5", nil).Variants[0].ID
	created := expectOrder(t, s.order(t, guest(1), key(1), orderBody(variant, nil)), 201, 1001, "75.00")
	expectStatus(t, s.guestView(t, "store-a", created.Token), 200)
	for _, slug := range []string{"store-b", "unknown", "STORE-A", "a%00b"} {
		expect(t, s.guestView(t, slug, created.Token), 404, notFound)
	}
	var id string
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT id::text FROM orders").Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "1001", id, created.Token[:42], created.Token + "A", strings.ToLower(created.Token), guest(1), "a\x00", strings.Repeat("A", 43)} {
		expect(t, s.guestView(t, "store-a", bad), 404, notFound)
	}
	if rec := requestWithKey(t, s.router, "GET", "/public/stores/store-a/order", "", "wrong"); rec.Code != 401 {
		t.Errorf("wrong key: %d", rec.Code)
	}
}

// Ссылка действует, пока заказ открыт, и 30 дней после завершения.
func TestGuestOrderExpires(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "5", nil).Variants[0].ID
	created := expectOrder(t, s.order(t, guest(1), key(1), orderBody(variant, nil)), 201, 1001, "75.00")
	s.exec(t, "UPDATE orders SET created_at = now() - interval '1 year'") // открыт давно
	var id string
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT id::text FROM orders").Scan(&id); err != nil {
		t.Fatal(err)
	}
	status := func() string {
		t.Helper()
		rec := s.guestView(t, "store-a", created.Token)
		var o struct{ Status order.Status }
		if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return string(o.Status)
	}
	if got := status(); got != "new" {
		t.Errorf("status = %s", got)
	}
	expectStatus(t, s.setStatus(t, token, id, "new", "confirmed"), 200)
	if got := status(); got != "confirmed" {
		t.Errorf("status = %s", got)
	}
	const reason = "Подозрительный покупатель"
	expectStatus(t, s.call(t, token, "POST", adminOrders(s.a)+"/"+id+"/status", statusBody("confirmed", "cancelled", reason)), 200)
	if got := status(); got != "cancelled" {
		t.Errorf("status = %s", got)
	}
	if body := s.guestView(t, "store-a", created.Token).Body.String(); strings.Contains(body, reason) || strings.Contains(body, "Фирдавс") {
		t.Errorf("staff or customer data: %s", body)
	}
	s.exec(t, "UPDATE order_links SET expires_at = now() + interval '1 minute'")
	expectStatus(t, s.guestView(t, "store-a", created.Token), 200)
	s.exec(t, "UPDATE order_links SET expires_at = now()")
	expect(t, s.guestView(t, "store-a", created.Token), 410, linkExpired)
	expect(t, s.guestView(t, "store-b", created.Token), 404, notFound) // чужой сайт не узнаёт и этого
}

// Покупателю нужны статус и телефон продавца, даже если магазин закрыли.
func TestGuestOrderOfClosedStore(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "5", nil).Variants[0].ID
	created := expectOrder(t, s.order(t, guest(1), key(1), orderBody(variant, nil)), 201, 1001, "75.00")
	for change, code := range map[string]int{
		"status = 'suspended'":          200,
		"status = 'deletion_requested'": 200,
		"status = 'deletion_scheduled'": 200,
		"published_at = NULL":           200,
		"status = 'deleted'":            404,
	} {
		s.exec(t, "UPDATE stores SET status = 'active', published_at = now() WHERE slug = 'store-a'")
		s.exec(t, "UPDATE stores SET "+change+" WHERE slug = 'store-a'")
		if rec := s.guestView(t, "store-a", created.Token); rec.Code != code {
			t.Errorf("%s: %d %s", change, rec.Code, rec.Body)
		}
		expect(t, s.order(t, guest(2), key(2), orderBody(variant, nil)), 404, notFound)
	}
}
