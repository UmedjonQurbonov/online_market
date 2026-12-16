package httpapi

import (
	"testing"
	"time"
)

func overviewPath(storeID, days string) string {
	return "/admin/stores/" + storeID + "/overview?days=" + days
}

func TestOverview(t *testing.T) {
	s, token, category := openShop(t)
	const none = `{"statuses":{"cancelled":0,"completed":0,"confirmed":0,"new":0,"ready":0},"total":"0.00","average":null,"currency":"TJS","popular":[]}`
	expect(t, s.call(t, token, "GET", overviewPath(s.a, "30"), ""), 200, none)

	cheap := sell(t, s, token, category, "100", fields{"name_ru": "Клей", "name_tg": "Ширеш", "variants": []fields{{"sku": "K", "price": "0.01"}}})
	dear := sell(t, s, token, category, "100", fields{"name_ru": "Плитка", "variants": []fields{{"sku": "P", "price": "75"}}})
	k, p := cheap.Variants[0].ID, dear.Variants[0].ID
	first := s.placeOrder(t, 1, k, "1", "0.01", nil)
	second := s.placeOrder(t, 2, k, "2", "0.02", nil)
	s.placeOrder(t, 3, p, "2", "150.00", nil)
	cancelled := s.placeOrder(t, 4, p, "1", "75.00", nil)
	expectStatus(t, s.setStatus(t, token, cancelled, "new", "cancelled"), 200)
	expectStatus(t, s.setStatus(t, token, first, "new", "confirmed"), 200)

	glue := func(orders, total string) string {
		return `{"id":"` + cheap.ID + `","name_ru":"Клей","name_tg":"Ширеш","orders":` + orders + `,"total":"` + total + `"}`
	}
	tile := `{"id":"` + dear.ID + `","name_ru":"Плитка","name_tg":"","orders":1,"total":"150.00"}`
	all := `{"statuses":{"cancelled":1,"completed":0,"confirmed":1,"new":2,"ready":0},"total":"150.03","average":"50.01","currency":"TJS","popular":[` +
		glue("2", "0.03") + "," + tile + `]}`
	expect(t, s.call(t, token, "GET", overviewPath(s.a, "1"), ""), 200, all)

	// День начинается в полночь по Душанбе (UTC+5), а не по UTC.
	now := time.Now().In(time.FixedZone("Dushanbe", 5*60*60))
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	s.exec(t, "UPDATE orders SET created_at = $1", midnight)
	expect(t, s.call(t, token, "GET", overviewPath(s.a, "1"), ""), 200, all)
	s.exec(t, "UPDATE orders SET created_at = $2 WHERE id = $1", second, midnight.Add(-time.Second))
	s.exec(t, "UPDATE orders SET created_at = $2 WHERE id = $1", first, midnight.AddDate(0, 0, -6).Add(-time.Second))
	today := `{"statuses":{"cancelled":1,"completed":0,"confirmed":0,"new":1,"ready":0},"total":"150.00","average":"150.00","currency":"TJS","popular":[` + tile + `]}`
	expect(t, s.call(t, token, "GET", overviewPath(s.a, "1"), ""), 200, today)
	// При равном числе заказов выше товар с большей суммой. 150.02 / 2 = 75.01.
	week := `{"statuses":{"cancelled":1,"completed":0,"confirmed":0,"new":2,"ready":0},"total":"150.02","average":"75.01","currency":"TJS","popular":[` +
		tile + "," + glue("1", "0.02") + `]}`
	expect(t, s.call(t, token, "GET", overviewPath(s.a, "7"), ""), 200, week)
	expect(t, s.call(t, token, "GET", overviewPath(s.a, "30"), ""), 200, all)

	// Другой магазин этих заказов не видит.
	expect(t, s.call(t, s.member(t, s.b, "owner"), "GET", overviewPath(s.b, "30"), ""), 200, none)
	for _, days := range []string{"", "0", "2", "365", "x"} {
		expectStatus(t, s.call(t, token, "GET", overviewPath(s.a, days), ""), 400)
	}
}

func TestOverviewRoles(t *testing.T) {
	s := newShop(t)
	for role, status := range map[string]int{"owner": 200, "admin": 200, "manager": 200, "analyst": 200, "catalog_manager": 403} {
		expectStatus(t, s.call(t, s.member(t, s.a, role), "GET", overviewPath(s.a, "7"), ""), status)
	}
	expectStatus(t, s.call(t, s.member(t, s.b, "owner"), "GET", overviewPath(s.a, "7"), ""), 404)
}
