package httpapi

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

func checkoutPath(storeID string) string { return "/admin/stores/" + storeID + "/checkout-settings" }

const (
	noCheckout = `{"phone":"","pickup":{"enabled":false,"address_ru":"","address_tg":""},` +
		`"delivery":{"enabled":false,"price":null,"terms_ru":"","terms_tg":""},"currency":"TJS","ready":false}`
	fullCheckout = `{"phone":" 37 221-00-00 ","pickup":{"enabled":true,"address_ru":" Рудаки, 1 ","address_tg":" Рӯдакӣ, 1 "},` +
		`"delivery":{"enabled":true,"price":"15.5","terms_ru":" По городу ","terms_tg":" Дар шаҳр "}}`
	savedCheckout = `{"phone":"+992372210000","pickup":{"enabled":true,"address_ru":"Рудаки, 1","address_tg":"Рӯдакӣ, 1"},` +
		`"delivery":{"enabled":true,"price":"15.50","terms_ru":"По городу","terms_tg":"Дар шаҳр"},"currency":"TJS","ready":true}`
)

// checkoutLog - записи аудит-лога об этих настройках.
func checkoutLog(t *testing.T, s *shop) []string {
	t.Helper()
	return slices.DeleteFunc(auditLog(t, s.db), func(line string) bool { return !strings.Contains(line, " checkout.update ") })
}

func TestCheckoutSettingsFlow(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), checkoutPath(s.a)
	expect(t, s.call(t, token, "GET", path, ""), 200, noCheckout)
	// Сохранение пустой формы ничего не записывает.
	expect(t, s.call(t, token, "PUT", path, `{}`), 200, noCheckout)
	if n := s.count(t, "store_checkout"); n != 0 {
		t.Errorf("%d rows for empty settings", n)
	}

	expect(t, s.call(t, token, "PUT", path, fullCheckout), 200, savedCheckout)
	expect(t, s.call(t, token, "GET", path, ""), 200, savedCheckout)
	expect(t, s.call(t, token, "PUT", path, fullCheckout), 200, savedCheckout) // в лог не попадает

	// Выключенный способ хранит свои данные, доставка может быть бесплатной.
	change := strings.NewReplacer(`"pickup":{"enabled":true`, `"pickup":{"enabled":false`, `"15.5"`, `"0"`, `"15.50"`, `"0.00"`)
	expect(t, s.call(t, token, "PUT", path, change.Replace(fullCheckout)), 200, change.Replace(savedCheckout))
	expect(t, s.call(t, token, "GET", path, ""), 200, change.Replace(savedCheckout))

	// Магазин B не изменился, и его настройки владельцу A недоступны.
	expect(t, s.call(t, s.member(t, s.b, "owner"), "GET", checkoutPath(s.b), ""), 200, noCheckout)
	expect(t, s.call(t, token, "GET", checkoutPath(s.b), ""), 404, notFound)
	expect(t, s.call(t, token, "PUT", checkoutPath(s.b), fullCheckout), 404, notFound)

	log := checkoutLog(t, s)
	want := ` checkout.update store-a store {"delivery_price": {"new": "0.00", "old": "15.50"}, "pickup_enabled": {"new": false, "old": true}}`
	if len(log) != 2 || !strings.Contains(log[0], `"phone": {"new": "+992372210000", "old": ""}`) || !strings.HasSuffix(log[1], want) {
		t.Errorf("audit log:\n%s", strings.Join(log, "\n"))
	}
}

// Заказы можно принимать, если есть телефон и хотя бы один способ получения.
func TestCheckoutReady(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "admin")
	for _, c := range []struct {
		phone            string
		pickup, delivery bool
		ready            bool
	}{
		{"900000001", true, true, true}, {"900000001", true, false, true}, {"900000001", false, true, true},
		{"900000001", false, false, false}, {"", true, true, false},
	} {
		body := fmt.Sprintf(`{"phone":%q,"pickup":{"enabled":%t,"address_ru":"x"},"delivery":{"enabled":%t,"price":"1"}}`, c.phone, c.pickup, c.delivery)
		rec := s.call(t, token, "PUT", checkoutPath(s.a), body)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), fmt.Sprintf(`"ready":%t`, c.ready)) {
			t.Errorf("%+v: %d %s", c, rec.Code, rec.Body)
		}
	}
}

