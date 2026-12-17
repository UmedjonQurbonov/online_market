package httpapi

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func customersPath(storeID string) string { return "/admin/stores/" + storeID + "/customers" }

func TestListCustomers(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "1000", nil).Variants[0].ID
	expect(t, s.call(t, token, "GET", customersPath(s.a), ""), 200, `{"customers":[],"next_cursor":null}`)

	// Первый покупатель заказал трижды и сменил имя, второй - один раз между ними.
	first := fields{"phone": "900000001", "name": "Ҳалим"}
	completed := s.placeOrder(t, 1, variant, "2", "150.00", first)
	expectStatus(t, s.setStatus(t, token, completed, "new", "confirmed"), 200)
	expectStatus(t, s.setStatus(t, token, completed, "confirmed", "completed"), 200)
	s.placeOrder(t, 2, variant, "1", "75.00", fields{"name": "Зарина"})
	expectStatus(t, s.setStatus(t, token, s.placeOrder(t, 3, variant, "1", "75.00", first), "new", "cancelled"), 200)
	last := s.placeOrder(t, 4, variant, "1", "75.00", fields{"phone": "900000001", "name": "Ҳалим Қодиров"})

	list := func(query string) ([]customerResponse, string) {
		t.Helper()
		rec := s.call(t, token, "GET", customersPath(s.a)+query, "")
		var body customerListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		if body.NextCursor == nil {
			return body.Customers, ""
		}
		return body.Customers, *body.NextCursor
	}
	all, next := list("")
	if len(all) != 2 || next != "" {
		t.Fatalf("customers = %+v, next %q", all, next)
	}
	got := all[0]
	got.LastOrderAt = all[1].LastOrderAt
	want := customerResponse{
		Phone: "+992900000001", Name: "Ҳалим Қодиров", Orders: 3, CompletedOrders: 1, Total: "150.00", Currency: "TJS",
		LastOrderID: got.LastOrderID, LastOrderNumber: 1004, LastOrderAt: all[1].LastOrderAt,
	}
	if got != want || got.LastOrderID.String() != last || all[1].Name != "Зарина" || all[1].Total != "0.00" || all[1].CompletedOrders != 0 {
		t.Errorf("customers = %+v, want first %+v", all, want)
	}

	for query, want := range map[string]string{
		"Зарина": "Зарина", "зар": "Зарина", "900 00-00-02": "Зарина", "+992 90": "Ҳалим Қодиров Зарина",
		"халим код": "Ҳалим Қодиров", // таджикские буквы можно набрать как русские
		"911":       "", "%": "", "нет": "", " ": "Ҳалим Қодиров Зарина",
	} {
		var names []string
		found, _ := list("?q=" + url.QueryEscape(query))
		for _, c := range found {
			names = append(names, c.Name)
		}
		if got := strings.Join(names, " "); got != want {
			t.Errorf("%q: %q, want %q", query, got, want)
		}
	}
	for _, bad := range []string{"?q=%00", "?q=%FF", "?q=" + strings.Repeat("a", 101), "?cursor=x", "?cursor=0"} {
		expect(t, s.call(t, token, "GET", customersPath(s.a)+bad, ""), 400, `{"code":"invalid_request"}`)
	}

	// Вторая страница продолжает первую.
	s.exec(t, `INSERT INTO orders (tenant_id, number, guest_hash, idempotency_key, request_hash, customer_name, customer_phone, comment, lang,
		consent_version, method, address, landmark, subtotal_minor, discount_minor, total_minor, currency_code)
		SELECT tenant_id, number + n, guest_hash, uuidv7(), request_hash, 'Новый', '+9929100000' || lpad(n::text, 2, '0'), comment, lang,
		consent_version, method, address, landmark, subtotal_minor, discount_minor, total_minor, currency_code
		FROM orders, generate_series(1, 49) n WHERE number = 1004`)
	page, next := list("")
	if len(page) != 50 || page[0].LastOrderNumber != 1053 || next != "1004" {
		t.Fatalf("page of %d, next %q", len(page), next)
	}
	if page, next = list("?cursor=" + next); len(page) != 1 || page[0].Name != "Зарина" || next != "" {
		t.Errorf("second page = %+v, next %q", page, next)
	}
}

func TestCustomerAccess(t *testing.T) {
	s, owner, category := openShop(t)
	variant := sell(t, s, owner, category, "5", nil).Variants[0].ID
	s.placeOrder(t, 1, variant, "1", "75.00", nil)
	for role, status := range map[string]int{"admin": 200, "manager": 200, "catalog_manager": 403, "analyst": 403} {
		if rec := s.call(t, s.member(t, s.a, role), "GET", customersPath(s.a), ""); rec.Code != status {
			t.Errorf("%s = %d, want %d", role, rec.Code, status)
		}
	}
	// Покупатели одного магазина не видны другому.
	ownerB := s.member(t, s.b, "owner")
	expect(t, s.call(t, ownerB, "GET", customersPath(s.a), ""), 404, notFound)
	expect(t, s.call(t, ownerB, "GET", customersPath(s.b), ""), 200, `{"customers":[],"next_cursor":null}`)
}
