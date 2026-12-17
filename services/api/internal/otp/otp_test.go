package otp_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

const (
	phoneA = "+992918123456"
	phoneB = "+992918123457"
	secret = "test-otp-secret-0123456789abcdef"
)

// inbox запоминает последний код для каждого номера.
type inbox map[string]string

func (in inbox) Send(_ context.Context, phone, text string) error {
	in[phone] = regexp.MustCompile(`\d{6}`).FindString(text)
	return nil
}

// Лимиты, которые не мешают тестам самих кодов.
var wideLimits = otp.Limits{PerNetworkHour: 1000, PerDay: 1000}

var network = netip.MustParsePrefix("192.0.2.1/32")

func setup(t *testing.T) (*otp.Service, inbox, testdb.DB) {
	t.Helper()
	db, in := testdb.New(t), inbox{}
	return otp.NewService(db.App, otp.SMS(in), secret, wideLimits), in, db
}

// send отправляет код, даже если предыдущий отправлен только что.
func send(t *testing.T, s *otp.Service, db testdb.DB, phone string) {
	t.Helper()
	exec(t, db, "DELETE FROM otp_sends")
	if err := s.Send(t.Context(), phone, network, otp.Russian); err != nil {
		t.Fatal(err)
	}
}

func exec(t *testing.T, db testdb.DB, sql string, args ...any) {
	t.Helper()
	if _, err := db.Owner.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func verify(t *testing.T, s *otp.Service, phone, code string, want error) {
	t.Helper()
	if err := s.Verify(t.Context(), phone, code); !errors.Is(err, want) {
		t.Errorf("Verify = %v, want %v", err, want)
	}
}

// wrongCode возвращает код, отличный от настоящего.
func wrongCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func TestCodeWorksOnce(t *testing.T) {
	s, in, db := setup(t)
	send(t, s, db, phoneA)
	if len(in[phoneA]) != 6 {
		t.Fatalf("code = %q, want 6 digits", in[phoneA])
	}
	verify(t, s, phoneA, wrongCode(in[phoneA]), otp.ErrInvalidCode)
	verify(t, s, phoneA, in[phoneA], nil)
	verify(t, s, phoneA, in[phoneA], otp.ErrInvalidCode)
}

func TestCodeBelongsToPhone(t *testing.T) {
	s, in, db := setup(t)
	send(t, s, db, phoneA)
	verify(t, s, phoneB, in[phoneA], otp.ErrInvalidCode) // не запрашивал код

	// HMAC зависит от номера: запись, перенесённая на другой номер, не подходит.
	if _, err := db.Owner.Exec(t.Context(), "UPDATE otp_codes SET phone = $1", phoneB); err != nil {
		t.Fatal(err)
	}
	verify(t, s, phoneB, in[phoneA], otp.ErrInvalidCode)
}

func TestNewCodeReplacesOld(t *testing.T) {
	s, in, db := setup(t)
	send(t, s, db, phoneA)
	old := in[phoneA]
	for in[phoneA] == old {
		send(t, s, db, phoneA)
	}
	verify(t, s, phoneA, old, otp.ErrInvalidCode)
	verify(t, s, phoneA, in[phoneA], nil)

	// Использованный код не мешает запросить следующий.
	send(t, s, db, phoneA)
	verify(t, s, phoneA, in[phoneA], nil)
}

func TestCodeExpiresInFiveMinutes(t *testing.T) {
	s, in, db := setup(t)
	send(t, s, db, phoneA)

	var fiveMinutes bool
	err := db.Owner.QueryRow(t.Context(),
		"SELECT expires_at - created_at = interval '5 minutes' FROM otp_codes").Scan(&fiveMinutes)
	if err != nil {
		t.Fatal(err)
	}
	if !fiveMinutes {
		t.Error("code does not expire in 5 minutes")
	}

	setExpiry := func(left string) {
		if _, err := db.Owner.Exec(t.Context(), "UPDATE otp_codes SET expires_at = now() + $1::text::interval", left); err != nil {
			t.Fatal(err)
		}
	}
	setExpiry("-1 second")
	verify(t, s, phoneA, in[phoneA], otp.ErrInvalidCode)
	setExpiry("1 minute") // тот же код до истечения срока верный
	verify(t, s, phoneA, in[phoneA], nil)
}

func TestAttemptsAreLimited(t *testing.T) {
	s, in, db := setup(t)
	wrong := func(n int) {
		for range n {
			verify(t, s, phoneA, wrongCode(in[phoneA]), otp.ErrInvalidCode)
		}
	}

	send(t, s, db, phoneA)
	for _, code := range []string{"", "12345", "1234567", "abcdef", "12345\n", "١٢٣٤٥٦"} {
		verify(t, s, phoneA, code, otp.ErrInvalidCode) // попытка не тратится
	}
	wrong(otp.MaxAttempts - 1)
	verify(t, s, phoneA, in[phoneA], nil)

	send(t, s, db, phoneA)
	wrong(otp.MaxAttempts)
	verify(t, s, phoneA, in[phoneA], otp.ErrInvalidCode)
}

// Параллельные запросы не обходят лимит попыток.
func TestParallelGuesses(t *testing.T) {
	s, in, db := setup(t)
	send(t, s, db, phoneA)
	var wg sync.WaitGroup
	for i := range 50 {
		code := fmt.Sprintf("%06d", i)
		if code == in[phoneA] {
			code = "999999"
		}
		wg.Go(func() { verify(t, s, phoneA, code, otp.ErrInvalidCode) })
	}
	wg.Wait()

	var attempts int
	if err := db.Owner.QueryRow(t.Context(), "SELECT attempts FROM otp_codes").Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != otp.MaxAttempts {
		t.Errorf("attempts = %d, want %d", attempts, otp.MaxAttempts)
	}
}

// Из параллельных запросов с верным кодом проходит один.
func TestParallelCorrectCode(t *testing.T) {
	s, in, db := setup(t)
	send(t, s, db, phoneA)
	code := in[phoneA]
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if s.Verify(t.Context(), phoneA, code) == nil {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Errorf("accepted %d times, want 1", accepted.Load())
	}
}

func TestCodeIsStoredOnlyAsHMAC(t *testing.T) {
	s, in, db := setup(t)
	send(t, s, db, phoneA)
	var stored []byte
	if err := db.Owner.QueryRow(t.Context(), "SELECT code_hmac FROM otp_codes").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if len(stored) != 32 || bytes.Contains(stored, []byte(in[phoneA])) {
		t.Errorf("stored value is not an HMAC: %x", stored)
	}
	// С другим секретом тот же код не подходит.
	other := otp.NewService(db.App, otp.SMS(in), secret+"x", wideLimits)
	verify(t, other, phoneA, in[phoneA], otp.ErrInvalidCode)
}

// leakyProvider возвращает ошибку с данными запроса, как net/http.
type leakyProvider struct{ code string }

func (p *leakyProvider) Send(_ context.Context, phone, text string) error {
	p.code = regexp.MustCompile(`\d{6}`).FindString(text)
	return fmt.Errorf("Get https://sms.example/?to=%s&text=%s: timeout", phone, p.code)
}

func TestProviderErrorHidesCodeAndPhone(t *testing.T) {
	provider := &leakyProvider{}
	s := otp.NewService(testdb.New(t).App, otp.SMS(provider), secret, wideLimits)
	err := s.Send(t.Context(), phoneA, network, otp.Russian)
	if !errors.Is(err, otp.ErrNotSent) {
		t.Fatalf("Send = %v, want %v", err, otp.ErrNotSent)
	}
	if strings.Contains(err.Error(), provider.code) || strings.Contains(err.Error(), phoneA[1:]) {
		t.Errorf("error leaks code or phone: %v", err)
	}
	if !strings.Contains(err.Error(), "timeout") {
		t.Errorf("error lost its reason: %v", err)
	}
}
