package order

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/outbox"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/phone"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/stock"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const (
	// MaxPerPhoneHour - заказов с одного номера за час в одном магазине.
	MaxPerPhoneHour = 5
	// reserveFor - сколько новый заказ держит товар без подтверждения.
	reserveFor = 72 * time.Hour

	maxName    = 100
	maxComment = 500
	maxAddress = 300
)

var (
	// ErrInvalidGuest - гостевая сессия не из 32 байт.
	ErrInvalidGuest = errors.New("order: invalid guest session")
	// ErrInvalidMethod - способ получения не выбран.
	ErrInvalidMethod = errors.New("order: invalid method")
	// ErrInvalidLang - язык не ru и не tg.
	ErrInvalidLang = errors.New("order: invalid language")
	// ErrInvalidName - имя пустое или длиннее 100 символов.
	ErrInvalidName = errors.New("order: invalid customer name")
	// ErrInvalidComment - комментарий длиннее 500 символов.
	ErrInvalidComment = errors.New("order: invalid comment")
	// ErrInvalidAddress - адреса доставки нет, либо он или ориентир длиннее 300 символов.
	ErrInvalidAddress = errors.New("order: invalid address")
	// ErrNoConsent - покупатель не дал согласие на обработку данных.
	ErrNoConsent = errors.New("order: no consent")
	// ErrKeyReused - с этим ключом уже создан заказ с другим содержимым.
	ErrKeyReused = errors.New("order: idempotency key is used by another request")
)

// LimitError - исчерпан лимит заказов номера или IP.
type LimitError struct{ RetryAfter time.Duration }

func (e *LimitError) Error() string {
	return fmt.Sprintf("order: too many orders, retry after %s", e.RetryAfter)
}

// Change - почему корзину нельзя заказать такой, какой её видел покупатель.
type Change string

const (
	// CartChanged - какую-то строку заказать нельзя.
	CartChanged Change = "cart_changed"
	// MethodUnavailable - магазин не отдаёт заказы этим способом.
	MethodUnavailable Change = "method_unavailable"
	// TotalChanged - сумма другая.
	TotalChanged Change = "total_changed"
)

// ChangedError - заказ не создан: покупатель должен подтвердить новый расчёт.
type ChangedError struct {
	Change Change
	Quote  Quote
}

func (e *ChangedError) Error() string { return "order: " + string(e.Change) }

// Guest - гостевая сессия: 32 случайных байта из cookie покупателя. Это секрет,
// из него вычисляется ссылка на заказ.
type Guest [sha256.Size]byte

// ParseGuest читает сессию в base64url без дополнения.
func ParseGuest(text string) (Guest, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(text)
	if err != nil || len(raw) != len(Guest{}) {
		return Guest{}, ErrInvalidGuest
	}
	return Guest(raw), nil
}

