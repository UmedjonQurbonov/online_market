package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/go-chi/chi/v5"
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
	err := chi.Walk(NewRouter(fakeDatabase{}).(chi.Routes),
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

func TestHealthResponsesMatchContract(t *testing.T) {
	contract, err := gorillamux.NewRouter(loadContract(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, db := range map[string]Database{
		"ok":          fakeDatabase{},
		"unavailable": fakeDatabase{err: errors.New("down")},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			route, params, err := contract.FindRoute(req)
			if err != nil {
				t.Fatal(err)
			}
			rec := request(db, http.MethodGet, "/health")
			err = openapi3filter.ValidateResponse(t.Context(), &openapi3filter.ResponseValidationInput{
				RequestValidationInput: &openapi3filter.RequestValidationInput{
					Request: req, PathParams: params, Route: route,
				},
				Status:  rec.Code,
				Header:  rec.Header(),
				Body:    rec.Result().Body,
				Options: &openapi3filter.Options{IncludeResponseStatus: true},
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
}
