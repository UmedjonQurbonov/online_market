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
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/sms"
)

const (
	// TTL - срок действия кода.
	TTL = 5 * time.Minute
	// MaxAttempts - после стольких проверок код недействителен, даже верный.
	MaxAttempts = 5
)

// Lang - язык сообщения.
type Lang string

const (
	Russian Lang = "ru"
	Tajik   Lang = "tg"
)

// Кириллица помещается в одно SMS, если в тексте не больше 70 знаков. Более
// длинный текст провайдер разобьёт на два платных сообщения.
var texts = map[Lang]string{
	Russian: "Код для входа в Online Market: %s. Никому его не сообщайте.",
	// TODO(stage-3): перевод должен проверить носитель языка.
	Tajik: "Рамзи вуруд ба Online Market: %s. Онро ба касе нагӯед.",
}

var (
	// ErrInvalidCode не уточняет причину: код неверный, истёк, использован,
	// исчерпаны попытки или его не запрашивали.
	ErrInvalidCode = errors.New("otp: invalid code")
	// ErrNotSent - провайдер не принял сообщение.
	ErrNotSent = errors.New("otp: code not sent")
	// ErrPlatformLimit - исчерпан дневной лимит сообщений всей платформы.
	ErrPlatformLimit = errors.New("otp: daily platform limit reached")
)

// Sender доставляет код на номер в формате E.164.
type Sender interface {
	SendCode(ctx context.Context, phone, code string, lang Lang) error
}

type smsSender struct{ provider sms.Provider }

// SMS отправляет коды в SMS.
func SMS(provider sms.Provider) Sender { return smsSender{provider} }

func (s smsSender) SendCode(ctx context.Context, phone, code string, lang Lang) error {
	return s.provider.Send(ctx, phone, fmt.Sprintf(texts[lang], code))
}

// Store хранит коды в виде HMAC.
type Store interface {
	WithPlatformTx(ctx context.Context, fn func(q *queries.Queries) error) error
	// UseOTP учитывает попытку и гасит верный код. Возвращает pgx.ErrNoRows,
	// если действующего кода нет.
	UseOTP(ctx context.Context, phone string, codeHMAC []byte, maxAttempts int32) (bool, error)
}

// Service выдаёт и проверяет коды. Номера ожидает в формате phone.Normalize.
type Service struct {
	store  Store
	sender Sender
	secret []byte
	limits Limits
}

// NewService создаёт сервис. С ключом secret вычисляется HMAC кодов.
func NewService(store Store, sender Sender, secret string, limits Limits) *Service {
	return &Service{store: store, sender: sender, secret: []byte(secret), limits: limits}
}

// Send проверяет лимиты, создаёт код взамен прежнего и отправляет его на номер.
// Неудачная отправка тоже входит в лимиты: провайдер мог за неё взять деньги.
func (s *Service) Send(ctx context.Context, phone string, network netip.Prefix, lang Lang) error {
	if texts[lang] == "" {
		return fmt.Errorf("otp: unknown language %q", lang)
	}
	code, err := newCode()
	if err != nil {
		return err
	}
	err = s.store.WithPlatformTx(ctx, func(q *queries.Queries) error {
		// Между проверкой лимитов и записью не вмешается другая отправка.
		if err := q.LockOTPSends(ctx); err != nil {
			return fmt.Errorf("lock otp sends: %w", err)
		}
		if err := s.checkLimits(ctx, q, phone, network); err != nil {
			return err
		}
		return s.save(ctx, q, phone, network, code)
	})
	if err != nil {
		return err
	}
	// Код уходит после фиксации: провайдер не должен задерживать другие отправки.
	return s.deliver(ctx, phone, code, lang)
}

// Resend отправляет новый код вместо действующего, если его запрашивали. Нужен
// каналу, который узнал адрес человека уже после запроса (ADR-014). В лимиты не
// входит: запрос уже учтён, а попытки ввода не обнуляются. Возвращает false,
// если действующего кода нет.
func (s *Service) Resend(ctx context.Context, phone string) (bool, error) {
	code, err := newCode()
	if err != nil {
		return false, err
	}
	var replaced int64
	err = s.store.WithPlatformTx(ctx, func(q *queries.Queries) (err error) {
		replaced, err = q.ReplaceActiveOTP(ctx, queries.ReplaceActiveOTPParams{
			Phone: phone, CodeHmac: s.hash(phone, code), Ttl: interval(TTL), MaxAttempts: MaxAttempts,
		})
		return err
	})
	if err != nil {
		return false, fmt.Errorf("replace otp: %w", err)
	}
	if replaced == 0 {
		return false, nil
	}
	return true, s.deliver(ctx, phone, code, Russian)
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generate otp: %w", err)
	}
	return fmt.Sprintf("%06d", n), nil
}

func (s *Service) deliver(ctx context.Context, phone, code string, lang Lang) error {
	if err := s.sender.SendCode(ctx, phone, code, lang); err != nil {
		// Ошибка провайдера может содержать адрес запроса с номером и кодом,
		// поэтому в лог идёт только её текст без них.
		reason := strings.NewReplacer(code, "***", strings.TrimPrefix(phone, "+"), "***").Replace(err.Error())
		return fmt.Errorf("%w: %s", ErrNotSent, reason)
	}
	return nil
}

// DeleteExpired удаляет истёкшие коды и отправки, которые уже не влияют на лимиты.
func DeleteExpired(ctx context.Context, q *queries.Queries) error {
	if err := q.DeleteOldOTPSends(ctx, interval(day)); err != nil {
		return fmt.Errorf("delete old otp sends: %w", err)
	}
	if err := q.DeleteExpiredOTPs(ctx); err != nil {
		return fmt.Errorf("delete expired otps: %w", err)
	}
	return nil
}

// save записывает отправку и код.
func (s *Service) save(ctx context.Context, q *queries.Queries, phone string, network netip.Prefix, code string) error {
	if err := q.RecordOTPSend(ctx, queries.RecordOTPSendParams{Phone: phone, IpNetwork: network}); err != nil {
		return fmt.Errorf("record otp send: %w", err)
	}
	err := q.SaveOTP(ctx, queries.SaveOTPParams{Phone: phone, CodeHmac: s.hash(phone, code), Ttl: interval(TTL)})
	if err != nil {
		return fmt.Errorf("save otp: %w", err)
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

// Reject учитывает неудачную попытку и не принимает код, даже верный. Нужен,
// когда не прошла другая проверка входа: её тоже нельзя перебирать без лимита.
func (s *Service) Reject(ctx context.Context, phone string) error {
	// Пустое значение не равно ни одному HMAC.
	_, err := s.store.UseOTP(ctx, phone, []byte{}, MaxAttempts)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("reject otp: %w", err)
	}
	return nil
}

// hash связывает код с номером: код одного номера не подходит к другому.
func (s *Service) hash(phone, code string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("otp:" + phone + ":" + code))
	return mac.Sum(nil)
}
