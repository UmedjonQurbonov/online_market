package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
)

const defaultBranding = `"branding":{"primary_color":"#1e4fd8","secondary_color":"#ffffff","logo":null,"banners":[],"sale_ends_at":null}`

func brandingPath(storeID string) string { return "/admin/stores/" + storeID + "/branding" }
func logoPath(storeID string) string     { return "/admin/stores/" + storeID + "/logo" }

func colors(primary, secondary string) string {
	return fmt.Sprintf(`{"primary_color":%q,"secondary_color":%q}`, primary, secondary)
}

func brandingBody(primary, secondary string) string {
	return strings.TrimSuffix(colors(primary, secondary), "}") + `,"logo":null,"banners":[],"sale_ends_at":null}`
}

func logoFiles(storeID, id string) []string {
	var want []string
	for _, size := range images.Sizes {
		want = append(want, fmt.Sprintf("stores/%s/logo/%s/%s", storeID, id, size.File()))
	}
	slices.Sort(want)
	return want
}

func decodeLogo(t *testing.T, rec *httptest.ResponseRecorder) imageJSON {
	t.Helper()
	var got struct{ Logo *imageJSON }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || got.Logo == nil {
		t.Fatalf("logo = %d %s", rec.Code, rec.Body)
	}
	return *got.Logo
}

func brandingLog(t *testing.T, s *shop) []string {
	t.Helper()
	return slices.DeleteFunc(auditLog(t, s.db), func(line string) bool { return !strings.Contains(line, " branding.update ") })
}

func TestColors(t *testing.T) {
	s := newShop(t)
	s.exec(t, "UPDATE stores SET published_at = now()")
	token, path := s.member(t, s.a, "owner"), brandingPath(s.a)
	initial := brandingBody("#1e4fd8", "#ffffff")
	expect(t, s.call(t, token, "GET", path, ""), 200, initial)
	expect(t, s.call(t, token, "PUT", path, colors("#1E4FD8", "#FFFFFF")), 200, initial)
	if n := s.count(t, "store_branding"); n != 0 {
		t.Errorf("%d rows without changes", n)
	}

	saved := brandingBody("#ffcc00", "#102030")
	for range 2 { // повтор в лог не попадает
		expect(t, s.call(t, token, "PUT", path, colors("#FFcc00", "#102030")), 200, saved)
	}
	expect(t, s.call(t, token, "GET", path, ""), 200, saved)
	log := brandingLog(t, s)
	want := ` store-a store {"primary_color": {"new": "#ffcc00", "old": "#1e4fd8"}, "secondary_color": {"new": "#102030", "old": "#ffffff"}}`
	if len(log) != 1 || !strings.HasSuffix(log[0], want) {
		t.Errorf("audit log:\n%s", strings.Join(log, "\n"))
	}

	// Витрина A получает эти цвета, витрина B - нет.
	for slug, want := range map[string]string{"store-a": `"branding":` + saved, "store-b": defaultBranding} {
		if rec := request(t, s.router, "GET", "/public/stores/"+slug); !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %s", slug, rec.Body)
		}
	}
	expect(t, s.call(t, token, "GET", brandingPath(s.b), ""), 404, notFound)
	expect(t, s.call(t, token, "PUT", brandingPath(s.b), colors("#ffcc00", "#102030")), 404, notFound)

	for _, bad := range []string{"", "red", "#fff", "#ffcc0", "#ffcc000", "#ffcc0g", " #ffcc00", "#ffcc00\n", "#fff;}x", "var(--x)"} {
		expect(t, s.call(t, token, "PUT", path, colors(bad, "#102030")), 400, `{"code":"invalid_color"}`)
		expect(t, s.call(t, token, "PUT", path, colors("#102030", bad)), 400, `{"code":"invalid_color"}`)
	}
	expect(t, s.call(t, token, "PUT", path, `{"logo":null}`), 400, `{"code":"invalid_request"}`)
	expect(t, s.call(t, token, "GET", path, ""), 200, saved)
}

