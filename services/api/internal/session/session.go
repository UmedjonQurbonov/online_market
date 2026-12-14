// Package session создаёт и проверяет сессии владельцев и сотрудников (ADR-003).
package session

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const (
	// MaxAge - предельный срок сессии, он не продлевается.
	MaxAge = 90 * 24 * time.Hour
	// IdleTimeout - срок без активности.
	IdleTimeout = 30 * 24 * time.Hour
	// touchAfter - время активности обновляется не чаще, чтобы не писать в
	// базу при каждом запросе.
	touchAfter = time.Hour

	tokenBytes = 32
)

// ErrNotFound не уточняет причину: сессии нет, она истекла или завершена.
var ErrNotFound = errors.New("session: not found")

// Store открывает транзакцию к общим таблицам платформы.
type Store interface {
	WithPlatformTx(ctx context.Context, fn func(q *queries.Queries) error) error
}

// Service работает с сессиями.
type Service struct{ store Store }

// NewService создаёт сервис.
func NewService(store Store) *Service { return &Service{store: store} }

// New - созданная сессия. Token больше нигде не появляется: в базе только хеш.
type New struct {
	Token     string
	ExpiresAt time.Time
}

// Create создаёт сессию владельцу номера, а при первом входе и пользователя.
// Вызывается только после проверки кода.
func (s *Service) Create(ctx context.Context, phone string) (New, error) {
	raw := make([]byte, tokenBytes)
	rand.Read(raw) // не возвращает ошибку: при сбое программа завершается
	created := New{Token: base64.RawURLEncoding.EncodeToString(raw)}

	err := s.store.WithPlatformTx(ctx, func(q *queries.Queries) error {
		userID, err := findOrCreateUser(ctx, q, phone)
		if err != nil {
			return err
		}
		// TODO(stage-9): перенести очистку в worker.
		if err := q.DeleteInactiveSessions(ctx, interval(IdleTimeout)); err != nil {
			return fmt.Errorf("delete inactive sessions: %w", err)
		}
		expiresAt, err := q.CreateSession(ctx, queries.CreateSessionParams{
			TokenHash: hash(created.Token), UserID: userID, MaxAge: interval(MaxAge),
		})
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		created.ExpiresAt = expiresAt.Time
		return nil
	})
	if err != nil {
		return New{}, err
	}
	return created, nil
}

func findOrCreateUser(ctx context.Context, q *queries.Queries, phone string) (pgtype.UUID, error) {
	if err := q.LockPhoneIdentity(ctx, phone); err != nil {
		return pgtype.UUID{}, fmt.Errorf("lock phone: %w", err)
	}
	userID, err := q.GetUserIDByPhone(ctx, phone)
	if err == nil {
		return userID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, fmt.Errorf("find user: %w", err)
	}
	if userID, err = q.CreateUser(ctx); err != nil {
		return pgtype.UUID{}, fmt.Errorf("create user: %w", err)
	}
	err = q.CreatePhoneIdentity(ctx, queries.CreatePhoneIdentityParams{Phone: phone, UserID: userID})
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("create phone identity: %w", err)
	}
	return userID, nil
}

// Authenticate возвращает пользователя сессии или ErrNotFound. База проверяется
// каждый раз, поэтому завершённая сессия не действует со следующего запроса.
func (s *Service) Authenticate(ctx context.Context, token string) (pgtype.UUID, error) {
	var userID pgtype.UUID
	err := s.store.WithPlatformTx(ctx, func(q *queries.Queries) error {
		active, err := q.GetActiveSession(ctx, queries.GetActiveSessionParams{
			TokenHash: hash(token), TouchAfter: interval(touchAfter), Idle: interval(IdleTimeout),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get session: %w", err)
		}
		userID = active.UserID
		if active.Stale {
			if err := q.TouchSession(ctx, hash(token)); err != nil {
				return fmt.Errorf("touch session: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return pgtype.UUID{}, err
	}
	return userID, nil
}

// Phone возвращает номер, с которым входит пользователь.
func (s *Service) Phone(ctx context.Context, userID pgtype.UUID) (string, error) {
	var phone string
	err := s.store.WithPlatformTx(ctx, func(q *queries.Queries) (err error) {
		phone, err = q.GetUserPhone(ctx, userID)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("get user phone: %w", err)
	}
	return phone, nil
}

// Delete завершает сессию. Другие сессии пользователя остаются.
func (s *Service) Delete(ctx context.Context, token string) error {
	err := s.store.WithPlatformTx(ctx, func(q *queries.Queries) error {
		return q.DeleteSession(ctx, hash(token))
	})
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// CSRFToken вычисляет CSRF-токен сессии. По нему нельзя восстановить токен
// сессии, поэтому его можно вставлять в страницу.
func CSRFToken(token string) string {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("csrf"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ValidCSRFToken сравнивает CSRF-токен за постоянное время.
func ValidCSRFToken(token, csrf string) bool {
	return hmac.Equal([]byte(CSRFToken(token)), []byte(csrf))
}

// hash - SHA-256 без соли: токен случайный, перебрать его невозможно.
func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func interval(d time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: d.Microseconds(), Valid: true}
}
