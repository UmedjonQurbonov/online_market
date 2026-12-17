package outbox

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

type queue struct {
	testdb.DB
	store pgtype.UUID
}

func newQueue(t *testing.T) queue {
	t.Helper()
	q := queue{DB: testdb.New(t)}
	if err := q.Owner.QueryRow(t.Context(), "INSERT INTO stores (slug, name) VALUES ('store-a', 'A') RETURNING id").Scan(&q.store); err != nil {
		t.Fatal(err)
	}
	return q
}

func (q queue) add(t *testing.T, kind Kind) {
	t.Helper()
	err := q.App.WithTenantTx(t.Context(), q.store, func(tx pgx.Tx) error {
		return Add(t.Context(), queries.New(tx), kind, OrderPayload{OrderID: q.store})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (q queue) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := q.Owner.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

// state - "статус попытки секунд-до-следующей" каждого события.
func (q queue) state(t *testing.T) string {
	t.Helper()
	var text string
	err := q.Owner.QueryRow(t.Context(), `SELECT coalesce(string_agg(concat_ws(' ', status, attempts,
		CASE WHEN status = 'pending' THEN round(extract(epoch FROM next_attempt_at - now()) / 10) * 10 END), ', ' ORDER BY id), '') FROM outbox`).Scan(&text)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func (q queue) process(t *testing.T, handler Handler) {
	t.Helper()
	if err := NewWorker(q.App, map[Kind]Handler{OrderCreated: handler}).process(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &log
}

func TestEventIsDoneOnce(t *testing.T) {
	q := newQueue(t)
	q.add(t, OrderCreated)
	q.add(t, "unknown.kind")
	var calls int
	for range 2 {
		q.process(t, func(_ context.Context, e Event) (Finish, error) {
			calls++
			if e.StoreID != q.store || e.Kind != OrderCreated || string(e.Payload) != `{"order_id": "`+q.store.String()+`"}` {
				t.Errorf("event = %+v %s", e, e.Payload)
			}
			return nil, nil
		})
	}
	if got := q.state(t); calls != 1 || got != "done 1, pending 0 0" {
		t.Errorf("%d calls, %s", calls, got)
	}
}

// Результат и отметка записываются вместе: если результат не записан, событие
// повторится, а если записан, то один раз.
func TestFinishIsAtomic(t *testing.T) {
	q := newQueue(t)
	captureLog(t)
	q.add(t, OrderCreated)
	failure := errors.New("no")
	for _, result := range []error{failure, nil} {
		q.exec(t, "UPDATE outbox SET next_attempt_at = now()")
		q.process(t, func(context.Context, Event) (Finish, error) {
			return func(ctx context.Context, tx *queries.Queries) error {
				if err := Add(ctx, tx, "next.step", OrderPayload{}); err != nil {
					return err
				}
				return result
			}, nil
		})
	}
	if got := q.state(t); got != "done 2, pending 0 0" {
		t.Errorf("state = %s", got)
	}
}

func TestRetryAndGiveUp(t *testing.T) {
	q := newQueue(t)
	log := captureLog(t)
	q.add(t, OrderCreated)
	fail := func(err error) Handler { return func(context.Context, Event) (Finish, error) { return nil, err } }
	steps := []struct {
		handler Handler
		want    string
	}{
		{fail(errors.New("down")), "pending 1 10"},
		{fail(errors.New("down")), "pending 2 20"},
		{fail(&RetryAfterError{After: 5 * time.Minute, Err: errors.New("slow down")}), "pending 3 300"},
		{fail(&RetryAfterError{After: 48 * time.Hour, Err: errors.New("slow down")}), "pending 4 3600"},
		{func(context.Context, Event) (Finish, error) { panic("boom") }, "pending 5 160"},
	}
	for _, step := range steps {
		q.process(t, step.handler)
		if got := q.state(t); got != step.want {
			t.Errorf("state = %s, want %s", got, step.want)
		}
		q.process(t, step.handler) // время ещё не пришло
		q.exec(t, "UPDATE outbox SET next_attempt_at = now()")
	}
	if strings.Contains(log.String(), "event failed") {
		t.Errorf("gave up too early: %s", log)
	}
	q.exec(t, "UPDATE outbox SET created_at = now() - interval '25 hours'")
	q.process(t, fail(errors.New("down")))
	if got := q.state(t); got != "failed 6" || strings.Count(log.String(), `level=ERROR msg="event failed"`) != 1 {
		t.Errorf("state = %s, log %s", got, log)
	}
}

func TestRetryDelay(t *testing.T) {
	for attempts, want := range map[int]time.Duration{1: 10 * time.Second, 3: 40 * time.Second, 9: 2560 * time.Second, 10: time.Hour, 1000: time.Hour} {
		if got := retryDelay(attempts); got != want {
			t.Errorf("retryDelay(%d) = %s, want %s", attempts, got, want)
		}
	}
}

// Несколько обработчиков не берут одно событие дважды.
func TestParallelWorkers(t *testing.T) {
	q := newQueue(t)
	const events = 15
	for range events {
		q.add(t, OrderCreated)
	}
	var calls atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			w := NewWorker(q.App, map[Kind]Handler{OrderCreated: func(context.Context, Event) (Finish, error) {
				calls.Add(1)
				time.Sleep(10 * time.Millisecond)
				return nil, nil
			}})
			if err := w.process(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := calls.Load(); n != events {
		t.Errorf("%d calls for %d events", n, events)
	}
	if got := q.state(t); strings.Count(got, "done 1") != events {
		t.Errorf("state = %s", got)
	}
}

// Процесс упал во время обработки: событие свободно после lease, а результат
// прежнего обработчика уже не записывается.
func TestLostLease(t *testing.T) {
	q := newQueue(t)
	captureLog(t)
	q.add(t, OrderCreated)
	q.process(t, func(context.Context, Event) (Finish, error) {
		if got := q.state(t); got != "pending 1 60" {
			t.Errorf("claimed: %s", got)
		}
		q.exec(t, "UPDATE outbox SET next_attempt_at = now()")
		q.process(t, func(context.Context, Event) (Finish, error) { return nil, nil })
		return func(ctx context.Context, tx *queries.Queries) error {
			return Add(ctx, tx, "twice.done", OrderPayload{})
		}, nil
	})
	if got := q.state(t); got != "done 2" {
		t.Errorf("state = %s", got)
	}
}

func TestStaleEventsAreReported(t *testing.T) {
	q := newQueue(t)
	log := captureLog(t)
	w := NewWorker(q.App, map[Kind]Handler{OrderCreated: nil})
	q.add(t, OrderCreated)
	q.add(t, "unknown.kind")
	q.exec(t, "UPDATE outbox SET created_at = now() - interval '1 hour' WHERE kind = 'unknown.kind'")
	if w.stale(t.Context()) {
		t.Error("fresh event is stale")
	}
	q.exec(t, "UPDATE outbox SET created_at = now() - interval '6 minutes'")
	if !w.stale(t.Context()) || !strings.Contains(log.String(), "level=ERROR") || !strings.Contains(log.String(), "oldest=6m0s") {
		t.Errorf("log: %s", log)
	}
}

// Run обрабатывает события сам и после остановки дожидается начатого.
func TestRun(t *testing.T) {
	q := newQueue(t)
	q.add(t, OrderCreated)
	ctx, cancel := context.WithCancel(t.Context())
	w := NewWorker(q.App, map[Kind]Handler{OrderCreated: func(context.Context, Event) (Finish, error) {
		cancel()
		time.Sleep(50 * time.Millisecond)
		return nil, nil
	}})
	w.Run(ctx)
	if got := q.state(t); got != "done 1" {
		t.Errorf("state = %s", got)
	}
}