func TestLogo(t *testing.T) {
	s := newShop(t)
	s.exec(t, "UPDATE stores SET published_at = now()")
	token, path := s.member(t, s.a, "owner"), logoPath(s.a)
	expect(t, s.call(t, token, "DELETE", path, ""), 204, "") // удалять нечего

	first := decodeLogo(t, s.sendFile(t, token, "PUT", path, pngFile(t, 2000, 500)))
	if first.Width != 1600 || first.Height != 400 {
		t.Errorf("size %dx%d", first.Width, first.Height)
	}
	expectFiles(t, s, logoFiles(s.a, first.ID))
	// Логотип есть у магазина A и открывается без сессии, у B его нет.
	if rec := request(t, s.router, "GET", "/public/stores/store-a"); !strings.Contains(rec.Body.String(), first.URLs["card"]) {
		t.Errorf("public store: %s", rec.Body)
	}
	if rec := request(t, s.router, "GET", "/public/stores/store-b"); !strings.Contains(rec.Body.String(), defaultBranding) {
		t.Errorf("store-b: %s", rec.Body)
	}
	for size, url := range first.URLs {
		if rec := request(t, s.router, "GET", url); rec.Code != 200 || rec.Header().Get("Content-Type") != contentTypeOf(size) {
			t.Errorf("%s: %d %v", size, rec.Code, rec.Header())
		}
	}
	expect(t, request(t, s.router, "GET", strings.Replace(first.URLs["card"], s.a, s.b, 1)), 404, notFound)

	// Цвета логотип не трогают, и наоборот.
	if got := decodeLogo(t, s.call(t, token, "PUT", brandingPath(s.a), colors("#ffcc00", "#102030"))); got.ID != first.ID {
		t.Errorf("logo changed with colors")
	}
	rec := s.sendFile(t, token, "PUT", path, phoneJPEG(t, 30, 20))
	second := decodeLogo(t, rec)
	if second.ID == first.ID || !strings.Contains(rec.Body.String(), `"primary_color":"#ffcc00"`) {
		t.Errorf("second logo: %s", rec.Body)
	}
	expectFiles(t, s, logoFiles(s.a, second.ID)) // файлы прежнего удалены

	expect(t, s.sendFile(t, token, "PUT", path, []byte("<svg/>")), 400, `{"code":"invalid_image"}`)
	expect(t, s.sendFile(t, token, "PUT", path, append(pngFile(t, 10, 10), make([]byte, images.MaxBytes)...)), 413, `{"code":"image_too_large"}`)
	expect(t, s.sendFile(t, token, "PUT", logoPath(s.b), pngFile(t, 10, 10)), 404, notFound)
	expect(t, s.call(t, token, "DELETE", logoPath(s.b), ""), 404, notFound)
	expectFiles(t, s, logoFiles(s.a, second.ID))

	expect(t, s.call(t, token, "DELETE", path, ""), 204, "")
	expect(t, s.call(t, token, "GET", brandingPath(s.a), ""), 200, brandingBody("#ffcc00", "#102030"))
	expectFiles(t, s, nil)
	if log := brandingLog(t, s); len(log) != 4 || !strings.HasSuffix(log[3], `{"logo": {"new": null, "old": "`+second.ID+`"}}`) {
		t.Errorf("audit log:\n%s", strings.Join(log, "\n"))
	}
}

func TestBrandingRoles(t *testing.T) {
	s := newShop(t)
	body := colors("#ffcc00", "#102030")
	for _, role := range []string{"manager", "catalog_manager", "analyst"} {
		token := s.member(t, s.a, role)
		expect(t, s.call(t, token, "GET", brandingPath(s.a), ""), 200, brandingBody("#1e4fd8", "#ffffff"))
		expect(t, s.call(t, token, "PUT", brandingPath(s.a), body), 403, forbidden)
		expect(t, s.sendFile(t, token, "PUT", logoPath(s.a), pngFile(t, 10, 10)), 403, forbidden)
		expect(t, s.call(t, token, "DELETE", logoPath(s.a), ""), 403, forbidden)
	}
	admin := s.member(t, s.a, "admin")
	decodeLogo(t, s.sendFile(t, admin, "PUT", logoPath(s.a), pngFile(t, 10, 10)))
	s.exec(t, "UPDATE stores SET status = 'suspended'")
	expect(t, s.call(t, admin, "PUT", brandingPath(s.a), body), 403, `{"code":"store_inactive"}`)
	expect(t, s.call(t, admin, "DELETE", logoPath(s.a), ""), 403, `{"code":"store_inactive"}`)
}

// Одновременные загрузки: остаётся один логотип и только его файлы.
func TestParallelLogos(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	data := pngFile(t, 20, 20)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if rec := s.sendFile(t, token, "PUT", logoPath(s.a), data); rec.Code != 200 {
				t.Errorf("%d %s", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	logo := decodeLogo(t, s.call(t, token, "GET", brandingPath(s.a), ""))
	expectFiles(t, s, logoFiles(s.a, logo.ID))
}

// Если строка не записалась, файлы нового логотипа не остаются, прежний цел.
func TestLogoDatabaseError(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	logo := decodeLogo(t, s.sendFile(t, token, "PUT", logoPath(s.a), pngFile(t, 20, 20)))
	s.exec(t, "REVOKE UPDATE (logo_id) ON store_branding FROM market_app")
	expect(t, s.sendFile(t, token, "PUT", logoPath(s.a), pngFile(t, 20, 20)), 500, `{"code":"internal"}`)
	expect(t, s.call(t, token, "DELETE", logoPath(s.a), ""), 500, `{"code":"internal"}`)
	expectFiles(t, s, logoFiles(s.a, logo.ID))
}
