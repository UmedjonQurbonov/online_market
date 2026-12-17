package whatsapp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
)

var _ otp.Sender = (*Client)(nil)

const accepted = `{"messaging_product":"whatsapp","contacts":[{"input":"992900000001","wa_id":"992900000001"}],"messages":[{"id":"wamid.1"}]}`

func newClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewClient(Settings{PhoneID: "1055", Token: "secret-token", Template: "login_code"}, server.URL)
}

// Запрос - как в документации Meta, у таджикского языка тоже русский шаблон.
func TestSendCode(t *testing.T) {
	for _, lang := range []otp.Lang{otp.Russian, otp.Tajik} {
		c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
			var got, want any
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &got)
			_ = json.Unmarshal([]byte(`{"messaging_product":"whatsapp","recipient_type":"individual","to":"992900000001","type":"template",
				"template":{"name":"login_code","language":{"code":"ru"},"components":[
					{"type":"body","parameters":[{"type":"text","text":"123456"}]},
					{"type":"button","sub_type":"url","index":"0","parameters":[{"type":"text","text":"123456"}]}]}}`), &want)
			if r.Method != http.MethodPost || r.URL.String() != "/1055/messages" || r.Header.Get("Authorization") != "Bearer secret-token" || !reflect.DeepEqual(got, want) {
				t.Errorf("request: %s %s %s", r.Method, r.URL, body)
			}
			fmt.Fprint(w, accepted)
		})
		if err := c.SendCode(t.Context(), "+992900000001", "123456", lang); err != nil {
			t.Error(err)
		}
	}
}

func TestSendCodeErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"rejected": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"bad secret-token for 992900000001","code":190}}`)
		}, "HTTP 401, code 190"},
		"error with status 200": {func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"error":{"code":131042}}`) }, "HTTP 200, code 131042"},
		"not json":              {func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>123456</html>") }, "unexpected response"},
		"nothing accepted":      {func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"messages":[]}`) }, "unexpected response"},
		"redirect": {func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
		}, "HTTP 307"},
		"no response": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, "no response"},
	} {
		t.Run(name, func(t *testing.T) {
			requests := 0
			c := newClient(t, func(w http.ResponseWriter, r *http.Request) { requests++; tc.handler(w, r) })
			err := c.SendCode(t.Context(), "+992900000001", "123456", otp.Russian)
			if err == nil || !strings.Contains(err.Error(), tc.want) || requests != 1 {
				t.Fatalf("error = %v after %d requests, want %q", err, requests, tc.want)
			}
			for _, secret := range []string{"123456", "900000001", "secret-token"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error contains %q: %v", secret, err)
				}
			}
		})
	}
}

func TestSendCodeCancelled(t *testing.T) {
	c := newClient(t, func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // иначе сервер не заметит обрыва
		<-r.Context().Done()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := c.SendCode(ctx, "+992900000001", "123456", otp.Russian); err == nil {
		t.Error("cancelled request is accepted")
	}
}
