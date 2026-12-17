package telegram

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/outbox"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// OrderMessage - событие: сообщить одному сотруднику о новом заказе. У каждого
// получателя своё событие, поэтому сбой у одного не повторит сообщение другим.
const OrderMessage outbox.Kind = "telegram.order"

var (
	// ErrUnavailable - бот не настроен или Telegram не отвечает.
	ErrUnavailable = errors.New("telegram: unavailable")
	// ErrInvalidLang - язык не ru и не tg.
	ErrInvalidLang = errors.New("telegram: invalid language")
)

// Database - доступ к магазинам, подключённым номерам и поиск токена подключения.
type Database interface {
	WithPlatformTx(ctx context.Context, fn func(q *queries.Queries) error) error
	WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error
	FindTelegramToken(ctx context.Context, tokenHash [sha256.Size]byte) (pgtype.UUID, error)
}

// Service подключает сотрудников и отправляет уведомления.
type Service struct {
	db       Database
	bot      *Client // nil: бот не настроен, уведомления выключены
	adminURL string  // адрес админки без / в конце
	name     atomic.Pointer[string]
	codes    Codes // nil: коды входа приходят не в Telegram
}

// NewService создаёт сервис.
func NewService(db Database, bot *Client, adminURL string) *Service {
	return &Service{db: db, bot: bot, adminURL: adminURL}
}

// Connection - подключён ли сотрудник к уведомлениям магазина.
type Connection struct {
	Available bool // бот настроен
	Connected bool
	Name      string // имя в Telegram
	Since     time.Time
}

// Connection возвращает подключение сотрудника userID. Права проверяет
// вызывающий код.
func (s *Service) Connection(ctx context.Context, userID, storeID pgtype.UUID) (Connection, error) {
	connection := Connection{Available: s.bot != nil}
	err := s.inStore(ctx, storeID, func(q *queries.Queries) error {
		link, err := q.GetTelegramLink(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("get telegram link: %w", err)
		}
		connection.Connected, connection.Name, connection.Since = true, link.Name, link.CreatedAt.Time
		return nil
	})
	return connection, err
}

// Connect подключает сотрудника к уведомлениям на языке lang. Если его номер уже
// подтверждён в боте, чат известен: подключает сразу и возвращает пустую строку.
// Иначе возвращает одноразовую ссылку на бота, она действует 15 минут.
func (s *Service) Connect(ctx context.Context, userID, storeID pgtype.UUID, lang string) (string, error) {
	if texts[lang] == nil {
		return "", ErrInvalidLang
	}
	if s.bot == nil {
		return "", ErrUnavailable
	}
	connected, err := s.connectKnownChat(ctx, userID, storeID, lang)
	if connected || err != nil {
		return "", err
	}
	name, err := s.username(ctx)
	if err != nil {
		return "", err
	}
	raw := make([]byte, sha256.Size)
	rand.Read(raw) // не возвращает ошибку: при сбое программа завершается
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	err = s.inStore(ctx, storeID, func(q *queries.Queries) error {
		return q.CreateTelegramToken(ctx, queries.CreateTelegramTokenParams{TokenHash: hash[:], UserID: userID, Lang: lang})
	})
	if err != nil {
		return "", fmt.Errorf("create telegram token: %w", err)
	}
	return "https://t.me/" + name + "?start=" + token, nil
}

// connectKnownChat подключает чат, который подтвердил номер сотрудника. false -
// такого чата нет или бот в нём заблокирован.
func (s *Service) connectKnownChat(ctx context.Context, userID, storeID pgtype.UUID, lang string) (bool, error) {
	var chatID int64
	err := s.db.WithPlatformTx(ctx, func(q *queries.Queries) error {
		number, err := q.GetUserPhone(ctx, userID)
		if err != nil {
			return err
		}
		chatID, err = q.GetTelegramPhoneChat(ctx, number)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get telegram chat: %w", err)
	}
	var storeName string
	err = s.inStore(ctx, storeID, func(q *queries.Queries) (err error) {
		storeName, err = q.GetStoreName(ctx)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("get store name: %w", err)
	}
	// Сначала сообщение: оно показывает, что чат доступен.
	name, err := s.bot.sendNamed(ctx, chatID, fmt.Sprintf(texts[lang].connected, storeName), nil)
	var failure *apiError
	if errors.As(err, &failure) && failure.unreachable() {
		return false, nil
	}
	if err != nil {
		slog.Warn("telegram: connect known chat", "error", err)
		return false, ErrUnavailable
	}
	err = s.inStore(ctx, storeID, func(q *queries.Queries) error {
		if err := q.SaveTelegramLink(ctx, queries.SaveTelegramLinkParams{UserID: userID, ChatID: chatID, Name: name, Lang: lang}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.TelegramConnect})
	})
	if err != nil {
		return false, fmt.Errorf("save telegram link: %w", err)
	}
	return true, nil
}

// username возвращает имя бота. Telegram спрашивает один раз.
func (s *Service) username(ctx context.Context) (string, error) {
	if name := s.name.Load(); name != nil {
		return *name, nil
	}
	found, err := s.bot.username(ctx)
	if err != nil {
		slog.Warn("telegram: get bot name", "error", err)
		return "", ErrUnavailable
	}
	s.name.Store(&found)
	return found, nil
}

// Disconnect отключает уведомления. Повторный вызов ничего не меняет.
func (s *Service) Disconnect(ctx context.Context, userID, storeID pgtype.UUID) error {
	return s.inStore(ctx, storeID, func(q *queries.Queries) error {
		n, err := q.DeleteTelegramLink(ctx, userID)
		if err != nil {
			return fmt.Errorf("delete telegram link: %w", err)
		}
		if n == 0 {
			return nil
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.TelegramDisconnect})
	})
}

