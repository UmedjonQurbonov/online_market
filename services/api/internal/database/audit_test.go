package database_test

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

// API добавляет записи только в контексте своего магазина или вне магазинов, а
// прочитать, изменить или удалить их не может.
func TestAuditLogIsAppendOnly(t *testing.T) {
	db, storeA, storeB, userA := newMembers(t)
	ctx := t.Context()
	entry := queries.AppendAuditParams{UserID: userA, Action: "test.run", Changes: []byte("{}")}
	err := db.App.WithTenantTx(ctx, storeA, func(tx pgx.Tx) error { return queries.New(tx).AppendAudit(ctx, entry) })
	if err != nil {
		t.Fatal(err)
	}
	if err := db.App.WithPlatformTx(ctx, func(q *queries.Queries) error { return q.AppendAudit(ctx, entry) }); err != nil {
		t.Fatal(err)
	}
	const entries = "SELECT coalesce(s.slug, '-') FROM audit_log a LEFT JOIN stores s ON s.id = a.tenant_id ORDER BY a.id"
	expectTexts(t, db.Owner, entries, "store-a", "-")

	const insert = "INSERT INTO audit_log (tenant_id, user_id, action) "
	for _, sql := range []string{
		"SELECT 1 FROM audit_log",
		"UPDATE audit_log SET action = 'x.y'",
		"DELETE FROM audit_log",
		"TRUNCATE audit_log",
		insert + "VALUES ('" + storeB.String() + "', '" + userA.String() + "', 'x.y')", // чужой магазин
		insert + "VALUES (NULL, '" + userA.String() + "', 'x.y')",                      // действие магазина без магазина
		"INSERT INTO audit_log (tenant_id, user_id, action, created_at) VALUES (current_tenant_id(), '" + userA.String() + "', 'x.y', '2020-01-01')",
	} {
		err := db.App.WithTenantTx(ctx, storeA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql)
			return err
		})
		if pgError(err).Code != insufficientPrivilege {
			t.Errorf("%s: error = %v, want %s", sql, err, insufficientPrivilege)
		}
	}
	// Без контекста нельзя сделать запись от имени магазина.
	if _, err := db.App.Pool().Exec(ctx, insert+"VALUES ($1, $2, 'x.y')", storeA, userA); pgError(err).Code != insufficientPrivilege {
		t.Errorf("tenant entry without context: %v", err)
	}
	expectTexts(t, db.Owner, entries, "store-a", "-")

	// Удалить можно только записи старше года, и срок API не выбирает.
	if _, err := db.Owner.Exec(ctx, "UPDATE audit_log SET created_at = now() - interval '366 days' WHERE tenant_id IS NULL"); err != nil {
		t.Fatal(err)
	}
	err = db.App.WithPlatformTx(ctx, func(q *queries.Queries) error {
		deleted, err := q.DeleteOldAudit(ctx)
		if deleted != 1 {
			t.Errorf("%d entries deleted", deleted)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	expectTexts(t, db.Owner, entries, "store-a")
}
