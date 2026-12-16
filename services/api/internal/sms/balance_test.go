package sms

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestCheckBalance(t *testing.T) {
	previous := slog.Default()
	defer slog.SetDefault(previous)
	for reply, want := range map[string]string{
		`{"balance":50}`:           "",
		`{"balance":49.9}`:         "sms balance is low",
		`{"error":{"code":"106"}}`: "check sms balance",
	} {
		var log bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
		o, _ := newOson(t, func(w http.ResponseWriter, _ *http.Request, _ int) { fmt.Fprint(w, reply) })
		checkBalance(context.Background(), o, 50)
		if want == "" && log.Len() > 0 || !strings.Contains(log.String(), want) {
			t.Errorf("%s: log %q, want %q", reply, &log, want)
		}
	}
}
