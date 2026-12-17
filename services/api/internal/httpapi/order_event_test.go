package httpapi

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// Заказ и событие о нём записываются вместе: повтор запроса и отказ события не
// добавляют, а без события нет и заказа (ADR-012).
func TestOrderEvent(t *testing.T) {
	s, token, category := openShop(t)
	variant := sell(t, s, token, category, "10", nil).Variants[0].ID
	for _, status := range []int{201, 200} {
		expectOrder(t, s.order(t, guest(1), key(1), orderBody(variant, nil)), status, 1001, "75.00")
	}
	expectStatus(t, s.order(t, guest(1), key(2), orderBody(variant, fields{"total": "1.00"})), 409)
	const events = `SELECT e.kind, e.status, e.attempts, e.payload = jsonb_build_object('order_id', o.id) AS only_id, e.tenant_id = o.tenant_id AS same
		FROM outbox e, orders o`
	if got := s.row(t, events); got != `[{"kind":"order.created","status":"pending","attempts":0,"only_id":true,"same":true}]` {
		t.Errorf("events: %s", got)
	}

	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	s.exec(t, "REVOKE INSERT (tenant_id, kind, payload) ON outbox FROM market_app")
	expectStatus(t, s.order(t, guest(2), key(3), orderBody(variant, nil)), 500)
	if n := s.count(t, "orders"); n != 1 {
		t.Errorf("%d orders", n)
	}
	if got := s.level(t, variant); got != "10.000/1.000" {
		t.Errorf("stock: %s", got)
	}
	if !strings.Contains(log.String(), "add event order.created") {
		t.Errorf("log: %s", log.String())
	}
}
