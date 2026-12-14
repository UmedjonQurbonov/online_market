package otp

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const (
	// Cooldown - пауза между отправками на один номер.
	Cooldown = time.Minute
	// MaxPerPhoneHour - отправок на один номер за час.
	MaxPerPhoneHour = 5
	// MaxPerPhoneDay ограничивает и подбор: не больше 50 попыток в сутки.
	MaxPerPhoneDay = 10

	day = 24 * time.Hour
)

// Limits - лимиты отправки, которые задаются в настройках.
type Limits struct {
	PerNetworkHour int32 // с одного IP за час
	PerDay         int32 // по всей платформе за сутки
}

// LimitError - исчерпан лимит номера или IP.
type LimitError struct{ RetryAfter time.Duration }

func (e *LimitError) Error() string {
	return fmt.Sprintf("otp: too many sends, retry after %s", e.RetryAfter)
}

// checkLimits вызывается после LockOTPSends. Окна скользящие, отклонённые
// запросы в них не входят: повторные нажатия не продлевают ожидание.
func (s *Service) checkLimits(ctx context.Context, q *queries.Queries, phone string, network netip.Prefix) error {
	cooldown, err := wait(q.OTPPhoneWait(ctx, queries.OTPPhoneWaitParams{
		Phone: phone, Period: interval(Cooldown), AllowedBefore: 0,
	}))
	if err != nil {
		return err
	}
	perPhone, err := wait(q.OTPPhoneWait(ctx, queries.OTPPhoneWaitParams{
		Phone: phone, Period: interval(time.Hour), AllowedBefore: MaxPerPhoneHour - 1,
	}))
	if err != nil {
		return err
	}
	perPhoneDay, err := wait(q.OTPPhoneWait(ctx, queries.OTPPhoneWaitParams{
		Phone: phone, Period: interval(day), AllowedBefore: MaxPerPhoneDay - 1,
	}))
	if err != nil {
		return err
	}
	perNetwork, err := wait(q.OTPNetworkWait(ctx, queries.OTPNetworkWaitParams{
		IpNetwork: network, Period: interval(time.Hour), AllowedBefore: s.limits.PerNetworkHour - 1,
	}))
	if err != nil {
		return err
	}
	if longest := max(cooldown, perPhone, perPhoneDay, perNetwork); longest > 0 {
		return &LimitError{RetryAfter: longest}
	}

	platform, err := wait(q.OTPPlatformWait(ctx, queries.OTPPlatformWaitParams{
		Period: interval(day), AllowedBefore: s.limits.PerDay - 1,
	}))
	if err != nil {
		return err
	}
	if platform > 0 {
		return ErrPlatformLimit
	}
	return nil
}

// wait переводит ответ запроса во время ожидания. Нет строки - ждать не нужно.
func wait(seconds int64, err error) (time.Duration, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("check otp limits: %w", err)
	}
	return time.Duration(seconds) * time.Second, nil
}

func interval(d time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: d.Microseconds(), Valid: true}
}
