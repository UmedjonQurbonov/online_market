package otp_test

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

// counter считает отправленные SMS.
type counter struct {
	sent atomic.Int32
	err  error
}

func (c *counter) Send(context.Context, string, string) error {
	c.sent.Add(1)
	return c.err
}

func ip(last int) netip.Prefix {
	return netip.PrefixFrom(netip.AddrFrom4([4]byte{192, 0, 2, byte(last)}), 32)
}

func number(n int) string { return fmt.Sprintf("+992918%06d", n) }

// shift сдвигает все отправки в прошлое, как будто прошло время d.
func shift(t *testing.T, db testdb.DB, d time.Duration) {
	t.Helper()
	exec(t, db, "UPDATE otp_sends SET created_at = created_at - $1::bigint * interval '1 microsecond'", d.Microseconds())
}

// expectWait проверяет отказ и время ожидания с допуском на работу теста.
func expectWait(t *testing.T, err error, want time.Duration) {
	t.Helper()
	var limit *otp.LimitError
	if !errors.As(err, &limit) {
		t.Fatalf("error = %v, want LimitError", err)
	}
	if limit.RetryAfter > want || limit.RetryAfter < want-10*time.Second {
		t.Errorf("retry after %s, want about %s", limit.RetryAfter, want)
	}
}

func expectSent(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("Send = %v, want nil", err)
	}
}

func TestPhoneLimits(t *testing.T) {
	db, sms := testdb.New(t), &counter{}
	s := otp.NewService(db.App, sms, secret, wideLimits)
	ctx := t.Context()

	// Пауза 60 секунд. Смена IP её не обходит, другому номеру она не мешает.
	expectSent(t, s.Send(ctx, phoneA, ip(1), otp.Russian))
	expectWait(t, s.Send(ctx, phoneA, ip(2), otp.Russian), time.Minute)
	expectSent(t, s.Send(ctx, phoneB, ip(1), otp.Russian))
	shift(t, db, 30*time.Second)
	expectWait(t, s.Send(ctx, phoneA, ip(1), otp.Russian), 30*time.Second)

	// Пять отправок за час. Отказы не считаются и не продлевают ожидание.
	for range 4 {
		shift(t, db, 61*time.Second)
		expectSent(t, s.Send(ctx, phoneA, ip(1), otp.Russian))
	}
	shift(t, db, 61*time.Second)
	firstSentAgo := 30*time.Second + 5*61*time.Second
	for i := range 3 {
		expectWait(t, s.Send(ctx, phoneA, ip(i), otp.Russian), time.Hour-firstSentAgo)
	}
	if got := sms.sent.Load(); got != 6 {
		t.Errorf("sent %d SMS, want 6", got)
	}

	// Окно скользящее: освобождается место только для одной отправки.
	shift(t, db, time.Hour-firstSentAgo)
	expectSent(t, s.Send(ctx, phoneA, ip(1), otp.Russian))
	// Вторая отправка была через 91 секунду после первой, 30 из них прошли.
	shift(t, db, 30*time.Second)
	expectWait(t, s.Send(ctx, phoneA, ip(1), otp.Russian), 61*time.Second)
}

func TestPhoneDailyLimit(t *testing.T) {
	db := testdb.New(t)
	s := otp.NewService(db.App, &counter{}, secret, wideLimits)
	for i := range otp.MaxPerPhoneDay {
		expectSent(t, s.Send(t.Context(), phoneA, ip(i), otp.Russian))
		shift(t, db, time.Hour)
	}
	expectWait(t, s.Send(t.Context(), phoneA, ip(1), otp.Russian), 14*time.Hour)
	expectSent(t, s.Send(t.Context(), phoneB, ip(1), otp.Russian))
	shift(t, db, 14*time.Hour)
	expectSent(t, s.Send(t.Context(), phoneA, ip(1), otp.Russian))
}

func TestNetworkLimit(t *testing.T) {
	db, sms := testdb.New(t), &counter{}
	s := otp.NewService(db.App, sms, secret, otp.Limits{PerNetworkHour: 3, PerDay: 100})
	for i := range 3 {
		expectSent(t, s.Send(t.Context(), number(i), ip(1), otp.Russian))
	}
	expectWait(t, s.Send(t.Context(), number(3), ip(1), otp.Russian), time.Hour)
	expectSent(t, s.Send(t.Context(), number(3), ip(2), otp.Russian))
	shift(t, db, time.Hour)
	expectSent(t, s.Send(t.Context(), number(4), ip(1), otp.Russian))
}

