package database_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

// newTenants создаёт магазины A и B (не опубликованы) и таблицу notes
// по образцу из миграции 00003, с одной записью у каждого магазина.
func newTenants(t *testing.T) (db testdb.DB, a, b pgtype.UUID) {
	t.Helper()
	db = testdb.New(t)
	ctx := t.Context()
	for slug, id := range map[string]*pgtype.UUID{"store-a": &a, "store-b": &b} {
		err := db.Owner.QueryRow(ctx, "INSERT INTO stores (slug, name) VALUES ($1, $1) RETURNING id", slug).Scan(id)
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.Owner.Exec(ctx, `
		CREATE TABLE notes (
			id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			tenant_id uuid NOT NULL REFERENCES stores (id),
			body      text NOT NULL
		);
		ALTER TABLE notes ENABLE ROW LEVEL SECURITY;
		CREATE POLICY notes_tenant ON notes TO market_app
			USING (tenant_id = current_tenant_id())
			WITH CHECK (tenant_id = current_tenant_id());
		GRANT SELECT, INSERT, UPDATE, DELETE ON notes TO market_app;`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Owner.Exec(ctx, "INSERT INTO notes (tenant_id, body) VALUES ($1, 'a'), ($2, 'b')", a, b); err != nil {
		t.Fatal(err)
	}
	return db, a, b
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func texts(t *testing.T, q querier, sql string) []string {
	t.Helper()
	rows, err := q.Query(t.Context(), sql)
	if err != nil {
		t.Fatal(err)
	}
	result, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func expectTexts(t *testing.T, q querier, sql string, want ...string) {
	t.Helper()
	if got := texts(t, q, sql); !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", sql, got, want)
	}
}

func TestTenantCannotTouchAnotherTenant(t *testing.T) {
	db, a, b := newTenants(t)
	ctx := t.Context()

	err := db.App.WithTenantTx(ctx, a, func(tx pgx.Tx) error {
		expectTexts(t, tx, "SELECT body FROM notes", "a")
		expectTexts(t, tx, "SELECT slug FROM stores", "store-a")

		for _, sql := range []string{
			"UPDATE notes SET body = 'hacked' WHERE tenant_id = $1",
			"DELETE FROM notes WHERE tenant_id = $1",
		} {
			tag, err := tx.Exec(ctx, sql, b)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("%s affected %d rows of another tenant", sql, tag.RowsAffected())
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Создать запись для B или передать ему свою нельзя.
	for _, sql := range []string{
		"INSERT INTO notes (tenant_id, body) VALUES ($1, 'x')",
		"UPDATE notes SET tenant_id = $1",
	} {
		err := db.App.WithTenantTx(ctx, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql, b)
			return err
		})
		if pgError(err).Code != insufficientPrivilege {
			t.Errorf("%s: error = %v, want %s", sql, err, insufficientPrivilege)
		}
	}

	expectTexts(t, db.Owner, "SELECT body FROM notes ORDER BY body", "a", "b")
}

func TestNoTenantContext(t *testing.T) {
	db, a, _ := newTenants(t)
	ctx := t.Context()

	// Одно и то же соединение до и после работы с магазином A.
	conn, err := db.App.Pool().Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	expectTexts(t, conn, "SELECT body FROM notes")
	expectTexts(t, conn, "SELECT slug FROM stores")
	pid := conn.Conn().PgConn().PID()
	conn.Release()

	failure := errors.New("stop")
	for _, want := range []error{nil, failure} { // commit и rollback
		err := db.App.WithTenantTx(ctx, a, func(tx pgx.Tx) error {
			if got := tx.Conn().PgConn().PID(); got != pid {
				t.Fatalf("connection was not reused: pid %d, want %d", got, pid)
			}
			expectTexts(t, tx, "SELECT body FROM notes", "a")
			return want
		})
		if !errors.Is(err, want) {
			t.Fatalf("WithTenantTx error = %v, want %v", err, want)
		}
		expectTexts(t, db.App.Pool(), "SELECT pg_backend_pid()::text", fmt.Sprint(pid))
		expectTexts(t, db.App.Pool(), "SELECT body FROM notes")
		expectTexts(t, db.App.Pool(), "SELECT slug FROM stores")
	}

	_, err = db.App.Pool().Exec(ctx, "INSERT INTO notes (tenant_id, body) VALUES ($1, 'x')", a)
	if pgError(err).Code != insufficientPrivilege {
		t.Errorf("insert without context: error = %v, want %s", err, insufficientPrivilege)
	}
}

func TestWithTenantTxRollsBackOnError(t *testing.T) {
	db, a, _ := newTenants(t)
	failure := errors.New("stop")
	err := db.App.WithTenantTx(t.Context(), a, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "INSERT INTO notes (tenant_id, body) VALUES ($1, 'x')", a); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("error = %v, want %v", err, failure)
	}
	expectTexts(t, db.Owner, "SELECT body FROM notes ORDER BY body", "a", "b")
}

func TestWithTenantTxRequiresTenant(t *testing.T) {
	db := testdb.New(t)
	err := db.App.WithTenantTx(t.Context(), pgtype.UUID{}, func(pgx.Tx) error {
		t.Error("fn called without tenant")
		return nil
	})
	if err == nil {
		t.Error("WithTenantTx without tenant succeeded, want error")
	}
}

func TestParallelTenantsShareOnePool(t *testing.T) {
	db, a, b := newTenants(t)
	ctx := t.Context()
	pool := db.App.Pool()
	const workers, iterations = 40, 25
	if int(pool.Config().MaxConns) >= workers {
		t.Fatalf("pool has %d connections, test needs fewer than %d", pool.Config().MaxConns, workers)
	}

	var wg sync.WaitGroup
	for i := range workers {
		own := []pgtype.UUID{a, b}[i%2]
		wg.Go(func() {
			for range iterations {
				err := db.App.WithTenantTx(ctx, own, func(tx pgx.Tx) error {
					if _, err := tx.Exec(ctx, "INSERT INTO notes (tenant_id, body) VALUES (current_tenant_id(), 'p')"); err != nil {
						return err
					}
					var foreign int
					err := tx.QueryRow(ctx, "SELECT count(*) FROM notes WHERE tenant_id <> $1", own).Scan(&foreign)
					if err == nil && foreign != 0 {
						err = fmt.Errorf("%d rows of another tenant are visible", foreign)
					}
					return err
				})
				if err != nil {
					t.Error(err)
					return
				}
				var visible int
				if err := pool.QueryRow(ctx, "SELECT count(*) FROM notes").Scan(&visible); err != nil || visible != 0 {
					t.Errorf("without context: %d rows visible, error %v", visible, err)
					return
				}
			}
		})
	}
	wg.Wait()

	for _, id := range []pgtype.UUID{a, b} {
		var count int
		if err := db.Owner.QueryRow(ctx, "SELECT count(*) FROM notes WHERE tenant_id = $1", id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if want := workers/2*iterations + 1; count != want {
			t.Errorf("tenant has %d notes, want %d", count, want)
		}
	}
}

func TestAppRoleCannotBypassRLS(t *testing.T) {
	db, _, _ := newTenants(t)
	for _, sql := range []string{
		"ALTER TABLE notes DISABLE ROW LEVEL SECURITY",
		"DROP POLICY notes_tenant ON notes",
		"SET LOCAL ROLE market_migrator",
		"SET LOCAL row_security = off; SELECT * FROM notes",
		"CREATE OR REPLACE FUNCTION current_tenant_id() RETURNS uuid LANGUAGE sql AS 'SELECT NULL::uuid'",
	} {
		if _, err := db.App.Pool().Exec(t.Context(), sql); pgError(err).Code != insufficientPrivilege {
			t.Errorf("%s: error = %v, want %s", sql, err, insufficientPrivilege)
		}
	}
}

// unprotectedTables возвращает таблицы, в которых данные магазина не закрыты
// стандартной политикой или которыми владеет не роль миграций.
func unprotectedTables(t *testing.T, owner *pgxpool.Pool) []string {
	t.Helper()
	return texts(t, owner, `
		SELECT c.relname::text
		FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace
		  AND c.relkind IN ('r', 'p')
		  AND c.relname NOT IN (
			'goose_db_version',
			-- проверяются отдельно: TestUserContext, TestTenantCannotRenameAnotherStore
			'stores', 'store_members',
			'audit_log', -- только добавление: TestAuditLogIsAppendOnly, ADR-005
			-- общие для платформы, без данных магазинов
			'otp_codes', 'otp_sends', 'users', 'auth_identities', 'sessions',
			'platform_totp_uses', 'plans', 'telegram_phones',
			'user_passwords', 'login_attempts'
		  )
		  AND NOT (
			c.relrowsecurity
			AND c.relowner = 'market_migrator'::regrole
			AND EXISTS (
				SELECT FROM pg_attribute
				WHERE attrelid = c.oid AND attname = 'tenant_id' AND attnotnull
			)
			AND (
				SELECT count(*) = 1 AND bool_and(
					cmd = 'ALL'
					AND qual = '(tenant_id = current_tenant_id())'
					AND with_check = '(tenant_id = current_tenant_id())'
				)
				FROM pg_policies
				WHERE schemaname = 'public' AND tablename = c.relname
				-- ссылка покупателя читается по токену: TestOrderTokenContext, ADR-009
				AND (tablename, policyname, cmd, qual) IS DISTINCT FROM
					('order_links', 'order_links_token_read', 'SELECT', '(token_hash = current_order_token_hash())')
				-- предпросмотр магазина читается так же: TestPreviewTokenContext, ADR-010
				AND (tablename, policyname, cmd, qual) IS DISTINCT FROM
					('store_previews', 'store_previews_token_read', 'SELECT', '(token_hash = current_preview_token_hash())')
				-- токен подключения Telegram читается так же: TestTelegramTokenContext, ADR-012
				AND (tablename, policyname, cmd, qual) IS DISTINCT FROM
					('telegram_tokens', 'telegram_tokens_token_read', 'SELECT', '(token_hash = current_telegram_token_hash())')
				-- очередь событий читает фоновый обработчик: TestWorkerContext, ADR-012
				AND (tablename, policyname, cmd, qual) IS DISTINCT FROM
					('outbox', 'outbox_worker_read', 'SELECT', 'is_worker()')
			)
		  )
		ORDER BY 1`)
}

// Новая таблица без защиты ломает этот тест. Исключение требует решения в ADR.
func TestTenantTablesAreProtected(t *testing.T) {
	if got := unprotectedTables(t, testdb.New(t).Owner); len(got) != 0 {
		t.Errorf("tables without tenant protection: %q", got)
	}
}

func TestUnprotectedTablesAreDetected(t *testing.T) {
	db, _, _ := newTenants(t) // notes защищена и не должна попасть в список
	_, err := db.Owner.Exec(t.Context(), `
		CREATE TABLE no_tenant (id int);
		CREATE TABLE no_rls (tenant_id uuid NOT NULL);
		CREATE TABLE open_policy (tenant_id uuid NOT NULL);
		ALTER TABLE open_policy ENABLE ROW LEVEL SECURITY;
		CREATE POLICY p ON open_policy USING (true) WITH CHECK (true);
		CREATE TABLE extra_policy (tenant_id uuid NOT NULL);
		ALTER TABLE extra_policy ENABLE ROW LEVEL SECURITY;
		CREATE POLICY p ON extra_policy
			USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());
		CREATE POLICY q ON extra_policy FOR SELECT USING (true);`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"extra_policy", "no_rls", "no_tenant", "open_policy"}
	if got := unprotectedTables(t, db.Owner); !slices.Equal(got, want) {
		t.Errorf("unprotected tables = %q, want %q", got, want)
	}
}
