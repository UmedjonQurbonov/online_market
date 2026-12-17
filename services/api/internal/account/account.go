// Package account отвечает за вход владельцев и сотрудников по номеру и паролю.
// Номер подтверждается кодом при первом входе и при смене пароля (ADR-015).
package account

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
)

// Лимиты неудачных попыток. Лимит номера мягче: иначе любой закрыл бы вход
// владельцу. Владелец в любом случае войдёт, подтвердив номер кодом.
const (
	attemptsWindow     = 15 * time.Minute
	maxAttempts        = 5 // на один номер из одной сети
	maxNetworkAttempts = 50
	maxPhoneAttempts   = 50 // за сутки из всех сетей
	day                = 24 * time.Hour

	// maxHashing - сколько паролей проверяется одновременно: каждый занимает 19 МБ.
	maxHashing = 2
)

var (
	// ErrInvalidCredentials не уточняет причину: номера нет, пароль не создан
	// или неверный.
	ErrInvalidCredentials = errors.New("account: invalid phone or password")
	// ErrWeakPassword - пароль короткий, слишком длинный или его легко угадать.
	ErrWeakPassword = errors.New("account: weak password")

	errBadHash = errors.New("account: unknown password hash format")
)

// LimitError - слишком много неудачных попыток.
type LimitError struct{ RetryAfter time.Duration }

func (e *LimitError) Error() string {
	return fmt.Sprintf("account: too many attempts, retry after %s", e.RetryAfter)
}

// Codes проверяет коды, которые подтверждают номер.
type Codes interface {
	Verify(ctx context.Context, phone, code string) error
}

// Store открывает транзакцию к общим таблицам платформы.
type Store interface {
	WithPlatformTx(ctx context.Context, fn func(q *queries.Queries) error) error
}

// Service создаёт и проверяет пароли. Номера ожидает в формате phone.Normalize.
type Service struct {
	store    Store
	codes    Codes
	sessions *session.Service
	slots    chan struct{}
	// decoy проверяется, если пароля нет: по времени ответа не видно,
	// зарегистрирован ли номер.
	decoy string
}

// NewService создаёт сервис.
func NewService(store Store, codes Codes, sessions *session.Service) *Service {
	return &Service{store: store, codes: codes, sessions: sessions, slots: make(chan struct{}, maxHashing), decoy: newHash("decoy")}
}

// Login проверяет пароль и создаёт сессию.
func (s *Service) Login(ctx context.Context, phone, password string, network netip.Prefix) (session.New, error) {
	hash, exists := s.decoy, false
	// Попытка записывается до проверки: параллельные запросы не обойдут лимит.
	err := s.store.WithPlatformTx(ctx, func(q *queries.Queries) error {
		if err := q.LockLoginAttempts(ctx); err != nil {
			return fmt.Errorf("lock login attempts: %w", err)
		}
		if err := checkLimits(ctx, q, phone, network); err != nil {
			return err
		}
		if err := q.RecordLoginAttempt(ctx, queries.RecordLoginAttemptParams{Phone: phone, IpNetwork: network}); err != nil {
			return fmt.Errorf("record login attempt: %w", err)
		}
		found, err := q.GetPasswordHash(ctx, phone)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("get password hash: %w", err)
		}
		hash, exists = found, true
		return nil
	})
	if err != nil {
		return session.New{}, err
	}
	var valid bool
	if err := s.hashing(ctx, func() (err error) { valid, err = matches(password, hash); return err }); err != nil {
		return session.New{}, err
	}
	if !valid || !exists {
		return session.New{}, ErrInvalidCredentials
	}
	return s.sessions.CreateWith(ctx, phone, func(q *queries.Queries, _ pgtype.UUID) error {
		// Пока пароль проверялся, его могли сменить: прежний уже не подходит.
		current, err := q.GetPasswordHash(ctx, phone)
		if err != nil {
			return fmt.Errorf("get password hash: %w", err)
		}
		if current != hash {
			return ErrInvalidCredentials
		}
		if err := q.ForgetLoginAttempts(ctx, queries.ForgetLoginAttemptsParams{Phone: phone, IpNetwork: network}); err != nil {
			return fmt.Errorf("forget login attempts: %w", err)
		}
		return nil
	})
}

// SetPassword подтверждает номер кодом, сохраняет пароль и создаёт сессию, а при
// первом входе и пользователя. Прежние сессии завершаются: пароль меняют и
// тогда, когда его узнал кто-то другой. Неподходящий пароль не тратит код.
func (s *Service) SetPassword(ctx context.Context, phone, code, password string) (session.New, error) {
	if !acceptable(password, phone) {
		return session.New{}, ErrWeakPassword
	}
	if err := s.codes.Verify(ctx, phone, code); err != nil {
		return session.New{}, err
	}
	var hash string
	if err := s.hashing(ctx, func() error { hash = newHash(password); return nil }); err != nil {
		return session.New{}, err
	}
	return s.sessions.CreateWith(ctx, phone, func(q *queries.Queries, userID pgtype.UUID) error {
		if err := q.SavePasswordHash(ctx, queries.SavePasswordHashParams{UserID: userID, Hash: hash}); err != nil {
			return fmt.Errorf("save password: %w", err)
		}
		if err := s.sessions.DeleteAll(ctx, q, userID); err != nil {
			return err
		}
		if err := q.ForgetPhoneLoginAttempts(ctx, phone); err != nil {
			return fmt.Errorf("forget login attempts: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.PasswordSet})
	})
}

// DeleteOldAttempts удаляет попытки, которые уже не влияют на лимиты.
func DeleteOldAttempts(ctx context.Context, q *queries.Queries) error {
	if err := q.DeleteOldLoginAttempts(ctx, interval(day)); err != nil {
		return fmt.Errorf("delete old login attempts: %w", err)
	}
	return nil
}

// hashing выполняет fn, когда освободится место.
func (s *Service) hashing(ctx context.Context, fn func() error) error {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
		return fn()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// checkLimits вызывается после LockLoginAttempts. Отклонённые запросы не
// записываются: повторные нажатия не продлевают ожидание.
func checkLimits(ctx context.Context, q *queries.Queries, phone string, network netip.Prefix) error {
	here, err := wait(q.LoginWait(ctx, queries.LoginWaitParams{
		Phone: phone, IpNetwork: network, Period: interval(attemptsWindow), AllowedBefore: maxAttempts - 1,
	}))
	if err != nil {
		return err
	}
	perPhone, err := wait(q.LoginPhoneWait(ctx, queries.LoginPhoneWaitParams{
		Phone: phone, Period: interval(day), AllowedBefore: maxPhoneAttempts - 1,
	}))
	if err != nil {
		return err
	}
	perNetwork, err := wait(q.LoginNetworkWait(ctx, queries.LoginNetworkWaitParams{
		IpNetwork: network, Period: interval(attemptsWindow), AllowedBefore: maxNetworkAttempts - 1,
	}))
	if err != nil {
		return err
	}
	if longest := max(here, perPhone, perNetwork); longest > 0 {
		return &LimitError{RetryAfter: longest}
	}
	return nil
}

// wait переводит ответ запроса во время ожидания. Нет строки - ждать не нужно.
func wait(seconds int64, err error) (time.Duration, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("check login limits: %w", err)
	}
	return time.Duration(seconds) * time.Second, nil
}

func interval(d time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: d.Microseconds(), Valid: true}
}
