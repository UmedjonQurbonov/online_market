package sms

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

var _ Provider = (*Oson)(nil)

const (
	testPhone = "+992900000001"
	testText  = "Код: 123456"
)

// newOson запускает заглушку OsonSMS. handler получает номер запроса с единицы.
func newOson(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, n int)) (*Oson, *[]*http.Request) {
	t.Helper()
	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		handler(w, r, len(requests))
	}))
	t.Cleanup(server.Close)
	return NewOson(OsonSettings{Login: "shop", Token: "secret-token", Sender: "Market"}, server.URL), &requests
}

func TestOsonSend(t *testing.T) {
	o, requests := newOson(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"status":"ok","msg_id":"1"}`)
	})
	if err := o.Send(context.Background(), testPhone, testText); err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 {
		t.Fatalf("%d requests", len(*requests))
	}
	r := (*requests)[0]
	q := r.URL.Query()
	txn := q.Get("txn_id")
	q.Del("txn_id")
	want := url.Values{"login": {"shop"}, "from": {"Market"}, "phone_number": {"992900000001"}, "msg": {testText}, "is_confidential": {"true"}}
	if r.Method != http.MethodGet || r.URL.Path != "/sendsms_v1.php" || q.Encode() != want.Encode() || len(txn) != 32 {
		t.Errorf("request: %s %s", r.Method, r.URL)
	}
	if got := r.Header.Get("Authorization"); got != "Bearer secret-token" {
		t.Errorf("authorization %q", got)
	}
}

// Повтор идёт с тем же txn_id, а ответ «такой txn_id уже есть» - это успех.
func TestOsonRetry(t *testing.T) {
	o, requests := newOson(t, func(w http.ResponseWriter, _ *http.Request, n int) {
		if n == 1 {
			panic(http.ErrAbortHandler) // соединение оборвано без ответа
		}
		w.WriteHeader(http.StatusConflict)
		fmt.Fprint(w, `{"error":{"code":108,"msg":"Duplicate txn_id. It should be unique."}}`)
	})
	if err := o.Send(context.Background(), testPhone, testText); err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 2 || (*requests)[0].URL.Query().Get("txn_id") != (*requests)[1].URL.Query().Get("txn_id") {
		t.Errorf("%d requests, txn_id must not change", len(*requests))
	}
}

func TestOsonErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		handler  func(w http.ResponseWriter, r *http.Request, n int)
		want     string
		requests int
	}{
		{"rejected", func(w http.ResponseWriter, r *http.Request, _ int) {
			w.WriteHeader(http.StatusPaymentRequired)
			fmt.Fprintf(w, `{"error":{"code":"119","msg":%q}}`, "No money: "+r.URL.String())
		}, "HTTP 402, code 119", 1},
		{"error with status 200", func(w http.ResponseWriter, _ *http.Request, _ int) {
			fmt.Fprint(w, `{"error":{"code":106,"msg":"Incorrect Authorization"}}`)
		}, "HTTP 200, code 106", 1},
		{"not json", func(w http.ResponseWriter, _ *http.Request, _ int) { fmt.Fprint(w, "<html>123456</html>") }, "not JSON", 1},
		{"redirect", func(w http.ResponseWriter, r *http.Request, _ int) {
			http.Redirect(w, r, "/elsewhere?"+r.URL.RawQuery, http.StatusFound)
		}, "HTTP 302", 1},
		{"no response", func(http.ResponseWriter, *http.Request, int) { panic(http.ErrAbortHandler) }, "no response", osonAttempts},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, requests := newOson(t, tc.handler)
			err := o.Send(context.Background(), testPhone, testText)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			for _, secret := range []string{"123456", "900000001", "secret-token", "shop"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error contains %q: %v", secret, err)
				}
			}
			if len(*requests) != tc.requests {
				t.Errorf("%d requests, want %d", len(*requests), tc.requests)
			}
		})
	}
}

func TestOsonCancelled(t *testing.T) {
	o, requests := newOson(t, func(_ http.ResponseWriter, r *http.Request, _ int) { <-r.Context().Done() })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := o.Send(ctx, testPhone, testText); err == nil || len(*requests) > 1 {
		t.Errorf("error = %v, %d requests", err, len(*requests))
	}
}

func TestOsonBalance(t *testing.T) {
	for body, want := range map[string]float64{
		`{"balance":152.5,"timestamp":"2026-12-16 10:00:00"}`: 152.5,
		`{"balance":"7.25"}`: 7.25,
	} {
		o, requests := newOson(t, func(w http.ResponseWriter, _ *http.Request, _ int) { fmt.Fprint(w, body) })
		got, err := o.Balance(context.Background())
		if err != nil || got != want || (*requests)[0].URL.Path != "/check_balance.php" {
			t.Errorf("%s: %v, %v", body, got, err)
		}
	}
	o, _ := newOson(t, func(w http.ResponseWriter, _ *http.Request, _ int) { fmt.Fprint(w, `{"balance":null}`) })
	if _, err := o.Balance(context.Background()); err == nil {
		t.Error("null balance must be an error")
	}
}
