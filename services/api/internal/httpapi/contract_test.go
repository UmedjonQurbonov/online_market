package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/go-chi/chi/v5"
)

const (
	testInternalKey = "test-internal-key-0123456789abcdef"
	testClientIP    = "2001:db8::1"
)

func loadContract(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return doc
}

// Каждый маршрут описан в openapi.yaml, и каждый описанный маршрут существует.
func TestRoutesMatchContract(t *testing.T) {
	var documented, actual []string
	for path, item := range loadContract(t).Paths.Map() {
		for method := range item.Operations() {
			documented = append(documented, method+" "+path)
		}
	}
	err := chi.Walk(NewRouter(Deps{DB: fakeDatabase{}, InternalKey: testInternalKey}).(chi.Routes),
		func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			actual = append(actual, method+" "+route)
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(documented)
	slices.Sort(actual)
	if !slices.Equal(documented, actual) {
		t.Errorf("openapi.yaml and router differ:\ncontract: %v\nrouter:   %v", documented, actual)
	}
}

// request выполняет запрос от имени Next.js и сверяет ответ с openapi.yaml.
func request(t *testing.T, router http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	return requestWithKey(t, router, method, path, "", testInternalKey)
}

// post отправляет JSON от имени Next.js и сверяет ответ с openapi.yaml.
func post(t *testing.T, router http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return requestWithKey(t, router, http.MethodPost, path, body, testInternalKey)
}

func requestWithKey(t *testing.T, router http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, router, newRequest(method, path, body, key))
}

func newRequest(method, path, body, key string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set(clientIPHeader, testClientIP)
	if key != "" {
		req.Header.Set(internalKeyHeader, key)
	}
	return req
}

// do выполняет запрос и сверяет ответ с openapi.yaml.
func do(t *testing.T, router http.Handler, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	contract, err := gorillamux.NewRouter(loadContract(t))
	if err != nil {
		t.Fatal(err)
	}
	route, params, err := contract.FindRoute(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	err = openapi3filter.ValidateResponse(t.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request: req, PathParams: params, Route: route,
		},
		Status:  rec.Code,
		Header:  rec.Header(),
		Body:    io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
		Options: &openapi3filter.Options{IncludeResponseStatus: true},
	})
	if err != nil {
		t.Errorf("response does not match openapi.yaml: %v", err)
	}
	return rec
}
