package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const (
	pollInterval = 2 * time.Second
	parallel     = 4
	batch        = 20
	// lease - на сколько занято событие. Если процесс упал, через это время его
	// обработают снова.
	lease = time.Minute
	// handleTimeout меньше lease: пока обработчик работает, событие не возьмёт другой.
	handleTimeout = 50 * time.Second

	firstRetry = 10 * time.Second
	maxRetry   = time.Hour
	// giveUp - возраст, после которого неудачная попытка становится последней.
	giveUp = 24 * time.Hour

	// staleAfter - ожидание, о котором сообщается как об ошибке, не чаще staleRepeat.
	staleAfter  = 5 * time.Minute
	staleCheck  = time.Minute
	staleRepeat = time.Hour
)

// Event - событие, которое пора обработать.
type Event struct {
	ID        pgtype.UUID
	StoreID   pgtype.UUID
	Kind      Kind
	Payload   []byte
	CreatedAt time.Time
}

// Finish записывает результат события в той же транзакции, что и отметку о
// выполнении: после сбоя он не повторится.
type Finish func(ctx context.Context, q *queries.Queries) error

// Handler обрабатывает событие. Он может быть вызван повторно, поэтому изменения
// в базе возвращает в Finish (nil - изменений нет). Ошибка попадает в лог: в ней
// не должно быть секретов и данных покупателя.
type Handler func(ctx context.Context, event Event) (Finish, error)

// RetryAfterError - повторить не раньше, чем через After.
type RetryAfterError struct {
	After time.Duration
	Err   error
}

func (e *RetryAfterError) Error() string { return e.Err.Error() }
func (e *RetryAfterError) Unwrap() error { return e.Err }

// Database - доступ обработчика к базе.
type Database interface {
	WithWorkerTx(ctx context.Context, fn func(q *queries.Queries) error) error
	WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error
}

// Worker обрабатывает события всех магазинов. Событие без обработчика остаётся
// в очереди.
type Worker struct {
	db       Database
	handlers map[Kind]Handler
	kinds    []string
}

// NewWorker создаёт обработчик.
func NewWorker(db Database, handlers map[Kind]Handler) *Worker {
	w := &Worker{db: db, handlers: handlers}
	for _, kind := range slices.Sorted(maps.Keys(handlers)) {
		w.kinds = append(w.kinds, string(kind))
	}
	return w
}

// Run работает, пока не завершится ctx, и дожидается начатых событий.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	var checked, reported time.Time
	for {
		if err := w.process(ctx); err != nil && ctx.Err() == nil {
			slog.Error("outbox: find events", "error", err)
		}
		if now := time.Now(); now.Sub(checked) >= staleCheck {
			checked = now
			if now.Sub(reported) >= staleRepeat && w.stale(ctx) {
				reported = now
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// process обрабатывает готовые события, не больше batch за раз.
func (w *Worker) process(ctx context.Context) error {
	var due []queries.DueEventsRow
	err := w.db.WithWorkerTx(ctx, func(q *queries.Queries) error {
		var err error
		due, err = q.DueEvents(ctx, queries.DueEventsParams{Kinds: w.kinds, MaxRows: batch})
		return err
	})
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallel)
	for _, row := range due {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break // программа завершается, начатые события закончатся
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if err := w.handle(context.WithoutCancel(ctx), row.TenantID, row.ID); err != nil {
				slog.Error("outbox: save event", "event", row.ID.String(), "error", err)
			}
		})
	}
	wg.Wait()
	return nil
}

// handle занимает событие, выполняет его и записывает результат. Возвращает
// только ошибки базы: событие останется занятым и повторится после lease.
func (w *Worker) handle(ctx context.Context, storeID, id pgtype.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, handleTimeout)
	defer cancel()
	var claimed queries.ClaimEventRow
	err := w.inStore(ctx, storeID, func(q *queries.Queries) error {
		var err error
		claimed, err = q.ClaimEvent(ctx, queries.ClaimEventParams{ID: id, Lease: interval(lease), GiveUp: interval(giveUp)})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // событие взял другой обработчик
	}
	if err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	event := Event{ID: id, StoreID: storeID, Kind: Kind(claimed.Kind), Payload: claimed.Payload, CreatedAt: claimed.CreatedAt.Time}
	finish, failure := w.call(ctx, event)
	if failure == nil {
		failure = w.inStore(ctx, storeID, func(q *queries.Queries) error {
			if finish != nil {
				if err := finish(ctx, q); err != nil {
					return err
				}
			}
			return finishEvent(ctx, q, id, claimed.Attempts, "done")
		})
	}
	if failure == nil {
		return nil
	}

	// Время обработки могло закончиться, а записать неудачу нужно.
	ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if claimed.LastAttempt {
		slog.Error("event failed", "kind", event.Kind, "event", id.String(), "attempts", claimed.Attempts, "error", failure)
		return w.inStore(ctx, storeID, func(q *queries.Queries) error {
			return finishEvent(ctx, q, id, claimed.Attempts, "failed")
		})
	}
	delay := retryDelay(int(claimed.Attempts))
	var later *RetryAfterError
	if errors.As(failure, &later) {
		delay = max(delay, min(later.After, maxRetry))
	}
	slog.Warn("event will be retried", "kind", event.Kind, "event", id.String(), "attempts", claimed.Attempts, "after", delay, "error", failure)
	return w.inStore(ctx, storeID, func(q *queries.Queries) error {
		return q.RetryEvent(ctx, queries.RetryEventParams{ID: id, Attempts: claimed.Attempts, Delay: interval(delay)})
	})
}

// call превращает панику обработчика в ошибку: она не должна остановить API.
func (w *Worker) call(ctx context.Context, event Event) (finish Finish, err error) {
	defer func() {
		if reason := recover(); reason != nil {
			slog.Error("panic", "error", fmt.Sprint(reason), "event", event.Kind, "stack", string(debug.Stack()))
			err = errors.New("handler panicked")
		}
	}()
	handler, ok := w.handlers[event.Kind]
	if !ok {
		return nil, errors.New("no handler")
	}
	return handler(ctx, event)
}

func finishEvent(ctx context.Context, q *queries.Queries, id pgtype.UUID, attempts int32, status string) error {
	n, err := q.FinishEvent(ctx, queries.FinishEventParams{ID: id, Attempts: attempts, Status: status})
	if err == nil && n == 0 {
		return errors.New("event is taken by another worker")
	}
	return err
}

func (w *Worker) inStore(ctx context.Context, storeID pgtype.UUID, fn func(q *queries.Queries) error) error {
	return w.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error { return fn(queries.New(tx)) })
}

// stale сообщает об ошибке, если события ждут слишком долго.
func (w *Worker) stale(ctx context.Context) bool {
	var seconds int64
	err := w.db.WithWorkerTx(ctx, func(q *queries.Queries) error {
		var err error
		seconds, err = q.OldestPending(ctx, w.kinds)
		return err
	})
	if err != nil {
		return false // о недоступной базе уже сообщил process
	}
	waiting := time.Duration(seconds) * time.Second
	if waiting < staleAfter {
		return false
	}
	slog.Error("events are not processed for too long", "oldest", waiting.Round(time.Minute))
	return true
}

// retryDelay - пауза после неудачной попытки: 10 с, 20, 40 и так далее до часа.
func retryDelay(attempts int) time.Duration {
	delay := firstRetry
	for range attempts - 1 {
		if delay *= 2; delay >= maxRetry {
			return maxRetry
		}
	}
	return delay
}

func interval(d time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: d.Microseconds(), Valid: true}
}
