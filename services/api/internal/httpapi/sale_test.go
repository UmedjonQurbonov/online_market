package httpapi

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func salePath(storeID string) string { return "/admin/stores/" + storeID + "/sale" }

func saleBody(ends time.Time) string {
	return fmt.Sprintf(`{"ends_at":%q}`, ends.Format(time.RFC3339))
}

func TestSale(t *testing.T) {
	s := newShop(t)
	s.exec(t, "UPDATE stores SET published_at = now()")
	token, path := s.member(t, s.a, "owner"), salePath(s.a)
	ends := time.Now().Add(48 * time.Hour).Truncate(time.Minute).UTC()

	// Секунды отбрасываются.
	rec := s.call(t, token, "PUT", path, saleBody(ends.Add(42*time.Second)))
	want := `"sale_ends_at":"` + ends.Format(time.RFC3339) + `"`
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("set = %d %s", rec.Code, rec.Body)
	}
	if rec := request(t, s.router, "GET", "/public/stores/store-a"); !strings.Contains(rec.Body.String(), want) {
		t.Errorf("public store: %s", rec.Body)
	}
	if rec := request(t, s.router, "GET", "/public/stores/store-b"); !strings.Contains(rec.Body.String(), `"sale_ends_at":null`) {
		t.Errorf("store-b: %s", rec.Body)
	}
	// Цвета акцию не трогают.
	if rec := s.call(t, token, "PUT", brandingPath(s.a), colors("#ffcc00", "#102030")); !strings.Contains(rec.Body.String(), want) {
		t.Errorf("colors dropped sale: %s", rec.Body)
	}

	for _, wrong := range []time.Time{time.Now().Add(-time.Minute), time.Now().AddDate(0, 0, 91)} {
		expect(t, s.call(t, token, "PUT", path, saleBody(wrong)), 400, `{"code":"invalid_sale_end"}`)
	}
	expect(t, s.call(t, token, "PUT", path, `{"ends_at":"завтра"}`), 400, `{"code":"invalid_request"}`)
	for _, role := range []string{"manager", "catalog_manager", "analyst"} {
		expect(t, s.call(t, s.member(t, s.a, role), "PUT", path, saleBody(ends)), 403, forbidden)
	}

	if rec := s.call(t, token, "PUT", path, `{"ends_at":null}`); !strings.Contains(rec.Body.String(), `"sale_ends_at":null`) {
		t.Errorf("clear: %s", rec.Body)
	}
	log := brandingLog(t, s)
	if len(log) != 3 || !strings.HasSuffix(log[2], `{"sale_ends_at": {"new": null, "old": "`+ends.Format(time.RFC3339)+`"}}`) {
		t.Errorf("audit log:\n%s", strings.Join(log, "\n"))
	}

	// Прошедшая акция витрине не видна.
	s.exec(t, "UPDATE store_branding SET sale_ends_at = now() - interval '1 minute'")
	if rec := request(t, s.router, "GET", "/public/stores/store-a"); !strings.Contains(rec.Body.String(), `"sale_ends_at":null`) {
		t.Errorf("ended sale: %s", rec.Body)
	}
}

func TestListingOnSale(t *testing.T) {
	s, token, category := openShop(t)
	sell(t, s, token, category, "10", fields{"name_ru": "Без скидки", "variants": []fields{{"price": "10"}}})
	sell(t, s, token, category, "10", fields{"name_ru": "Со скидкой", "variants": []fields{{"price": "8", "old_price": "10"}}})
	l := getListing(t, s, fields{"on_sale": true})
	var names []string
	for _, p := range l.Products {
		names = append(names, p.NameRU+" "+p.Price+"/"+p.OldPrice)
	}
	if got := strings.Join(names, ", "); got != "Со скидкой 8.00/10.00" {
		t.Errorf("on sale: %s", got)
	}
	if l := getListing(t, s, nil); l.Total != 2 {
		t.Errorf("all: %d", l.Total)
	}
}
