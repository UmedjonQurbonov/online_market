package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
)

func bannersPath(storeID string) string { return "/admin/stores/" + storeID + "/banners" }

func categoryImagePath(storeID, categoryID string) string {
	return categoriesPath(storeID) + "/" + categoryID + "/image"
}

// sizeFiles - файлы всех размеров одной картинки в папке folder магазина.
func sizeFiles(storeID, folder string, ids ...string) []string {
	var want []string
	for _, id := range ids {
		for _, size := range images.Sizes {
			want = append(want, fmt.Sprintf("stores/%s/%s/%s/%s", storeID, folder, id, size.File()))
		}
	}
	slices.Sort(want)
	return want
}

func decodeBanners(t *testing.T, rec *httptest.ResponseRecorder, code int) []imageJSON {
	t.Helper()
	var got struct{ Banners []imageJSON }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != code {
		t.Fatalf("banners = %d %s", rec.Code, rec.Body)
	}
	return got.Banners
}

func TestBanners(t *testing.T) {
	s := newShop(t)
	s.exec(t, "UPDATE stores SET published_at = now()")
	token, path := s.member(t, s.a, "owner"), bannersPath(s.a)

	first := decodeBanners(t, s.sendFile(t, token, "POST", path, pngFile(t, 2400, 900)), 201)
	if len(first) != 1 || first[0].Width != 1600 || first[0].Height != 600 {
		t.Fatalf("first: %+v", first)
	}
	s.sendFile(t, token, "POST", path, pngFile(t, 30, 10))
	list := decodeBanners(t, s.sendFile(t, token, "POST", path, pngFile(t, 30, 10)), 201)
	if len(list) != 3 || list[0].ID != first[0].ID {
		t.Fatalf("order: %+v", list)
	}
	expect(t, s.sendFile(t, token, "POST", path, pngFile(t, 30, 10)), 409, `{"code":"image_limit_reached"}`)
	ids := []string{list[0].ID, list[1].ID, list[2].ID}
	expectFiles(t, s, sizeFiles(s.a, "banners", ids...))

	// Баннеры видны на витрине и открываются без сессии. У магазина B их нет.
	if rec := request(t, s.router, "GET", "/public/stores/store-a"); !strings.Contains(rec.Body.String(), list[2].URLs["full"]) {
		t.Errorf("public store: %s", rec.Body)
	}
	if rec := request(t, s.router, "GET", list[1].URLs["card"]); rec.Code != 200 {
		t.Errorf("file: %d", rec.Code)
	}
	expect(t, request(t, s.router, "GET", strings.Replace(list[1].URLs["card"], s.a, s.b, 1)), 404, notFound)
	expect(t, s.call(t, token, "DELETE", bannersPath(s.b)+"/"+ids[0], ""), 404, notFound)
	expect(t, s.call(t, token, "DELETE", path+"/not-an-id", ""), 404, notFound)

	// Цвета баннеры не трогают.
	if got := decodeBanners(t, s.call(t, token, "PUT", brandingPath(s.a), colors("#ffcc00", "#102030")), 200); len(got) != 3 {
		t.Errorf("colors dropped banners: %+v", got)
	}

	left := decodeBanners(t, s.call(t, token, "DELETE", path+"/"+ids[1], ""), 200)
	if len(left) != 2 || left[0].ID != ids[0] || left[1].ID != ids[2] {
		t.Errorf("after delete: %+v", left)
	}
	expectFiles(t, s, sizeFiles(s.a, "banners", ids[0], ids[2]))
	expect(t, s.call(t, token, "DELETE", path+"/"+ids[1], ""), 404, notFound)
	// Освободилось место: новый баннер встаёт последним.
	again := decodeBanners(t, s.sendFile(t, token, "POST", path, pngFile(t, 30, 10)), 201)
	if len(again) != 3 || again[1].ID != ids[2] {
		t.Errorf("after add: %+v", again)
	}

	log := brandingLog(t, s)
	if len(log) != 6 || !strings.HasSuffix(log[4], `{"banner": {"new": null, "old": "`+ids[1]+`"}}`) {
		t.Errorf("audit log:\n%s", strings.Join(log, "\n"))
	}
}

