package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func publicationPath(storeID string) string { return "/admin/stores/" + storeID + "/publication" }

// openPreview создаёт ссылку предпросмотра и возвращает её токен.
func openPreview(t *testing.T, s *shop, token, storeID string) string {
	t.Helper()
	rec := s.call(t, token, "POST", "/admin/stores/"+storeID+"/previews", "")
	var created previewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 201 || len(created.Token) != 43 {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	return created.Token
}

// visit - запрос витрины с токеном предпросмотра.
func visit(t *testing.T, s *shop, method, path, body, preview string) *httptest.ResponseRecorder {
	t.Helper()
	req := newRequest(method, path, body, testInternalKey)
	req.Header.Set(previewTokenHeader, preview)
	return do(t, s.router, req)
}

func TestPublication(t *testing.T) {
	s, owner, category := openShop(t)
	s.exec(t, "UPDATE stores SET published_at = NULL")
	s.exec(t, "DELETE FROM store_checkout")
	path := publicationPath(s.a)
	state := func(want string) {
		t.Helper()
		expect(t, s.call(t, owner, "GET", path, ""), 200, want)
	}
	const notReady = `{"code":"store_not_ready"}`

	state(`{"published":false,"missing":["phone","method","product"]}`)
	expect(t, s.call(t, owner, "PUT", path, ""), 409, notReady)

	expectStatus(t, s.call(t, owner, "PUT", checkoutPath(s.a), fullCheckout), 200)
	addProduct(t, s, owner, s.a, category, fields{"status": "draft"}) // черновик не считается
	state(`{"published":false,"missing":["product"]}`)
	expect(t, s.call(t, owner, "PUT", path, ""), 409, notReady)
	expect(t, request(t, s.router, "GET", "/public/stores/store-a"), 404, notFound)

	sell(t, s, owner, category, "0", nil)
	state(`{"published":false,"missing":[]}`)
	for range 2 { // повтор в лог не попадает
		expect(t, s.call(t, owner, "PUT", path, ""), 204, "")
	}
	state(`{"published":true,"missing":[]}`)
	expectStatus(t, request(t, s.router, "GET", "/public/stores/store-a"), 200)
	expect(t, request(t, s.router, "GET", "/public/stores/store-b"), 404, notFound)

	// Закрыть можно и тогда, когда условия уже не выполнены.
	s.exec(t, "DELETE FROM store_checkout")
	for range 2 {
		expect(t, s.call(t, owner, "DELETE", path, ""), 204, "")
	}
	state(`{"published":false,"missing":["phone","method"]}`)
	expect(t, request(t, s.router, "GET", "/public/stores/store-a"), 404, notFound)

	var log []string
	for _, entry := range auditLog(t, s.db) {
		if strings.Contains(entry, "publish") {
			log = append(log, strings.SplitN(entry, " ", 2)[1])
		}
	}
	if want := []string{"store.publish store-a store {}", "store.unpublish store-a store {}"}; !slices.Equal(log, want) {
		t.Errorf("audit log: %q", log)
	}
}

func TestPublicationRoles(t *testing.T) {
	s := newShop(t)
	for _, role := range []string{"manager", "catalog_manager", "analyst"} {
		token := s.member(t, s.a, role)
		expectStatus(t, s.call(t, token, "GET", publicationPath(s.a), ""), 200)
		expect(t, s.call(t, token, "PUT", publicationPath(s.a), ""), 403, forbidden)
		expect(t, s.call(t, token, "DELETE", publicationPath(s.a), ""), 403, forbidden)
		expect(t, s.call(t, token, "POST", "/admin/stores/"+s.a+"/previews", ""), 403, forbidden)
	}
}

func TestPreview(t *testing.T) {
	s, owner, category := openShop(t)
	id := sell(t, s, owner, category, "100", nil).Variants[0].ID
	s.exec(t, "UPDATE stores SET published_at = NULL")
	token := openPreview(t, s, owner, s.a)

	const path = "/public/stores/store-a"
	if rec := visit(t, s, "GET", path, "", token); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"preview":true`) {
		t.Errorf("preview: %d %s", rec.Code, rec.Body)
	}
	for _, r := range [][3]string{
		{"GET", "/categories", ""},
		{"POST", "/products/search", `{}`},
		{"GET", "/products/1", ""},
		{"POST", "/cart", `{"lines":[{"variant_id":"` + id + `","quantity":"1"}],"method":null}`},
	} {
		expect(t, visit(t, s, r[0], path+r[1], r[2], ""), 404, notFound)
		if rec := visit(t, s, r[0], path+r[1], r[2], token); rec.Code == 404 {
			t.Errorf("%s: %s", r[1], rec.Body)
		}
	}

	// Заказать в предпросмотре нельзя.
	req := orderRequest(ordersPath, guest(1), key(1), orderBody(id, nil))
	req.Header.Set(previewTokenHeader, token)
	expect(t, do(t, s.router, req), 404, notFound)
	if n := s.count(t, "orders"); n != 0 {
		t.Errorf("%d orders", n)
	}

	// Токен открывает только свой магазин, неверный не открывает ничего.
	expect(t, visit(t, s, "GET", "/public/stores/store-b", "", token), 404, notFound)
	for _, bad := range []string{"", "x", token[:42], token + "="} {
		expect(t, visit(t, s, "GET", path, "", bad), 404, notFound)
	}

	// После публикации магазин открыт как обычно, и токен ничего не меняет.
	s.exec(t, "UPDATE stores SET published_at = now() WHERE slug = 'store-a'")
	if rec := visit(t, s, "GET", path, "", token); !strings.Contains(rec.Body.String(), `"preview":false`) {
		t.Errorf("published: %s", rec.Body)
	}
	s.exec(t, "UPDATE stores SET status = 'suspended', published_at = NULL WHERE slug = 'store-a'")
	expect(t, visit(t, s, "GET", path, "", token), 404, notFound)
	s.exec(t, "UPDATE stores SET status = 'active' WHERE slug = 'store-a'")

	// Ссылка живёт час, новая прежние не отменяет.
	if got := s.row(t, "SELECT expires_at - now() BETWEEN interval '59 min' AND interval '1 hour' AS ok FROM store_previews"); got != `[{"ok":true}]` {
		t.Errorf("lifetime: %s", got)
	}
	s.exec(t, "UPDATE store_previews SET expires_at = now()")
	expect(t, visit(t, s, "GET", path, "", token), 404, notFound)
	openPreview(t, s, owner, s.a)
	openPreview(t, s, owner, s.a)
	if n := s.count(t, "store_previews WHERE expires_at > now()"); n != 2 {
		t.Errorf("%d previews", n)
	}
}
