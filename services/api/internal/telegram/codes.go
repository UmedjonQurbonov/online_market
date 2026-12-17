package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/phone"
)

// Codes повторяет отправку кода, который запросили до подключения номера.
type Codes interface {
	Resend(ctx context.Context, phone string) (sent bool, err error)
}

// EnableCodes включает коды входа: бот начинает просить номер телефона.
// Вызывается до Run.
func (s *Service) EnableCodes(codes Codes) { s.codes = codes }

// BotURL возвращает ссылку на бота для страницы входа.
func (s *Service) BotURL(ctx context.Context) (string, error) {
	if s.codes == nil {
		return "", ErrUnavailable
	}
	name, err := s.username(ctx)
	if err != nil {
		return "", err
	}
	return "https://t.me/" + name + "?start=" + loginStart, nil
}

// SendCode отправляет код в чат, который подтвердил номер. Если такого нет, это
// не ошибка: иначе ответ выдавал бы, чей номер подключён. Бот пришлёт код, как
// только человек поделится номером.
func (s *Service) SendCode(ctx context.Context, number, code string, _ otp.Lang) error {
	var chatID int64
	err := s.db.WithPlatformTx(ctx, func(q *queries.Queries) (err error) {
		chatID, err = q.GetTelegramPhoneChat(ctx, number)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get telegram chat: %w", err)
	}
	err = s.bot.send(ctx, chatID, fmt.Sprintf(codeText, code), copyButton(code))
	var failure *apiError
	if !errors.As(err, &failure) || !failure.unreachable() {
		return err
	}
	err = s.db.WithPlatformTx(ctx, func(q *queries.Queries) error {
		return q.DeleteTelegramPhone(ctx, queries.DeleteTelegramPhoneParams{Phone: number, ChatID: chatID})
	})
	if err != nil {
		return fmt.Errorf("delete telegram phone: %w", err)
	}
	return nil
}

// acceptContact подключает номер к чату. Принимается только номер самого
// отправителя: чужой контакт из записной книжки открыл бы чужой вход.
func (s *Service) acceptContact(ctx context.Context, chatID, senderID int64, shared contact) error {
	if senderID == 0 || shared.UserID != senderID {
		s.answer(ctx, chatID, foreignContact, phoneButton())
		return nil
	}
	// Telegram присылает номер с кодом страны, но не всегда с плюсом.
	number, err := phone.Normalize("+" + strings.TrimPrefix(shared.Phone, "+"))
	if err != nil {
		s.answer(ctx, chatID, unsupportedPhone, removeKeyboard())
		return nil
	}
	err = s.db.WithPlatformTx(ctx, func(q *queries.Queries) error {
		if err := q.DeleteOtherTelegramPhones(ctx, queries.DeleteOtherTelegramPhonesParams{ChatID: chatID, Phone: number}); err != nil {
			return err
		}
		return q.SaveTelegramPhone(ctx, queries.SaveTelegramPhoneParams{Phone: number, ChatID: chatID})
	})
	if err != nil {
		return fmt.Errorf("save telegram phone: %w", err)
	}
	sent, err := s.codes.Resend(ctx, number)
	if err != nil {
		slog.Warn("telegram: resend code", "error", err) // номер подключён, код можно запросить снова
	}
	answer := fmt.Sprintf(phoneSaved, s.adminURL+"/login/password")
	if sent && err == nil {
		answer = phoneSavedCodeSent
	}
	s.answer(ctx, chatID, answer, removeKeyboard())
	return nil
}

type markup = map[string]any

func phoneButton() markup {
	return markup{
		"keyboard":          [][]markup{{{"text": shareButton, "request_contact": true}}},
		"resize_keyboard":   true,
		"one_time_keyboard": true,
	}
}

func removeKeyboard() markup { return markup{"remove_keyboard": true} }

func copyButton(code string) markup {
	return markup{"inline_keyboard": [][]markup{{{"text": copyText, "copy_text": markup{"text": code}}}}}
}