func TestBannerRoles(t *testing.T) {
	s := newShop(t)
	for _, role := range []string{"manager", "catalog_manager", "analyst"} {
		token := s.member(t, s.a, role)
		expect(t, s.sendFile(t, token, "POST", bannersPath(s.a), pngFile(t, 10, 10)), 403, `{"code":"forbidden"}`)
	}
	expectFiles(t, s, nil)
}

func TestCategoryImage(t *testing.T) {
	s := newShop(t)
	s.exec(t, "UPDATE stores SET published_at = now()")
	token := s.member(t, s.a, "owner")
	category := addCategory(t, s, token, s.a, "Фрукты", "")
	path := categoryImagePath(s.a, category)
	expect(t, s.call(t, token, "DELETE", path, ""), 204, "") // удалять нечего

	rec := s.sendFile(t, token, "PUT", path, pngFile(t, 900, 900))
	var first imageJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil || rec.Code != 200 || first.Width != 900 {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	expectFiles(t, s, sizeFiles(s.a, "categories", first.ID))
	for _, url := range []string{categoriesPath(s.a), "/public/stores/store-a/categories"} {
		var got string
		if strings.HasPrefix(url, "/public") {
			got = request(t, s.router, "GET", url).Body.String()
		} else {
			got = s.call(t, token, "GET", url, "").Body.String()
		}
		if !strings.Contains(got, first.URLs["card"]) {
			t.Errorf("%s: %s", url, got)
		}
	}
	if rec := request(t, s.router, "GET", first.URLs["thumb"]); rec.Code != 200 {
		t.Errorf("file: %d", rec.Code)
	}
	// Переименование фото не теряет.
	if rec := s.call(t, token, "PUT", categoriesPath(s.a)+"/"+category, categoryBody("Свежие фрукты", "", "")); !strings.Contains(rec.Body.String(), first.ID) {
		t.Errorf("rename: %s", rec.Body)
	}

	// Новое фото заменяет прежнее, файлы прежнего удаляются.
	rec = s.sendFile(t, token, "PUT", path, phoneJPEG(t, 30, 20))
	var second imageJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &second); err != nil || second.ID == first.ID {
		t.Fatalf("second = %d %s", rec.Code, rec.Body)
	}
	expectFiles(t, s, sizeFiles(s.a, "categories", second.ID))

	expect(t, s.sendFile(t, token, "PUT", path, []byte("<svg/>")), 400, `{"code":"invalid_image"}`)
	expect(t, s.sendFile(t, token, "PUT", categoryImagePath(s.b, category), pngFile(t, 10, 10)), 404, notFound)
	other := s.member(t, s.b, "owner")
	expect(t, s.sendFile(t, other, "PUT", categoryImagePath(s.b, category), pngFile(t, 10, 10)), 404, notFound)
	for _, role := range []string{"manager", "analyst"} {
		expect(t, s.sendFile(t, s.member(t, s.a, role), "PUT", path, pngFile(t, 10, 10)), 403, `{"code":"forbidden"}`)
	}
	expectFiles(t, s, sizeFiles(s.a, "categories", second.ID))

	// Удаление категории удаляет и её фото.
	expect(t, s.call(t, token, "DELETE", categoriesPath(s.a)+"/"+category, ""), 204, "")
	expectFiles(t, s, nil)
	expect(t, s.sendFile(t, token, "PUT", path, pngFile(t, 10, 10)), 404, notFound)
	expectFiles(t, s, nil)

	log := slices.DeleteFunc(auditLog(t, s.db), func(line string) bool { return !strings.Contains(line, `"image"`) })
	if len(log) != 2 || !strings.HasSuffix(log[1], `{"image": {"new": "`+second.ID+`", "old": "`+first.ID+`"}}`) {
		t.Errorf("audit log:\n%s", strings.Join(log, "\n"))
	}
}

func TestCategoryImageRemoved(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	category := addCategory(t, s, token, s.a, "Фрукты", "")
	path := categoryImagePath(s.a, category)
	if rec := s.sendFile(t, token, "PUT", path, pngFile(t, 20, 20)); rec.Code != 200 {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	expect(t, s.call(t, token, "DELETE", path, ""), 204, "")
	expectFiles(t, s, nil)
	if rec := s.call(t, token, "GET", categoriesPath(s.a), ""); !strings.Contains(rec.Body.String(), `"image":null`) {
		t.Errorf("list: %s", rec.Body)
	}
}
