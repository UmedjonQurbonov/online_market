package database_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

const insufficientPrivilege = "42501"

func pgError(err error) pgconn.PgError {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return *pgErr
	}
	return pgconn.PgError{}
}

func TestOpenRequiresURL(t *testing.T) {
	if _, err := database.Open(t.Context(), ""); err == nil {
		t.Fatal("Open with empty URL succeeded, want error")
	}
}

func TestAppRoleIsRestricted(t *testing.T) {
	db := testdb.New(t)
	ctx := t.Context()

	var privileged, ownsDatabase bool
	err := db.App.Pool().QueryRow(ctx, `
		SELECT r.rolsuper OR r.rolbypassrls OR r.rolcreaterole,
		       pg_has_role(current_user, d.datdba, 'MEMBER')
		FROM pg_roles r, pg_database d
		WHERE r.rolname = current_user AND d.datname = current_database()`,
	).Scan(&privileged, &ownsDatabase)
	if err != nil {
		t.Fatal(err)
	}
	if privileged {
		t.Error("app role is superuser, can bypass RLS or create roles")
	}
	if ownsDatabase {
		t.Error("app role owns the database")
	}

	for _, sql := range []string{
		"CREATE TABLE public.must_not_exist (id int)",
		"INSERT INTO stores (slug, name) VALUES ('by-app', 'x')",
	} {
		if _, err := db.App.Pool().Exec(ctx, sql); pgError(err).Code != insufficientPrivilege {
			t.Errorf("%s: error = %v, want %s", sql, err, insufficientPrivilege)
		}
	}
}

// API не может продлить сессию, передать её другому или перепривязать номер.
func TestAppRoleCannotRewriteIdentity(t *testing.T) {
	db := testdb.New(t)
	for _, sql := range []string{
		"UPDATE sessions SET expires_at = 'infinity'",
		"UPDATE sessions SET user_id = uuidv7()",
		"UPDATE sessions SET kind = 'platform'",
		"UPDATE auth_identities SET user_id = uuidv7()",
		"DELETE FROM auth_identities",
		"DELETE FROM users",
		// Тип и категория атрибута не меняются: значения товаров стали бы неверными.
		"UPDATE attributes SET type = 'text'",
		"UPDATE attributes SET category_id = uuidv7()",
		"UPDATE attribute_options SET attribute_id = uuidv7()",
		// Вариант нельзя перевести в другой товар или в другую валюту.
		"UPDATE product_variants SET product_id = uuidv7()",
		"UPDATE product_variants SET currency_code = 'TJS'",
		// Остаток не переносится на другой вариант, резерв меняет только статус и срок.
		"UPDATE stock SET variant_id = uuidv7()",
		"DELETE FROM stock",
		"UPDATE stock_reservations SET quantity = 1",
		"UPDATE stock_reservations SET variant_id = uuidv7()",
		"DELETE FROM stock_reservations",
		// Фото переносят только строкой в базе и файлом вместе: у строки меняется
		// лишь порядок.
		"UPDATE product_images SET product_id = uuidv7()",
		"UPDATE product_images SET id = uuidv7()",
		"UPDATE product_images SET width = 1",
		// В заказе меняется только статус, удалить его нельзя, история только растёт,
		// ссылки покупателей API прочитать не может.
		"UPDATE orders SET total_minor = 1",
		"UPDATE orders SET customer_phone = '+992900000000'",
		"DELETE FROM orders",
		"UPDATE order_lines SET price_minor = 1",
		"DELETE FROM order_lines",
		"UPDATE order_status_history SET new_status = 'completed'",
		"DELETE FROM order_status_history",
		"SELECT token_hash FROM order_links",
		"DELETE FROM order_links",
		"UPDATE order_links SET order_id = uuidv7()",
		"UPDATE order_ips SET created_at = now()",
	} {
		if _, err := db.App.Pool().Exec(t.Context(), sql); pgError(err).Code != insufficientPrivilege {
			t.Errorf("%s: error = %v, want %s", sql, err, insufficientPrivilege)
		}
	}
}

func TestStoreSlugRules(t *testing.T) {
	db := testdb.New(t)
	tests := []struct{ slug, constraint string }{
		{"abc", ""},
		{"stroy-market-24", ""},
		{strings.Repeat("a", 40), ""},
		{"abc", "stores_slug_key"},
		{"ab", "stores_slug_format"},
		{strings.Repeat("a", 41), "stores_slug_format"},
		{"Abc", "stores_slug_format"},
		{"магазин", "stores_slug_format"},
		{"-abc", "stores_slug_format"},
		{"abc-", "stores_slug_format"},
		{"xn--abc", "stores_slug_format"},
		{"a.bc", "stores_slug_format"},
		{"abc\n", "stores_slug_format"},
		{"app", "stores_slug_reserved"},
		{"files", "stores_slug_reserved"},
		{"www", "stores_slug_reserved"},
	}
	for _, tt := range tests {
		_, err := db.Owner.Exec(t.Context(), "INSERT INTO stores (slug, name) VALUES ($1, 'x')", tt.slug)
		if tt.constraint == "" && err != nil {
			t.Errorf("slug %q rejected: %v", tt.slug, err)
		}
		if got := pgError(err).ConstraintName; got != tt.constraint {
			t.Errorf("slug %q: constraint = %q, want %q", tt.slug, got, tt.constraint)
		}
	}
}

// pg_restore работает с пустым search_path. Функция, которая без схемы вызывает
// другую функцию или таблицу, не даст восстановить резервную копию.
func TestFunctionsWorkWithoutSearchPath(t *testing.T) {
	db := testdb.New(t)
	ctx := context.Background()
	rows, err := db.Owner.Query(ctx, `
		SELECT pg_get_functiondef(oid) FROM pg_proc
		WHERE pronamespace = 'public'::regnamespace AND proowner = 'market_migrator'::regrole`)
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(definitions) < 6 {
		t.Fatalf("%d functions, %v", len(definitions), err)
	}
	for _, definition := range definitions {
		err := pgx.BeginFunc(ctx, db.Owner, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL search_path = ''"); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, definition) // PostgreSQL проверяет тело функции
			return err
		})
		if err != nil {
			t.Errorf("%s\n%v", definition, err)
		}
	}
}
