// Package platform отвечает за вход супер-админа платформы (ADR-004).
package platform

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/totp"
)

// ErrInvalidCode не уточняет причину: номер не в списке супер-админов либо не
// подошёл код из SMS или из приложения.
var ErrInvalidCode = errors.New("platform: invalid code")

// Codes проверяет коды из SMS.
type Codes interface {
	Verify(ctx context.Context, phone, code string) error
	Reject(ctx context.Context, phone string) error
}

// Store открывает транзакцию к общим таблицам платформы.
type Store interface {
	WithPlatformTx(ctx context.Context, fn func(q *queries.Queries) error) error
}

// Service создаёт и проверяет сессии супер-админов.
type Service struct {
	admins   map[string]totp.Key
	codes    Codes
	sessions *session.Service
	store    Store
}

// NewService создаёт сервис. Ключи admins - номера в формате phone.Normalize.
func NewService(admins map[string]totp.Key, codes Codes, sessions *session.Service, store Store) *Service {
	return &Service{admins: admins, codes: codes, sessions: sessions, store: store}
}

// Login проверяет код из SMS и код из приложения. Неверный код приложения
// расходует попытку SMS-кода, но не гасит его. Поэтому перебрать код приложения
// без новых SMS нельзя, а после опечатки можно повторить ввод.
//
// TODO(stage-3): запись в аудит-лог.
func (s *Service) Login(ctx context.Context, phone, smsCode, appCode string) (session.New, error) {
	key, isAdmin := s.admins[phone]
	step, valid := key.Check(appCode, time.Now())
	if !isAdmin || !valid {
		if err := s.codes.Reject(ctx, phone); err != nil {
			return session.New{}, err
		}
		return session.New{}, ErrInvalidCode
	}
	err := s.codes.Verify(ctx, phone, smsCode)
	if errors.Is(err, otp.ErrInvalidCode) {
		return session.New{}, ErrInvalidCode
	}
	if err != nil {
		return session.New{}, err
	}
	if err := s.useStep(ctx, phone, step); err != nil {
		return session.New{}, err
	}
	return s.sessions.Create(ctx, phone)
}

// useStep не даёт войти дважды с одним кодом приложения.
func (s *Service) useStep(ctx context.Context, phone string, step int64) error {
	return s.store.WithPlatformTx(ctx, func(q *queries.Queries) error {
		rows, err := q.UseTOTPStep(ctx, queries.UseTOTPStepParams{Phone: phone, Step: step})
		if err != nil {
			return fmt.Errorf("use totp step: %w", err)
		}
		if rows == 0 {
			return ErrInvalidCode
		}
		return nil
	})
}

// Authenticate возвращает пользователя сессии или session.ErrNotFound. Номер
// сверяется со списком каждый раз: удалённый из настроек теряет доступ сразу
// после перезапуска API, а не по истечении сессии.
func (s *Service) Authenticate(ctx context.Context, token string) (pgtype.UUID, error) {
	userID, err := s.sessions.Authenticate(ctx, token)
	if err != nil {
		return pgtype.UUID{}, err
	}
	phone, err := s.sessions.Phone(ctx, userID)
	if err != nil {
		return pgtype.UUID{}, err
	}
	if _, ok := s.admins[phone]; !ok {
		return pgtype.UUID{}, session.ErrNotFound
	}
	return userID, nil
}

// Phone возвращает номер супер-админа.
func (s *Service) Phone(ctx context.Context, userID pgtype.UUID) (string, error) {
	return s.sessions.Phone(ctx, userID)
}

// Delete завершает сессию.
//
// TODO(stage-3): запись в аудит-лог.
func (s *Service) Delete(ctx context.Context, token string) error {
	return s.sessions.Delete(ctx, token)
}