func TestPlatformLimit(t *testing.T) {
	db, sms := testdb.New(t), &counter{}
	s := otp.NewService(db.App, sms, secret, otp.Limits{PerNetworkHour: 100, PerDay: 3})
	for i := range 3 {
		expectSent(t, s.Send(t.Context(), number(i), ip(i), otp.Russian))
	}
	if err := s.Send(t.Context(), number(3), ip(3), otp.Russian); !errors.Is(err, otp.ErrPlatformLimit) {
		t.Errorf("Send = %v, want %v", err, otp.ErrPlatformLimit)
	}
	shift(t, db, 24*time.Hour)
	expectSent(t, s.Send(t.Context(), number(3), ip(3), otp.Russian))
}

// Параллельные запросы не превышают ни один из лимитов.
func TestParallelSends(t *testing.T) {
	for _, tc := range []struct {
		name   string
		limits otp.Limits
		phone  func(int) string
		ip     func(int) netip.Prefix
		want   int32
	}{
		{"one phone", wideLimits, func(int) string { return phoneA }, ip, 1},
		{"one network", otp.Limits{PerNetworkHour: 5, PerDay: 100}, number, func(int) netip.Prefix { return ip(1) }, 5},
		{"platform", otp.Limits{PerNetworkHour: 100, PerDay: 7}, number, ip, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sms := &counter{}
			s := otp.NewService(testdb.New(t).App, sms, secret, tc.limits)
			var wg sync.WaitGroup
			for i := range 40 {
				wg.Go(func() {
					err := s.Send(t.Context(), tc.phone(i), tc.ip(i), otp.Russian)
					var limit *otp.LimitError
					if err != nil && !errors.As(err, &limit) && !errors.Is(err, otp.ErrPlatformLimit) {
						t.Errorf("unexpected error: %v", err)
					}
				})
			}
			wg.Wait()
			if got := sms.sent.Load(); got != tc.want {
				t.Errorf("sent %d SMS, want %d", got, tc.want)
			}
		})
	}
}

// Отказ не отменяет действующий код.
func TestLimitKeepsCurrentCode(t *testing.T) {
	db, in := testdb.New(t), inbox{}
	s := otp.NewService(db.App, in, secret, wideLimits)
	expectSent(t, s.Send(t.Context(), phoneA, network, otp.Russian))
	expectWait(t, s.Send(t.Context(), phoneA, network, otp.Russian), time.Minute)
	verify(t, s, phoneA, in[phoneA], nil)
}

func TestFailedSendCounts(t *testing.T) {
	sms := &counter{err: errors.New("timeout")}
	s := otp.NewService(testdb.New(t).App, sms, secret, wideLimits)
	if err := s.Send(t.Context(), phoneA, network, otp.Russian); !errors.Is(err, otp.ErrNotSent) {
		t.Fatalf("Send = %v, want %v", err, otp.ErrNotSent)
	}
	expectWait(t, s.Send(t.Context(), phoneA, network, otp.Russian), time.Minute)
}

func TestOldRecordsAreDeleted(t *testing.T) {
	db := testdb.New(t)
	s := otp.NewService(db.App, &counter{}, secret, wideLimits)
	expectSent(t, s.Send(t.Context(), phoneA, network, otp.Russian))
	shift(t, db, 24*time.Hour)
	exec(t, db, "UPDATE otp_codes SET expires_at = now()")
	expectSent(t, s.Send(t.Context(), phoneB, network, otp.Russian))

	var phones string
	err := db.Owner.QueryRow(t.Context(), `
		SELECT (SELECT string_agg(phone, ',') FROM otp_sends) || ' ' || (SELECT string_agg(phone, ',') FROM otp_codes)`).Scan(&phones)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Join([]string{phoneB, phoneB}, " "); phones != want {
		t.Errorf("stored phones = %q, want %q", phones, want)
	}
}
