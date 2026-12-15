package database_test

import (
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

// newMembers добавляет владельца каждому магазину. В магазине A есть ещё и
// аналитик, чтобы проверить видимость коллег.
func newMembers(t *testing.T) (db testdb.DB, storeA, storeB, userA pgtype.UUID) {
	t.Helper()
	db, storeA, storeB = newTenants(t)
	add := func(storeID pgtype.UUID, role string) (userID pgtype.UUID) {
		t.Helper()
		err := db.Owner.QueryRow(t.Context(), `
			WITH u AS (INSERT INTO users DEFAULT VALUES RETURNING id)
			INSERT INTO store_members (tenant_id, user_id, role) SELECT $1, id, $2 FROM u
			RETURNING user_id`, storeID, role).Scan(&userID)
		if err != nil {
			t.Fatal(err)
		}
		return userID
	}
	userA = add(storeA, "owner")
	add(storeA, "analyst")
	add(storeB, "owner")
	return db, storeA, storeB, userA
}

const visibleMembers = "SELECT s.slug || ' ' || m.role FROM store_members m JOIN stores s ON s.id = m.tenant_id ORDER BY 1"

// Контекст пользователя открывает только его членство и его магазины. Данные
// магазина в нём не видны, и изменить ничего нельзя.
func TestUserContext(t *testing.T) {
	db, storeA, storeB, userA := newMembers(t)
	expectTexts(t, db.App.Pool(), visibleMembers) // без контекста - ничего

	conn, err := db.App.Pool().Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Rollback(t.Context())
	if _, err := conn.Exec(t.Context(), "SELECT set_config('app.user_id', $1, true)", userA.String()); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, conn, visibleMembers, "store-a owner")
	expectTexts(t, conn, "SELECT slug FROM stores", "store-a")
	expectTexts(t, conn, "SELECT body FROM notes")
	for _, id := range []pgtype.UUID{storeA, storeB} {
		tag, err := conn.Exec(t.Context(), "UPDATE stores SET name = 'hacked' WHERE id = $1", id)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("update in user context: %s, %v", tag, err)
		}
	}
}

func TestUserContextDoesNotLeak(t *testing.T) {
	db, storeA, _, userA := newMembers(t)
	for range 10 { // больше, чем соединений в пуле
		err := db.App.WithUserTx(t.Context(), userA, func(q *queries.Queries) error {
			stores, err := q.ListMyStores(t.Context())
			if len(stores) != 1 || stores[0].ID != storeA {
				t.Errorf("stores = %+v", stores)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		expectTexts(t, db.App.Pool(), visibleMembers)
		expectTexts(t, db.App.Pool(), "SELECT slug FROM stores")
	}
	if err := db.App.WithUserTx(t.Context(), pgtype.UUID{}, func(*queries.Queries) error { return nil }); err == nil {
		t.Error("WithUserTx without user succeeded, want error")
	}
}

func TestTenantCannotRenameAnotherStore(t *testing.T) {
	db, storeA, storeB, _ := newMembers(t)
	err := db.App.WithTenantTx(t.Context(), storeA, func(tx pgx.Tx) error {
		expectTexts(t, tx, visibleMembers, "store-a analyst", "store-a owner")
		if tag, err := tx.Exec(t.Context(), "UPDATE stores SET name = 'x' WHERE id = $1", storeB); err != nil || tag.RowsAffected() != 0 {
			t.Errorf("rename another store: %s, %v", tag, err)
		}
		_, err := tx.Exec(t.Context(), "UPDATE stores SET name = 'renamed'") // без WHERE
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	expectTexts(t, db.Owner, "SELECT name FROM stores ORDER BY slug", "renamed", "store-b")
}

// Даже в контексте своего магазина API не может изменить роль, адрес,
// состояние и публикацию или что-то создать в чужом магазине.
func TestAppRoleCannotGrantAccess(t *testing.T) {
	db, storeA, _, _ := newMembers(t)
	for _, sql := range []string{
		// Чужому магазину нельзя добавить ни сотрудника, ни саму запись магазина.
		"INSERT INTO store_members (tenant_id, user_id, role) SELECT uuidv7(), user_id, 'owner' FROM store_members LIMIT 1",
		"INSERT INTO stores (id, slug, name) VALUES (uuidv7(), 'other', 'x')",
		"INSERT INTO stores (id, slug, name, published_at) VALUES (current_tenant_id(), 'other', 'x', now())",
		"UPDATE store_members SET role = 'owner'",
		"DELETE FROM store_members",
		"UPDATE stores SET status = 'active'",
		"UPDATE stores SET slug = 'other'",
		"UPDATE stores SET published_at = now()",
		"UPDATE stores SET plan_code = 'pro'",
		"INSERT INTO stores (id, slug, name, plan_code) VALUES (current_tenant_id(), 'other', 'x', 'pro')",
		"UPDATE plans SET max_active_products = NULL",
		"INSERT INTO plans (code) VALUES ('x')",
		"DELETE FROM plans",
	} {
		err := db.App.WithTenantTx(t.Context(), storeA, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), sql)
			return err
		})
		if pgError(err).Code != insufficientPrivilege {
			t.Errorf("%s: error = %v, want %s", sql, err, insufficientPrivilege)
		}
	}
}
