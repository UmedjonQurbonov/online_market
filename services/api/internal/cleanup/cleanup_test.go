package cleanup

import (
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

func count(t *testing.T, db testdb.DB, from string) (n int) {
	t.Helper()
	if err := db.Owner.QueryRow(t.Context(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// В каждой таблице есть запись, которую пора удалить, и запись, которую рано.
// Магазинов два: очистка обходит все, в том числе заблокированный.
func TestCleanup(t *testing.T) {
	db := testdb.New(t)
	_, err := db.Owner.Exec(t.Context(), `
		INSERT INTO stores (slug, name, status) VALUES ('store-a', 'A', 'active'), ('store-b', 'B', 'suspended');
		INSERT INTO users DEFAULT VALUES;
		INSERT INTO otp_codes (phone, code_hmac, expires_at) VALUES
			('+992900000001', sha256('1'), now()), ('+992900000002', sha256('2'), now() + interval '1 min');
		INSERT INTO otp_sends (phone, ip_network, created_at) VALUES
			('+992900000001', '10.0.0.1', now() - interval '1 day'), ('+992900000001', '10.0.0.1', now() - interval '23 hours');
		INSERT INTO login_attempts (phone, ip_network, created_at) VALUES
			('+992900000001', '10.0.0.1', now() - interval '1 day'), ('+992900000001', '10.0.0.1', now() - interval '23 hours');
		INSERT INTO sessions (token_hash, kind, user_id, expires_at, last_seen_at)
			SELECT sha256(v.name::bytea), v.kind, u.id, now() + v.expires, now() - v.seen FROM users u, (VALUES
				('expired', 'user', interval '0', interval '0'), ('idle', 'user', interval '1 day', interval '30 days'),
				('active', 'user', interval '1 day', interval '29 days'), ('platform', 'platform', interval '1 day', interval '30 min')
			) v (name, kind, expires, seen);
		INSERT INTO audit_log (user_id, action, created_at)
			SELECT id, 'user.login', now() - a FROM users, (VALUES (interval '366 days'), (interval '364 days')) v (a);
		INSERT INTO order_ips (tenant_id, ip_network, created_at)
			SELECT id, '10.0.0.1', now() - a FROM stores, (VALUES (interval '1 day'), (interval '23 hours')) v (a);
		INSERT INTO store_previews (token_hash, tenant_id, expires_at)
			SELECT sha256((slug || a)::bytea), id, now() + a FROM stores, (VALUES (interval '0'), (interval '1 min')) v (a);
		INSERT INTO outbox (tenant_id, kind, payload, status, created_at)
			SELECT id, 'a.b', '{}', s, now() - a FROM stores, (VALUES
				('done', interval '31 days'), ('failed', interval '31 days'), ('pending', interval '31 days'), ('done', interval '29 days')
			) v (s, a);`)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		DeleteOldRecords(t.Context(), db.App)
		for table, want := range map[string]int{
			"otp_codes": 1, "otp_sends": 1, "login_attempts": 1, "sessions": 1, "audit_log": 1, "order_ips": 2, "store_previews": 2, "outbox": 4,
			"outbox WHERE status = 'pending'": 2,
		} {
			if got := count(t, db, table); got != want {
				t.Errorf("%s: %d rows, want %d", table, got, want)
			}
		}
	}
}