type orderMessage struct {
	OrderID pgtype.UUID `json:"order_id"`
	UserID  pgtype.UUID `json:"user_id"`
}

// HandleOrderCreated создаёт по событию на каждого, кому нужно сообщить о заказе.
func (s *Service) HandleOrderCreated(_ context.Context, event outbox.Event) (outbox.Finish, error) {
	var payload outbox.OrderPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return nil, fmt.Errorf("decode payload: %w", err)
	}
	if s.bot == nil {
		return nil, nil
	}
	return func(ctx context.Context, q *queries.Queries) error {
		recipients, err := q.ListTelegramRecipients(ctx)
		if err != nil {
			return fmt.Errorf("list recipients: %w", err)
		}
		for _, r := range recipients {
			if !store.Role(r.Role).Can(store.ManageOrders) {
				continue
			}
			if err := outbox.Add(ctx, q, OrderMessage, orderMessage{OrderID: payload.OrderID, UserID: r.UserID}); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// HandleOrderMessage отправляет сообщение о заказе. Не отправляет, если
// сотрудник отключился или лишился доступа к заказам либо заказ уже обработан.
func (s *Service) HandleOrderMessage(ctx context.Context, event outbox.Event) (outbox.Finish, error) {
	var payload orderMessage
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return nil, fmt.Errorf("decode payload: %w", err)
	}
	if s.bot == nil {
		return nil, nil
	}
	var link queries.GetTelegramLinkRow
	var notice queries.GetOrderNoticeRow
	err := s.inStore(ctx, event.StoreID, func(q *queries.Queries) error {
		var err error
		if link, err = q.GetTelegramLink(ctx, payload.UserID); err != nil {
			return err
		}
		notice, err = q.GetOrderNotice(ctx, payload.OrderID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load notice: %w", err)
	}
	if !store.Role(link.Role).Can(store.ManageOrders) || notice.Status != "new" {
		return nil, nil
	}
	url := fmt.Sprintf("%s/stores/%s/orders/%s", s.adminURL, event.StoreID, payload.OrderID)
	err = s.bot.send(ctx, link.ChatID, orderText(texts[link.Lang], notice, url), nil)
	var failure *apiError
	if !errors.As(err, &failure) {
		return nil, err
	}
	if failure.unreachable() {
		slog.Info("telegram chat is disconnected", "error", failure)
		return func(ctx context.Context, q *queries.Queries) error {
			return q.DeleteTelegramChat(ctx, queries.DeleteTelegramChatParams{UserID: payload.UserID, ChatID: link.ChatID})
		}, nil
	}
	if failure.RetryAfter > 0 {
		return nil, &outbox.RetryAfterError{After: failure.RetryAfter, Err: err}
	}
	return nil, err
}

// orderText - сообщение о заказе. Данных покупателя в нём нет.
func orderText(t *text, o queries.GetOrderNoticeRow, url string) string {
	total := money.Amount{Minor: o.TotalMinor, Currency: money.Currency(o.CurrencyCode)}
	return fmt.Sprintf(t.order, o.Number, o.StoreName, strings.Replace(total.String(), ".", ",", 1), o.LineCount, t.methods[o.Method], url)
}

func (s *Service) inStore(ctx context.Context, storeID pgtype.UUID, fn func(q *queries.Queries) error) error {
	return s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error { return fn(queries.New(tx)) })
}
