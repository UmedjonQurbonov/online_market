package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Новый маршрут из openapi.yaml проверяется автоматически.
func TestRoutesRequireInternalKey(t *testing.T) {
	wrong := map[string]string{
		"missing":   "",
		"different": strings.Repeat("x", len(testInternalKey)),
		"prefix":    testInternalKey[:len(testInternalKey)-1],
		"longer":    testInternalKey + "x",
	}
	checked := 0
	for path, item := range loadContract(t).Paths.Map() {
		if path == "/health" {
			continue
		}
		for method, operation := range item.Operations() {
			checked++
			if operation.Security == nil || len(*operation.Security) == 0 {
				t.Errorf("%s %s: openapi.yaml does not require the internal key", method, path)
			}
			for name, key := range wrong {
				t.Run(method+" "+path+" "+name, func(t *testing.T) {
					router := NewRouter(Deps{DB: fakeDatabase{}, Stores: brokenStores{}, OTP: brokenOTP{}, InternalKey: testInternalKey})
					rec := requestWithKey(t, router, method, strings.NewReplacer("{", "", "}", "").Replace(path), "", key)
					if rec.Code != http.StatusUnauthorized {
						t.Errorf("status = %d, want 401", rec.Code)
					}
					if got, want := strings.TrimSpace(rec.Body.String()), `{"code":"invalid_internal_key"}`; got != want {
						t.Errorf("body = %s, want %s", got, want)
					}
				})
			}
		}
	}
	if checked == 0 {
		t.Fatal("no routes checked")
	}
}

// Пустой ключ в настройках не должен открывать API запросам без заголовка.
func TestEmptyInternalKeyRejectsEverything(t *testing.T) {
	rec := requestWithKey(t, NewRouter(Deps{DB: fakeDatabase{}, Stores: brokenStores{}, OTP: brokenOTP{}, InternalKey: ""}), http.MethodGet, "/public/stores/any-store", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestHealthDoesNotRequireInternalKey(t *testing.T) {
	rec := requestWithKey(t, NewRouter(Deps{DB: fakeDatabase{}, InternalKey: testInternalKey}), http.MethodGet, "/health", "", "")
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestClientNetwork(t *testing.T) {
	for _, tc := range []struct {
		headers []string
		want    string // пусто - ошибка
	}{
		{[]string{"192.0.2.1"}, "192.0.2.1/32"},
		{[]string{"::ffff:192.0.2.1"}, "192.0.2.1/32"},
		{[]string{"2001:db8:1:2:3:4:5:6"}, "2001:db8:1:2::/64"},
		{nil, ""},
		{[]string{""}, ""},
		{[]string{"unknown"}, ""},
		{[]string{"192.0.2.1:443"}, ""},
		{[]string{"192.0.2.1, 198.51.100.1"}, ""},
		{[]string{"192.0.2.1", "198.51.100.1"}, ""},
		{[]string{"fe80::1%eth0"}, ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, value := range tc.headers {
			req.Header.Add(clientIPHeader, value)
		}
		got, err := clientNetwork(req)
		if tc.want == "" {
			if err == nil {
				t.Errorf("%q: got %v, want an error", tc.headers, got)
			}
			continue
		}
		if err != nil || got.String() != tc.want {
			t.Errorf("%q: got %v, %v; want %s", tc.headers, got, err, tc.want)
		}
	}
}
