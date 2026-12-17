// Package session создаёт и проверяет сессии (ADR-003).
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

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const tokenBytes = 32

// Kind - вид сессии. Сессия одного вида не действует для другого.
type Kind struct {
	name string
	// maxAge - предельный срок, он не продлевается.
	maxAge time.Duration
	// idle - срок без активности.
	idle time.Duration
	// touchAfter - время активности обновляется не чаще, чтобы не писать в
	// базу при каждом запросе.
	touchAfter time.Duration
	// login и logout - действия в аудит-логе.
	login, logout audit.Action
}

var (
	// User - сессия владельца или сотрудника магазина.
	User = Kind{
		name: "user", maxAge: 90 * 24 * time.Hour, idle: 30 * 24 * time.Hour, touchAfter: time.Hour,
		login: audit.UserLogin, logout: audit.UserLogout,
	}
	// Platform - сессия супер-админа.
	Platform = Kind{
		name: "platform", maxAge: 8 * time.Hour, idle: 30 * time.Minute, touchAfter: time.Minute,
		login: audit.PlatformLogin, logout: audit.PlatformLogout,
	}
)

// ErrNotFound не уточняет причину: сессии нет, она истекла или завершена.
var ErrNotFound = errors.New("session: not found")

// Store открывает транзакцию к общим таблицам платформы.
type Store interface {
	WithPlatformTx(ctx context.Context, fn func(q *queries.Queries) error) error
}

// Service работает с сессиями одного вида.
type Service struct {
	store Store
	kind  Kind
}

// NewService создаёт сервис.
func NewService(store Store, kind Kind) *Service { return &Service{store: store, kind: kind} }

// New - созданная сессия. Token больше нигде не появляется: в базе только хеш.
type New struct {
	Token     string
	ExpiresAt time.Time
}

// Create создаёт сессию владельцу номера, а при первом входе и пользователя.
// Вызывается только после проверки кода или пароля.
func (s *Service) Create(ctx context.Context, phone string) (New, error) {
	return s.CreateWith(ctx, phone, func(*queries.Queries, pgtype.UUID) error { return nil })
}

// CreateWith сначала выполняет before в той же транзакции. Номер в это время
// заблокирован: другой вход с него ждёт. Ошибка before отменяет всё.
func (s *Service) CreateWith(ctx context.Context, phone string, before func(q *queries.Queries, userID pgtype.UUID) error) (New, error) {
	raw := make([]byte, tokenBytes)
	rand.Read(raw) // не возвращает ошибку: при сбое программа завершается
	created := New{Token: base64.RawURLEncoding.EncodeToString(raw)}

	err := s.store.WithPlatformTx(ctx, func(q *queries.Queries) error {
		userID, err := findOrCreateUser(ctx, q, phone)
		if err != nil {
			return err
		}
		if err := before(q, userID); err != nil {
			return err
		}
		expiresAt, err := q.CreateSession(ctx, queries.CreateSessionParams{
			TokenHash: hash(created.Token), Kind: s.kind.name, UserID: userID, MaxAge: interval(s.kind.maxAge),
		})
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		created.ExpiresAt = expiresAt.Time
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: s.kind.login})
	})
	if err != nil {
		return New{}, err
	}
	return created, nil
}

// DeleteAll завершает все сессии пользователя этого вида.
func (s *Service) DeleteAll(ctx context.Context, q *queries.Queries, userID pgtype.UUID) error {
	if err := q.DeleteUserSessions(ctx, queries.DeleteUserSessionsParams{UserID: userID, Kind: s.kind.name}); err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}
	return nil
}

// DeleteInactive удаляет сессии всех видов, которые уже не действуют.
func DeleteInactive(ctx context.Context, q *queries.Queries) error {
	for _, kind := range []Kind{User, Platform} {
		if err := q.DeleteInactiveSessions(ctx, queries.DeleteInactiveSessionsParams{Kind: kind.name, Idle: interval(kind.idle)}); err != nil {
			return fmt.Errorf("delete inactive sessions: %w", err)
		}
	}
	return nil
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
			TokenHash: hash(token), Kind: s.kind.name,
			TouchAfter: interval(s.kind.touchAfter), Idle: interval(s.kind.idle),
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
		userID, err := q.DeleteSession(ctx, queries.DeleteSessionParams{TokenHash: hash(token), Kind: s.kind.name})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // уже завершена
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: s.kind.logout})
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
