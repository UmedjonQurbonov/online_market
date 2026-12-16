package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
)

func picture(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	return img
}

func pngFile(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, picture(w, h)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// phoneJPEG - снимок с EXIF, где записана модель телефона.
func phoneJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, picture(w, h), nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x0f\x00\x02\x00\x00\x00\x11\x00\x00\x00\x1a\x00\x00\x00\x00SecretPhoneModel\x00")
	segment := append([]byte{0xFF, 0xE1, byte((len(exif) + 2) >> 8), byte(len(exif) + 2)}, exif...)
	return append(append(append([]byte{}, buf.Bytes()[:2]...), segment...), buf.Bytes()[2:]...)
}

func (s *shop) upload(t *testing.T, token, path string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	return s.sendFile(t, token, "POST", path, data)
}

func (s *shop) sendFile(t *testing.T, token, method, path string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set(clientIPHeader, testClientIP)
	req.Header.Set(internalKeyHeader, testInternalKey)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(csrfHeader, session.CSRFToken(token))
	return do(t, s.router, req)
}

type imageJSON struct {
	ID            string
	Width, Height int
	URLs          map[string]string
}

func decodeImage(t *testing.T, rec *httptest.ResponseRecorder) imageJSON {
	t.Helper()
	var got imageJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 201 {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	return got
}

// savedFiles - все файлы хранилища относительно каталога.
func (s *shop) savedFiles(t *testing.T) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(s.files, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(s.files, path)
			found = append(found, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// contentTypeOf - тип файла по имени размера.
func contentTypeOf(size string) string {
	if size == "share" {
		return "image/jpeg"
	}
	return "image/webp"
}

func filesOf(storeID, productID string, ids ...string) []string {
	var want []string
	for _, id := range ids {
		for _, size := range images.Sizes {
			want = append(want, fmt.Sprintf("stores/%s/products/%s/%s/%s", storeID, productID, id, size.File()))
		}
	}
	slices.Sort(want)
	return want
}

func expectFiles(t *testing.T, s *shop, want []string) {
	t.Helper()
	got := s.savedFiles(t)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

func (s *shop) addProduct(t *testing.T, token, storeID, category string) string {
	t.Helper()
	return decodeProduct(t, s.call(t, token, "POST", productsPath(storeID), productBody(category, nil)), 201).ID
}

func imageIDs(t *testing.T, s *shop, token, path string) []string {
	t.Helper()
	var p struct {
		Images    []imageJSON
		MainImage *map[string]string `json:"main_image"`
	}
	rec := s.call(t, token, "GET", path, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, i := range p.Images {
		ids = append(ids, i.ID)
	}
	if len(ids) == 0 && p.MainImage != nil || len(ids) > 0 && (p.MainImage == nil || (*p.MainImage)["thumb"] != p.Images[0].URLs["thumb"]) {
		t.Errorf("main_image %v does not match images %v", p.MainImage, p.Images)
	}
	return ids
}

func TestProductImages(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	category := addCategory(t, s, token, s.a, "Плитка", "")
	product := s.addProduct(t, token, s.a, category)
	path := productsPath(s.a) + "/" + product

	first := decodeImage(t, s.upload(t, token, path+"/images", phoneJPEG(t, 2000, 1000)))
	if first.Width != 1600 || first.Height != 800 {
		t.Errorf("size %dx%d", first.Width, first.Height)
	}
	expectFiles(t, s, filesOf(s.a, product, first.ID))

	// Файл открывается по адресу из ответа, без сессии, и не содержит EXIF.
	for size, url := range first.URLs {
		req := httptest.NewRequest("GET", url, nil)
		req.Header.Set(internalKeyHeader, testInternalKey)
		rec := do(t, s.router, req)
		if rec.Code != 200 || rec.Header().Get("Content-Type") != contentTypeOf(size) || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
			!strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: %d %v", size, rec.Code, rec.Header())
		}
		if body := rec.Body.Bytes(); http.DetectContentType(body) != contentTypeOf(size) || bytes.Contains(body, []byte("SecretPhoneModel")) {
			t.Errorf("%s: wrong file", size)
		}
	}

	second := decodeImage(t, s.upload(t, token, path+"/images", pngFile(t, 30, 20)))
	if second.Width != 30 || second.Height != 20 {
		t.Errorf("small image was enlarged: %dx%d", second.Width, second.Height)
	}
	if got := imageIDs(t, s, token, path); !slices.Equal(got, []string{first.ID, second.ID}) {
		t.Errorf("order %v", got)
	}

	// Главной становится вторая, повтор ничего не меняет.
	for range 2 {
		rec := s.call(t, token, "POST", path+"/images/"+second.ID+"/main", "")
		var list struct{ Images []imageJSON }
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != 200 || len(list.Images) != 2 || list.Images[0].ID != second.ID {
			t.Fatalf("make main = %d %s", rec.Code, rec.Body)
		}
	}
	if got := imageIDs(t, s, token, path); !slices.Equal(got, []string{second.ID, first.ID}) {
		t.Errorf("order after main %v", got)
	}
	// В списке товаров - главная фотография.
	if rec := s.call(t, token, "GET", productsPath(s.a), ""); !strings.Contains(rec.Body.String(), `"main_image":{"thumb":"/files/stores/`+s.a+`/products/`+product+`/`+second.ID+`/thumb.webp"`) {
		t.Errorf("list: %s", rec.Body)
	}

	// Сохранение товара фотографии не трогает и возвращает их.
	update := s.call(t, token, "PUT", path, productBody(category, fields{"version": 1, "name_ru": "Другое название"}))
	if update.Code != 200 || !strings.Contains(update.Body.String(), second.ID) {
		t.Errorf("update = %d %s", update.Code, update.Body)
	}

	expect(t, s.call(t, token, "DELETE", path+"/images/"+second.ID, ""), 204, "")
	expect(t, s.call(t, token, "DELETE", path+"/images/"+second.ID, ""), 404, notFound)
	expectFiles(t, s, filesOf(s.a, product, first.ID))
	if got := imageIDs(t, s, token, path); !slices.Equal(got, []string{first.ID}) {
		t.Errorf("after delete %v", got)
	}

	// Вместе с товаром удаляются и файлы.
	expect(t, s.call(t, token, "DELETE", path, ""), 204, "")
	expectFiles(t, s, nil)

	var actions []string
	for _, entry := range auditLog(t, s.db) {
		if strings.Contains(entry, " image.") {
			actions = append(actions, strings.Join(strings.Fields(entry)[1:5], " "))
		}
	}
	want := []string{
		"image.add store-a " + product + ` {"image":`,
		"image.add store-a " + product + ` {"image":`,
		"image.delete store-a " + product + ` {"image":`,
	}
	if !slices.Equal(actions, want) {
		t.Errorf("audit = %q, want %q", actions, want)
	}
}

func TestImageRejected(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	product := s.addProduct(t, token, s.a, addCategory(t, s, token, s.a, "Плитка", ""))
	path := productsPath(s.a) + "/" + product + "/images"
	for name, c := range map[string]struct {
		data   []byte
		status int
		code   string
	}{
		"empty":      {nil, 400, "invalid_image"},
		"html":       {[]byte("<html><script>alert(1)</script></html>"), 400, "invalid_image"},
		"too many":   {append(pngFile(t, 10, 10), make([]byte, images.MaxBytes)...), 413, "image_too_large"},
		"huge sides": {pngFile(t, images.MaxSide+1, 1), 413, "image_too_large"},
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, s.upload(t, token, path, c.data), c.status, `{"code":"`+c.code+`"}`)
		})
	}
	expectFiles(t, s, nil)
}

// Тело больше лимита не читается целиком.
func TestImageBodyIsNotReadBeyondLimit(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	product := s.addProduct(t, token, s.a, addCategory(t, s, token, s.a, "Плитка", ""))
	body := &endless{}
	req := httptest.NewRequest("POST", productsPath(s.a)+"/"+product+"/images", body)
	req.Header.Set(clientIPHeader, testClientIP)
	req.Header.Set(internalKeyHeader, testInternalKey)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(csrfHeader, session.CSRFToken(token))
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	expect(t, rec, 413, `{"code":"image_too_large"}`)
	if body.read > images.MaxBytes+64<<10 {
		t.Errorf("read %d bytes", body.read)
	}
}

// endless - бесконечное тело запроса, read - сколько прочитано.
type endless struct{ read int }

func (e *endless) Read(p []byte) (int, error) {
	if e.read > 4*images.MaxBytes { // без лимита тест не зависнет
		return 0, io.EOF
	}
	e.read += len(p)
	return len(p), nil
}

func TestImagesOfForeignStore(t *testing.T) {
	s := newShop(t)
	ownerA, ownerB := s.member(t, s.a, "owner"), s.member(t, s.b, "owner")
	productA := s.addProduct(t, ownerA, s.a, addCategory(t, s, ownerA, s.a, "Плитка", ""))
	productB := s.addProduct(t, ownerB, s.b, addCategory(t, s, ownerB, s.b, "Плитка", ""))
	otherA := s.addProduct(t, ownerA, s.a, addCategory(t, s, ownerA, s.a, "Краска", ""))
	imageB := decodeImage(t, s.upload(t, ownerB, productsPath(s.b)+"/"+productB+"/images", pngFile(t, 20, 20)))
	imageA := decodeImage(t, s.upload(t, ownerA, productsPath(s.a)+"/"+productA+"/images", pngFile(t, 20, 20)))
	before := s.savedFiles(t)

	for _, path := range []string{
		productsPath(s.b) + "/" + productB, // чужой магазин
		productsPath(s.a) + "/" + productB, // чужой товар через свой магазин
	} {
		expect(t, s.upload(t, ownerA, path+"/images", pngFile(t, 20, 20)), 404, notFound)
		expect(t, s.call(t, ownerA, "DELETE", path+"/images/"+imageB.ID, ""), 404, notFound)
		expect(t, s.call(t, ownerA, "POST", path+"/images/"+imageB.ID+"/main", ""), 404, notFound)
	}
	// Фото своего магазина, но другого товара.
	wrong := productsPath(s.a) + "/" + otherA + "/images/" + imageA.ID
	expect(t, s.call(t, ownerA, "DELETE", wrong, ""), 404, notFound)
	expect(t, s.call(t, ownerA, "POST", wrong+"/main", ""), 404, notFound)
	// Адрес файла с чужим магазином или размером не открывается.
	for _, url := range []string{
		strings.Replace(imageB.URLs["full"], s.b, s.a, 1),
		strings.Replace(imageB.URLs["full"], "full.webp", "original.webp", 1),
		strings.Replace(imageB.URLs["full"], imageB.ID, "not-a-uuid", 1),
	} {
		req := httptest.NewRequest("GET", url, nil)
		req.Header.Set(internalKeyHeader, testInternalKey)
		if rec := httptest.NewRecorder(); true {
			s.router.ServeHTTP(rec, req)
			if rec.Code != 404 {
				t.Errorf("%s = %d", url, rec.Code)
			}
		}
	}
	if after := s.savedFiles(t); !slices.Equal(before, after) {
		t.Errorf("files changed: %v -> %v", before, after)
	}

	analyst := s.member(t, s.a, "analyst")
	path := productsPath(s.a) + "/" + productA + "/images"
	expect(t, s.upload(t, analyst, path, pngFile(t, 20, 20)), 403, forbidden)
	expect(t, s.call(t, analyst, "DELETE", path+"/"+imageA.ID, ""), 403, forbidden)
	expect(t, s.call(t, analyst, "POST", path+"/"+imageA.ID+"/main", ""), 403, forbidden)
	if got := imageIDs(t, s, analyst, productsPath(s.a)+"/"+productA); !slices.Equal(got, []string{imageA.ID}) {
		t.Errorf("analyst sees %v", got)
	}
}

// 12 одновременных загрузок: ровно 10 проходят, файлы остальных удалены.
func TestParallelImageUploads(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	product := s.addProduct(t, token, s.a, addCategory(t, s, token, s.a, "Плитка", ""))
	path := productsPath(s.a) + "/" + product + "/images"
	data := pngFile(t, 20, 20)
	statuses := make([]int, 12)
	ids := make([]string, 12)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() {
			req := httptest.NewRequest("POST", path, bytes.NewReader(data))
			req.Header.Set(internalKeyHeader, testInternalKey)
			req.Header.Set(clientIPHeader, testClientIP)
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set(csrfHeader, session.CSRFToken(token))
			rec := httptest.NewRecorder()
			s.router.ServeHTTP(rec, req)
			statuses[i] = rec.Code
			var got imageJSON
			_ = json.Unmarshal(rec.Body.Bytes(), &got)
			ids[i] = got.ID
		})
	}
	wg.Wait()
	created := []string{}
	for i, status := range statuses {
		switch status {
		case http.StatusCreated:
			created = append(created, ids[i])
		case http.StatusConflict:
		default:
			t.Errorf("status %d", status)
		}
	}
	if len(created) != 10 {
		t.Errorf("%d uploads succeeded, want 10: %v", len(created), statuses)
	}
	expectFiles(t, s, filesOf(s.a, product, created...))
	expect(t, s.upload(t, token, path, data), 409, `{"code":"image_limit_reached"}`)
	// После удаления снова есть место.
	expect(t, s.call(t, token, "DELETE", path+"/"+created[0], ""), 204, "")
	decodeImage(t, s.upload(t, token, path, data))
}

// Если строка не записалась, файлы не остаются.
func TestImageFilesRemovedOnDatabaseError(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	product := s.addProduct(t, token, s.a, addCategory(t, s, token, s.a, "Плитка", ""))
	s.exec(t, "REVOKE INSERT (tenant_id, id, product_id, position, width, height) ON product_images FROM market_app")
	expect(t, s.upload(t, token, productsPath(s.a)+"/"+product+"/images", pngFile(t, 20, 20)), 500, `{"code":"internal"}`)
	expectFiles(t, s, nil)
	if _, err := os.Stat(s.files); err != nil {
		t.Fatal(err)
	}
}
