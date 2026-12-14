package session_test

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

const (
	phoneA = "+992918123456"
	phoneB = "+992918123457"
)

func setup(t *testing.T) (*session.Service, testdb.DB) {
	t.Helper()
	db := testdb.New(t)
	return session.NewService(db.App, session.User), db
}

func create(t *testing.T, s *session.Service, phone string) session.New {
	t.Helper()
	created, err := s.Create(t.Context(), phone)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func authenticate(t *testing.T, s *session.Service, token string) pgtype.UUID {
	t.Helper()
	userID, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return userID
}

func expectEnded(t *testing.T, s *session.Service, token string) {
	t.Helper()
	if _, err := s.Authenticate(t.Context(), token); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Authenticate = %v, want %v", err, session.ErrNotFound)
	}
}

func exec(t *testing.T, db testdb.DB, sql string, args ...any) {
	t.Helper()
	if _, err := db.Owner.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, db testdb.DB, sql string) (n int) {
	t.Helper()
	if err := db.Owner.QueryRow(t.Context(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPhoneIdentifiesUser(t *testing.T) {
	s, db := setup(t)
	first, second, other := create(t, s, phoneA), create(t, s, phoneA), create(t, s, phoneB)
	if first.Token == second.Token || len(first.Token) != 43 {
		t.Errorf("tokens must be unique and 256-bit: %d characters", len(first.Token))
	}
	userA := authenticate(t, s, first.Token)
	if authenticate(t, s, second.Token) != userA {
		t.Error("one phone gave two users")
	}
	if authenticate(t, s, other.Token) == userA {
		t.Error("two phones gave one user")
	}
	if phone, err := s.Phone(t.Context(), userA); err != nil || phone != phoneA {
		t.Errorf("Phone = %q, %v; want %q", phone, err, phoneA)
	}
	if n := count(t, db, "SELECT count(*) FROM users"); n != 2 {
		t.Errorf("%d users, want 2", n)
	}
}

func TestParallelFirstLogin(t *testing.T) {
	s, db := setup(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := s.Create(t.Context(), phoneA); err != nil {
				t.Errorf("Create: %v", err)
			}
		})
	}
	wg.Wait()
	if n := count(t, db, "SELECT count(*) FROM users"); n != 1 {
		t.Errorf("%d users, want 1", n)
	}
}

func TestDeleteEndsOneSession(t *testing.T) {
	s, _ := setup(t)
	phone, laptop := create(t, s, phoneA), create(t, s, phoneA)
	if err := s.Delete(t.Context(), phone.Token); err != nil {
		t.Fatal(err)
	}
	expectEnded(t, s, phone.Token)
	authenticate(t, s, laptop.Token)
}

func TestUnknownToken(t *testing.T) {
	s, _ := setup(t)
	created := create(t, s, phoneA)
	for _, token := range []string{"", "x", created.Token + "x", created.Token[1:]} {
		expectEnded(t, s, token)
	}
}

func TestSessionLifetime(t *testing.T) {
	s, db := setup(t)
	created := create(t, s, phoneA)
	if left := time.Until(created.ExpiresAt); left > 90*24*time.Hour+time.Minute || left < 90*24*time.Hour-time.Minute {
		t.Errorf("session expires in %s, want 90 days", left)
	}

	// 30 дней без активности.
	exec(t, db, "UPDATE sessions SET last_seen_at = now() - interval '30 days'")
	expectEnded(t, s, created.Token)
	exec(t, db, "UPDATE sessions SET last_seen_at = now() - interval '29 days 23 hours'")
	authenticate(t, s, created.Token)
	// Запрос обновил время активности, и срок без активности начался заново.
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE last_seen_at > now() - interval '1 minute'"); n != 1 {
		t.Error("activity is not recorded")
	}

	// Чаще раза в час время активности не пишется.
	exec(t, db, "UPDATE sessions SET last_seen_at = now() - interval '59 minutes'")
	authenticate(t, s, created.Token)
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE last_seen_at < now() - interval '58 minutes'"); n != 1 {
		t.Error("activity is recorded too often")
	}

	// Предельный срок активность не продлевает.
	exec(t, db, "UPDATE sessions SET expires_at = now()")
	expectEnded(t, s, created.Token)
}

func TestInactiveSessionsAreDeleted(t *testing.T) {
	s, db := setup(t)
	create(t, s, phoneA)
	exec(t, db, "UPDATE sessions SET expires_at = now()")
	create(t, s, phoneA)
	exec(t, db, "UPDATE sessions SET last_seen_at = now() - interval '30 days' WHERE expires_at > now()")
	create(t, s, phoneB)
	if n := count(t, db, "SELECT count(*) FROM sessions"); n != 1 {
		t.Errorf("%d sessions, want 1", n)
	}
}

func TestTokenIsNotStored(t *testing.T) {
	s, db := setup(t)
	created := create(t, s, phoneA)
	var stored []byte
	if err := db.Owner.QueryRow(t.Context(), "SELECT token_hash FROM sessions").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if len(stored) != 32 || bytes.Contains(stored, []byte(created.Token)) {
		t.Errorf("stored value is not a hash: %x", stored)
	}
	expectEnded(t, s, string(stored)) // значение из базы не подходит как токен
}

func TestCSRFTokenBelongsToSession(t *testing.T) {
	csrf := session.CSRFToken("token-a")
	if !session.ValidCSRFToken("token-a", csrf) {
		t.Error("own CSRF token is rejected")
	}
	for _, wrong := range []string{"", "token-a", csrf + "x", session.CSRFToken("token-b")} {
		if session.ValidCSRFToken("token-a", wrong) {
			t.Errorf("CSRF token %q is accepted", wrong)
		}
	}
}

func TestPlatformSessionLifetime(t *testing.T) {
	users, db := setup(t)
	s := session.NewService(db.App, session.Platform)
	userToken := create(t, users, phoneA).Token
	exec(t, db, "UPDATE sessions SET last_seen_at = now() - interval '29 days'")
	created := create(t, s, phoneA) // очистка не трогает сессии другого вида

	exec(t, db, "UPDATE sessions SET last_seen_at = now() - interval '29 minutes' WHERE kind = 'platform'")
	authenticate(t, s, created.Token)
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE last_seen_at > now() - interval '1 minute'"); n != 1 {
		t.Error("activity is not recorded")
	}
	exec(t, db, "UPDATE sessions SET last_seen_at = now() - interval '30 minutes' WHERE kind = 'platform'")
	expectEnded(t, s, created.Token)

	authenticate(t, users, userToken)
	expectEnded(t, s, userToken)
	if err := s.Delete(t.Context(), userToken); err != nil {
		t.Fatal(err)
	}
	authenticate(t, users, userToken) // чужой вид завершить нельзя
}