// token - токен ссылки на заказ. Он вычисляется, поэтому повтор запроса
// возвращает ту же ссылку, хотя в базе её нет.
func (g Guest) token(storeID, key pgtype.UUID) string {
	mac := hmac.New(sha256.New, g[:])
	mac.Write([]byte("order:" + storeID.String() + ":" + key.String()))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Input - заказ, как его прислал покупатель. Цен в нём нет.
type Input struct {
	Lines  []CartLine
	Method Method
	// Total - сумма, которую покупатель видел на экране. Для расчёта она не
	// используется.
	Total string

	Name, Phone, Comment string
	Address, Landmark    string // только у Delivery
	Lang                 string // ru или tg
	ConsentVersion       string // версия согласия, с которой согласился покупатель
}

// Request - кто и с каким ключом создаёт заказ.
type Request struct {
	Guest   Guest
	Key     pgtype.UUID  // Idempotency-Key
	Network netip.Prefix // сеть покупателя, только для лимита
}

// Created - созданный заказ.
type Created struct {
	Number   int64
	Total    money.Amount
	Token    string // токен страницы статуса, в базе только его хеш
	Repeated bool   // заказ создан раньше этим же запросом
}

// Create создаёт заказ и резервирует товар в одной транзакции. Повтор с тем же
// ключом и содержимым возвращает прежний заказ. Если корзина или сумма уже не
// те, возвращает *ChangedError, если заказов слишком много - *LimitError.
// Опубликован ли магазин, проверяет вызывающий код.
func (s *Service) Create(ctx context.Context, storeID pgtype.UUID, request Request, input Input) (Created, error) {
	input, err := clean(input)
	if err != nil {
		return Created{}, err
	}
	content, err := json.Marshal(input)
	if err != nil {
		return Created{}, fmt.Errorf("encode request: %w", err)
	}
	guestHash, requestHash := sha256.Sum256(request.Guest[:]), sha256.Sum256(content)
	created := Created{Token: request.Guest.token(storeID, request.Key)}

	err = s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := q.LockOrders(ctx); err != nil {
			return fmt.Errorf("lock orders: %w", err)
		}
		previous, err := q.FindOrderByKey(ctx, queries.FindOrderByKeyParams{GuestHash: guestHash[:], IdempotencyKey: request.Key})
		if err == nil {
			if [sha256.Size]byte(previous.RequestHash) != requestHash {
				return ErrKeyReused
			}
			created.Number, created.Repeated = previous.Number, true
			created.Total = money.Amount{Minor: previous.TotalMinor, Currency: money.Currency(previous.CurrencyCode)}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("find order by key: %w", err)
		}
		if err := s.checkLimits(ctx, q, input.Phone, request.Network); err != nil {
			return err
		}
		now, err := q.TransactionTime(ctx)
		if err != nil {
			return fmt.Errorf("transaction time: %w", err)
		}
		quote, err := lockedQuote(ctx, q, input, now.Time)
		if err != nil {
			return err
		}
		id, number, err := insert(ctx, q, request.Key, guestHash[:], requestHash[:], input, quote)
		if err != nil {
			return err
		}
		lines := make([]stock.Line, len(quote.Lines))
		for i, line := range quote.Lines {
			lines[i] = stock.Line{VariantID: line.VariantID, Quantity: line.Amount}
		}
		if err := stock.Reserve(ctx, q, reservationKey(id), lines, now.Time.Add(reserveFor)); err != nil {
			return fmt.Errorf("reserve: %w", err)
		}
		tokenHash := sha256.Sum256([]byte(created.Token))
		if err := q.CreateOrderLink(ctx, queries.CreateOrderLinkParams{TokenHash: tokenHash[:], OrderID: id}); err != nil {
			return fmt.Errorf("create order link: %w", err)
		}
		// TODO(stage-9): очистку всех магазинов перенести в worker. Сейчас сети
		// последних заказов хранятся до следующего заказа в магазине.
		if err := q.DeleteOldOrderIPs(ctx); err != nil {
			return fmt.Errorf("delete old order ips: %w", err)
		}
		if err := q.RecordOrderIP(ctx, request.Network); err != nil {
			return fmt.Errorf("record order ip: %w", err)
		}
		if err := outbox.Add(ctx, q, outbox.OrderCreated, outbox.OrderPayload{OrderID: id}); err != nil {
			return err
		}
		created.Number, created.Total = number, quote.Total
		return nil
	})
	if err != nil {
		return Created{}, err
	}
	return created, nil
}

// reservationKey - ключ резерва заказа в пакете stock.
func reservationKey(orderID pgtype.UUID) string { return "order:" + orderID.String() }

// checkLimits вызывается после LockOrders. Считаются только созданные заказы.
func (s *Service) checkLimits(ctx context.Context, q *queries.Queries, phone string, network netip.Prefix) error {
	byPhone, err := wait(q.OrderPhoneWait(ctx, queries.OrderPhoneWaitParams{Phone: phone, AllowedBefore: MaxPerPhoneHour - 1}))
	if err != nil {
		return err
	}
	byNetwork, err := wait(q.OrderNetworkWait(ctx, queries.OrderNetworkWaitParams{IpNetwork: network, AllowedBefore: s.perNetworkHour - 1}))
	if err != nil {
		return err
	}
	if longest := max(byPhone, byNetwork); longest > 0 {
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
		return 0, fmt.Errorf("check order limits: %w", err)
	}
	return time.Duration(seconds) * time.Second, nil
}

// lockedQuote освобождает просроченные резервы и считает корзину, не давая
// товарам и остатку измениться до конца транзакции.
func lockedQuote(ctx context.Context, q *queries.Queries, input Input, now time.Time) (Quote, error) {
	ids := make([]pgtype.UUID, len(input.Lines))
	for i, line := range input.Lines {
		ids[i] = line.VariantID
	}
	if _, err := stock.ReleaseExpired(ctx, q, now); err != nil {
		return Quote{}, err
	}
	if err := q.LockOrderedProducts(ctx, ids); err != nil {
		return Quote{}, fmt.Errorf("lock products: %w", err)
	}
	if err := q.LockOrderedStock(ctx, ids); err != nil {
		return Quote{}, fmt.Errorf("lock stock: %w", err)
	}
	result, err := quote(ctx, q, input.Lines, input.Method)
	if err != nil {
		return Quote{}, err
	}
	switch {
	case !result.Valid():
		return Quote{}, &ChangedError{CartChanged, result}
	case result.Method != input.Method:
		return Quote{}, &ChangedError{MethodUnavailable, result}
	case result.Total.String() != input.Total:
		return Quote{}, &ChangedError{TotalChanged, result}
	}
	return result, nil
}

