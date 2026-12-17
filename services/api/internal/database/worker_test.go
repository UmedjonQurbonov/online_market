package database_test

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

// Обработчик видит очередь и список всех магазинов, но не их данные, и ничего
// не может изменить. После транзакции контекст не остаётся в пуле.
func TestWorkerContext(t *testing.T) {
	db, storeA, storeB := newTenants(t)
	ctx := t.Context()
	if _, err := db.Owner.Exec(ctx, "INSERT INTO outbox (tenant_id, kind, payload) VALUES ($1, 'order.created', '{}'), ($2, 'order.created', '{}'), ($2, 'new.kind', '{}')", storeA, storeB); err != nil {
		t.Fatal(err)
	}
	const visible = "SELECT tenant_id::text FROM outbox"

	for range 10 { // больше, чем соединений в пуле
		err := db.App.WithWorkerTx(ctx, func(q *queries.Queries) error {
			events, err := q.DueEvents(ctx, queries.DueEventsParams{Kinds: []string{"order.created"}, MaxRows: 10})
			if err != nil {
				return err
			}
			if len(events) != 2 {
				t.Errorf("%d events", len(events))
			}
			stores, err := q.ListStoreIDs(ctx)
			if err != nil {
				return err
			}
			if !slices.Contains(stores, storeA) || !slices.Contains(stores, storeB) {
				t.Errorf("stores = %v", stores)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		expectTexts(t, db.App.Pool(), visible)
		expectTexts(t, db.App.Pool(), "SELECT slug FROM stores")
	}

	inWorkerTx := func(sql string, args ...any) error {
		t.Helper()
		tx, err := db.App.Pool().Begin(ctx) // без READ ONLY: проверяются политики
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "SELECT set_config('app.worker', 'on', true)"); err != nil {
			t.Fatal(err)
		}
		expectTexts(t, tx, "SELECT body FROM notes")
		tag, err := tx.Exec(ctx, sql, args...)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("%s: %d rows", sql, tag.RowsAffected())
		}
		return err
	}
	for _, sql := range []string{"UPDATE outbox SET attempts = 5", "DELETE FROM outbox", "UPDATE stores SET name = 'x'"} {
		if err := inWorkerTx(sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
	if err := inWorkerTx("INSERT INTO outbox (tenant_id, kind, payload) VALUES ($1, 'a.b', '{}')", storeA); pgError(err).Code != insufficientPrivilege {
		t.Errorf("insert: %v", err)
	}
	if err := db.App.WithTenantTx(ctx, storeA, func(tx pgx.Tx) error {
		expectTexts(t, tx, visible, storeA.String())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
