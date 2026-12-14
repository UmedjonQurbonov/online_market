package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

// auditLog возвращает записи в виде "номер действие магазин объект изменения".
func auditLog(t *testing.T, db testdb.DB) []string {
	t.Helper()
	rows, err := db.Owner.Query(t.Context(), `
		SELECT concat_ws(' ', i.external_id, a.action, coalesce(s.slug, '-'),
		                 CASE WHEN a.object_id = a.tenant_id THEN 'store' ELSE coalesce(a.object_id::text, '-') END, a.changes)
		FROM audit_log a
		JOIN auth_identities i ON i.user_id = a.user_id
		LEFT JOIN stores s ON s.id = a.tenant_id
		ORDER BY a.id`)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func expectAudit(t *testing.T, db testdb.DB, want ...string) {
	t.Helper()
	if got := auditLog(t, db); !slices.Equal(got, want) {
		t.Errorf("audit log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestStoreActionsAreAudited(t *testing.T) {
	s := newShop(t)
	owner, analyst := s.member(t, "", ""), s.member(t, s.a, "analyst")
	rec := s.call(t, owner, "POST", "/admin/stores", newStoreBody("my-shop"))
	var created storeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 201 {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	path := "/admin/stores/" + created.ID
	for range 2 { // второй раз название не меняется, и записи нет
		if rec := s.call(t, owner, "PATCH", path, rename); rec.Code != 200 {
			t.Fatalf("rename = %d %s", rec.Code, rec.Body)
		}
	}
	// Отклонённые запросы ничего не изменили, записей о них нет.
	s.call(t, owner, "POST", "/admin/stores", newStoreBody("store-a"))
	s.call(t, owner, "PATCH", path, `{"name":""}`)
	s.call(t, analyst, "PATCH", "/admin/stores/"+s.a, rename)
	s.call(t, analyst, "PATCH", path, rename)
	for range 2 {
		s.call(t, owner, "DELETE", "/auth/session", "")
	}
	expectAudit(t, s.db,
		"+992918000001 user.login - - {}",
		"+992918000002 user.login - - {}",
		`+992918000001 store.create my-shop store {"name": {"new": "Стройбозор"}, "slug": {"new": "my-shop"}}`,
		`+992918000001 store.update my-shop store {"name": {"new": "Новое имя", "old": "Стройбозор"}}`,
		"+992918000001 user.logout - - {}",
	)
}

func TestPlatformActionsAreAudited(t *testing.T) {
	o := newOffice(t)
	code, app := o.askCode(t, adminPhone), o.appCode(0)
	expect(t, o.login(t, adminPhone, code, other(app)), 400, invalidCode)
	token := tokenOf(t, o.login(t, adminPhone, code, app)).Token
	expect(t, authorized(t, o.router, http.MethodDelete, "/platform/session", token, session.CSRFToken(token)), 204, "")
	expectAudit(t, o.db, adminPhone+" platform.login - - {}", adminPhone+" platform.logout - - {}")
}

// Действие, которое не удалось записать, не выполняется.
func TestActionWithoutAuditIsCancelled(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	s.exec(t, "REVOKE INSERT (tenant_id, user_id, action, object_id, changes) ON audit_log FROM market_app")
	const internal = `{"code":"internal"}`
	expect(t, s.call(t, token, "PATCH", "/admin/stores/"+s.a, rename), 500, internal)
	expect(t, s.call(t, token, "POST", "/admin/stores", newStoreBody("my-shop")), 500, internal)
	expect(t, s.call(t, token, "DELETE", "/auth/session", ""), 500, internal)
	if _, err := s.sessions.Create(t.Context(), "+992918000009"); err == nil {
		t.Error("login without audit succeeded")
	}
	if got := s.names(t); got != "store-a,store-b" {
		t.Errorf("names = %q", got)
	}
	if rec := s.call(t, token, "GET", "/auth/session", ""); rec.Code != 200 {
		t.Errorf("session = %d, want 200", rec.Code)
	}
}

// При одновременных изменениях прежнее значение - всегда новое из предыдущей записи.
func TestParallelChangesAreAuditedInOrder(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() { s.call(t, token, "PATCH", "/admin/stores/"+s.a, fmt.Sprintf(`{"name":"name-%d"}`, i)) })
	}
	wg.Wait()
	rows, err := s.db.Owner.Query(t.Context(), `
		SELECT changes #>> '{name,old}', changes #>> '{name,new}' FROM audit_log WHERE action = 'store.update' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	type change struct{ Old, New string }
	changes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[change])
	if err != nil || len(changes) != 12 {
		t.Fatalf("%d changes, %v", len(changes), err)
	}
	current := "store-a"
	for _, c := range changes {
		if c.Old != current {
			t.Errorf("old = %q, want %q", c.Old, current)
		}
		current = c.New
	}
	if got := s.names(t); got != current+",store-b" {
		t.Errorf("names = %q, last audited %q", got, current)
	}
}