func TestCheckoutSettingsValidation(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), checkoutPath(s.a)
	long := strings.Repeat("ҷ", 301)
	for body, code := range map[string]string{
		`{"phone":"12345"}`:                                         "invalid_phone",
		`{"phone":"+79991234567"}`:                                  "unsupported_country",
		`{"pickup":{"enabled":true}}`:                               "invalid_pickup_address",
		`{"pickup":{"enabled":true,"address_ru":"  "}}`:             "invalid_pickup_address",
		`{"pickup":{"address_tg":"Рӯдакӣ"}}`:                        "invalid_pickup_address",
		`{"pickup":{"address_ru":"a\nb"}}`:                          "invalid_pickup_address",
		`{"pickup":{"address_ru":"` + long + `"}}`:                  "invalid_pickup_address",
		`{"pickup":{"address_ru":"x","address_tg":"` + long + `"}}`: "invalid_pickup_address",
		`{"delivery":{"enabled":true}}`:                             "invalid_delivery_price",
		`{"delivery":{"price":""}}`:                                 "invalid_delivery_price",
		`{"delivery":{"price":"-1"}}`:                               "invalid_delivery_price",
		`{"delivery":{"price":"1,5"}}`:                              "invalid_delivery_price",
		`{"delivery":{"price":"0.001"}}`:                            "invalid_delivery_price",
		`{"delivery":{"price":"10000000.01"}}`:                      "invalid_delivery_price",
		`{"delivery":{"terms_tg":"Дар шаҳр"}}`:                      "invalid_delivery_terms",
		`{"delivery":{"terms_ru":"` + long + `"}}`:                  "invalid_delivery_terms",
		`{"delivery":{"price":15}}`:                                 "invalid_request",
		`{"tenant_id":"` + s.b + `"}`:                               "invalid_request",
		`{"ready":true}`:                                            "invalid_request",
	} {
		expect(t, s.call(t, token, "PUT", path, body), 400, `{"code":"`+code+`"}`)
	}
	expect(t, s.call(t, token, "GET", path, ""), 200, noCheckout)

	longest := strings.Repeat("ҷ", 300)
	body := fmt.Sprintf(`{"pickup":{"address_ru":"%[1]s","address_tg":"%[1]s"},"delivery":{"price":"10000000","terms_ru":"%[1]s","terms_tg":"%[1]s"}}`, longest)
	if rec := s.call(t, token, "PUT", path, body); rec.Code != 200 || strings.Count(rec.Body.String(), longest) != 4 {
		t.Errorf("300 letters = %d %s", rec.Code, rec.Body)
	}
}

func TestCheckoutSettingsRoles(t *testing.T) {
	s := newShop(t)
	for role, canEdit := range map[string]bool{
		"owner": true, "admin": true, "manager": false, "catalog_manager": false, "analyst": false,
	} {
		s.exec(t, "DELETE FROM store_checkout")
		token := s.member(t, s.a, role)
		expect(t, s.call(t, token, "GET", checkoutPath(s.a), ""), 200, noCheckout)
		if canEdit {
			expect(t, s.call(t, token, "PUT", checkoutPath(s.a), fullCheckout), 200, savedCheckout)
		} else {
			expect(t, s.call(t, token, "PUT", checkoutPath(s.a), fullCheckout), 403, forbidden)
			expect(t, s.call(t, token, "GET", checkoutPath(s.a), ""), 200, noCheckout)
		}
	}
	// Настройки заблокированного магазина видны, но не меняются.
	token := s.member(t, s.a, "owner")
	s.exec(t, "UPDATE stores SET status = 'suspended'")
	expect(t, s.call(t, token, "PUT", checkoutPath(s.a), fullCheckout), 403, `{"code":"store_inactive"}`)
	if rec := s.call(t, token, "GET", checkoutPath(s.a), ""); rec.Code != 200 {
		t.Errorf("suspended store: %d", rec.Code)
	}
}

// Первое сохранение сразу с нескольких устройств: все запросы проходят, а
// прежние значения в аудит-логе идут по цепочке.
func TestParallelCheckoutSettings(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			body := fmt.Sprintf(`{"phone":"90000000%d"}`, i)
			if rec := s.call(t, token, "PUT", checkoutPath(s.a), body); rec.Code != 200 {
				t.Errorf("%d: %d %s", i, rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	log, previous := checkoutLog(t, s), ""
	if len(log) != 8 {
		t.Errorf("%d audit entries, want 8", len(log))
	}
	for _, line := range log {
		if !strings.Contains(line, `"old": "`+previous+`"}`) {
			t.Errorf("want old phone %q: %s", previous, line)
		}
		_, rest, _ := strings.Cut(line, `"new": "`)
		previous, _, _ = strings.Cut(rest, `"`)
	}
}
