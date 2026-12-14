package database

import (
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestOpenRequiresURL(t *testing.T) {
	if _, err := Open(t.Context(), ""); err == nil {
		t.Fatal("Open with empty URL succeeded, want error")
	}
}

// Проверяет роль приложения на настоящей базе с применёнными миграциями.
func TestAppRoleIsRestricted(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx := t.Context()
	pool, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var privileged, ownsDatabase, canUseSchema bool
	err = pool.QueryRow(ctx, `
		SELECT r.rolsuper OR r.rolbypassrls OR r.rolcreaterole,
		       pg_has_role(current_user, d.datdba, 'MEMBER'),
		       has_schema_privilege('public', 'USAGE')
		FROM pg_roles r, pg_database d
		WHERE r.rolname = current_user AND d.datname = current_database()`,
	).Scan(&privileged, &ownsDatabase, &canUseSchema)
	if err != nil {
		t.Fatal(err)
	}
	if privileged {
		t.Error("app role is superuser, can bypass RLS or create roles")
	}
	if ownsDatabase {
		t.Error("app role owns the database")
	}
	if !canUseSchema {
		t.Error("app role cannot use schema public: are migrations applied?")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "CREATE TABLE public.must_not_exist (id int)")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("CREATE TABLE error = %v, want insufficient_privilege (42501)", err)
	}
}