// savedChoice - отличие варианта в order_lines.choices.
type savedChoice struct {
	NameRU  string `json:"name_ru"`
	NameTG  string `json:"name_tg"`
	ValueRU string `json:"value_ru"`
	ValueTG string `json:"value_tg"`
}

// insert записывает заказ, его строки и начало истории.
func insert(ctx context.Context, q *queries.Queries, key pgtype.UUID, guestHash, requestHash []byte, input Input, quote Quote) (pgtype.UUID, int64, error) {
	order, err := q.CreateOrder(ctx, queries.CreateOrderParams{
		GuestHash: guestHash, IdempotencyKey: key, RequestHash: requestHash,
		CustomerName: input.Name, CustomerPhone: input.Phone, Comment: input.Comment, Lang: input.Lang, ConsentVersion: input.ConsentVersion,
		Method: string(input.Method), Address: input.Address, Landmark: input.Landmark,
		SubtotalMinor: quote.Subtotal.Minor, DiscountMinor: quote.Discount.Minor, ShippingMinor: minor(quote.Shipping),
		TotalMinor: quote.Total.Minor, CurrencyCode: string(quote.Total.Currency),
	})
	if err != nil {
		return pgtype.UUID{}, 0, fmt.Errorf("create order: %w", err)
	}
	for i, line := range quote.Lines {
		v := line.Variant
		choices := make([]savedChoice, len(v.Choices))
		for j, choice := range v.Choices {
			choices[j] = savedChoice(choice)
		}
		encoded, err := json.Marshal(choices)
		if err != nil {
			return pgtype.UUID{}, 0, fmt.Errorf("encode choices: %w", err)
		}
		err = q.CreateOrderLine(ctx, queries.CreateOrderLineParams{
			OrderID: order.ID, Position: int32(i + 1), ProductID: v.ProductID, VariantID: v.ID,
			NameRu: v.NameRU, NameTg: v.NameTG, Sku: v.SKU, Choices: encoded,
			Unit: string(v.Quantity.Unit), Quantity: decimal.ToNumeric(&line.Amount),
			PriceMinor: v.Price.Minor, OldPriceMinor: minor(v.OldPrice), TotalMinor: line.Total.Minor, CurrencyCode: string(line.Total.Currency),
		})
		if err != nil {
			return pgtype.UUID{}, 0, fmt.Errorf("create order line: %w", err)
		}
	}
	if err := q.RecordOrderStatus(ctx, queries.RecordOrderStatusParams{OrderID: order.ID, NewStatus: string(New)}); err != nil {
		return pgtype.UUID{}, 0, fmt.Errorf("record order status: %w", err)
	}
	return order.ID, order.Number, nil
}

func minor(a *money.Amount) pgtype.Int8 {
	if a == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: a.Minor, Valid: true}
}

// consentVersion - версию согласия присылает Next.js: он показал этот текст.
var consentVersion = regexp.MustCompile(`^[a-z0-9.-]{1,50}$`)

// clean проверяет всё, что не зависит от магазина, и приводит к одному виду.
// Ошибки номера - из пакета phone.
func clean(input Input) (Input, error) {
	if len(input.Lines) == 0 {
		return input, ErrInvalidCart
	}
	if err := checkCart(input.Lines); err != nil {
		return input, err
	}
	if input.Method != Pickup && input.Method != Delivery {
		return input, ErrInvalidMethod
	}
	if input.Lang != "ru" && input.Lang != "tg" {
		return input, ErrInvalidLang
	}
	var err error
	if input.Name, err = store.CleanLine(input.Name, maxName); err != nil {
		return input, ErrInvalidName
	}
	if input.Phone, err = phone.Normalize(input.Phone); err != nil {
		return input, err
	}
	// В комментарии возможны переносы строк.
	var ok bool
	if input.Comment, ok = cleanText(input.Comment, maxComment); !ok {
		return input, ErrInvalidComment
	}
	if input.Method == Pickup {
		// Форма без JavaScript присылает адрес и при самовывозе. Он не нужен.
		input.Address, input.Landmark = "", ""
	} else {
		if input.Address, err = store.CleanLine(input.Address, maxAddress); err != nil {
			return input, ErrInvalidAddress
		}
		if input.Landmark = strings.TrimSpace(input.Landmark); !optionalLine(input.Landmark, maxAddress) {
			return input, ErrInvalidAddress
		}
	}
	if !consentVersion.MatchString(input.ConsentVersion) {
		return input, ErrNoConsent
	}
	return input, nil
}

// optionalLine сообщает, что текст пуст или подходит CleanLine.
func optionalLine(text string, maxLength int) bool {
	if text == "" {
		return true
	}
	_, err := store.CleanLine(text, maxLength)
	return err == nil
}
