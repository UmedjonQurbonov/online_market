// Package otp выдаёт и проверяет одноразовые коды входа.
package otp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/sms"
)

const (
	// TTL - срок действия кода.
	TTL = 5 * time.Minute
	// MaxAttempts - после стольких проверок код недействителен, даже верный.
	MaxAttempts = 5
)

var (
	// ErrInvalidCode не уточняет причину: код неверный, истёк, использован,
	// исчерпаны попытки или его не запрашивали.
	ErrInvalidCode = errors.New("otp: invalid code")
	// ErrNotSent - провайдер не принял SMS.
	ErrNotSent = errors.New("otp: sms not sent")
)

// Store хранит коды в виде HMAC.
type Store interface {
	SaveOTP(ctx context.Context, phone string, codeHMAC []byte, ttl time.Duration) error
	// UseOTP учитывает попытку и гасит верный код. Возвращает pgx.ErrNoRows,
	// если действующего кода нет.
	UseOTP(ctx context.Context, phone string, codeHMAC []byte, maxAttempts int32) (bool, error)
}

// Service выдаёт и проверяет коды. Номера ожидает в формате phone.Normalize.
type Service struct {
	store  Store
	sms    sms.Provider
	secret []byte
}

// NewService создаёт сервис. С ключом secret вычисляется HMAC кодов.
func NewService(store Store, provider sms.Provider, secret string) *Service {
	return &Service{store: store, sms: provider, secret: []byte(secret)}
}

// Send создаёт код, который заменяет прежний, и отправляет его на номер.
//
// TODO(stage-3): пауза между отправками, лимиты по номеру, IP и платформе.
func (s *Service) Send(ctx context.Context, phone string) error {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return fmt.Errorf("generate otp: %w", err)
	}
	code := fmt.Sprintf("%06d", n)
	if err := s.store.SaveOTP(ctx, phone, s.hash(phone, code), TTL); err != nil {
		return fmt.Errorf("save otp: %w", err)
	}
	// TODO(stage-3): язык сообщения по языку страницы входа.
	text := fmt.Sprintf("Код для входа в Online Market: %s. Никому его не сообщайте.", code)
	if err := s.sms.Send(ctx, phone, text); err != nil {
		// Ошибка провайдера может содержать адрес запроса с номером и кодом,
		// поэтому в лог идёт только её текст без них.
		reason := strings.NewReplacer(code, "***", strings.TrimPrefix(phone, "+"), "***").Replace(err.Error())
		return fmt.Errorf("%w: %s", ErrNotSent, reason)
	}
	return nil
}

var codePattern = regexp.MustCompile(`^[0-9]{6}$`)

// Verify проверяет код. Верный код принимается один раз.
func (s *Service) Verify(ctx context.Context, phone, code string) error {
	if !codePattern.MatchString(code) {
		return ErrInvalidCode // опечатка в формате не тратит попытку
	}
	valid, err := s.store.UseOTP(ctx, phone, s.hash(phone, code), MaxAttempts)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !valid {
		return ErrInvalidCode
	}
	if err != nil {
		return fmt.Errorf("use otp: %w", err)
	}
	return nil
}

// hash связывает код с номером: код одного номера не подходит к другому.
func (s *Service) hash(phone, code string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("otp:" + phone + ":" + code))
	return mac.Sum(nil)
}
