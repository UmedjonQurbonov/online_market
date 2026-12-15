package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/phone"
)

// maxCheckoutText - длина адреса самовывоза и условий доставки.
const maxCheckoutText = 300

var (
	// ErrInvalidPickupAddress - адрес длиннее 300 символов, только на таджикском
	// или пуст при включённом самовывозе.
	ErrInvalidPickupAddress = errors.New("store: invalid pickup address")
	// ErrInvalidDeliveryPrice - доставка включена, а цена не указана.
	ErrInvalidDeliveryPrice = errors.New("store: invalid delivery price")
	// ErrInvalidDeliveryTerms - условия длиннее 300 символов или только на таджикском.
	ErrInvalidDeliveryTerms = errors.New("store: invalid delivery terms")
)

// CheckoutSettings - как магазин отдаёт заказы (ADR-009). Выключенный способ
// сохраняет свои данные: включив его снова, владелец не вводит их заново.
type CheckoutSettings struct {
	Phone string // E.164, пусто - не указан

	PickupEnabled                    bool
	PickupAddressRU, PickupAddressTG string
	DeliveryEnabled                  bool
	DeliveryPrice                    *money.Amount // nil - не указана, ноль - бесплатно
	DeliveryTermsRU, DeliveryTermsTG string
}

// Ready сообщает, что магазин может принимать заказы.
func (c CheckoutSettings) Ready() bool {
	return c.Phone != "" && (c.PickupEnabled || c.DeliveryEnabled)
}

// Checkout возвращает настройки получения заказа. Пока их не сохраняли, они пусты.
func (s *Service) Checkout(ctx context.Context, storeID pgtype.UUID) (CheckoutSettings, error) {
	var settings CheckoutSettings
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		var err error
		settings, err = LoadCheckout(ctx, queries.New(tx))
		return err
	})
	return settings, err
}

// SaveCheckout заменяет настройки получения заказа от имени userID и возвращает
// их в сохранённом виде. Право EditSettings проверяет вызывающий код.
func (s *Service) SaveCheckout(ctx context.Context, userID, storeID pgtype.UUID, settings CheckoutSettings) (CheckoutSettings, error) {
	settings, err := cleanCheckout(settings)
	if err != nil {
		return CheckoutSettings{}, err
	}
	err = s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		// Блокировка не даёт параллельному изменению исказить прежние значения в
		// аудит-логе.
		if _, err := q.LockStoreName(ctx); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return fmt.Errorf("lock store: %w", err)
		}
		old, err := LoadCheckout(ctx, q)
		if err != nil {
			return err
		}
		changes, before := map[string]audit.Change{}, old.fields()
		for name, value := range settings.fields() {
			if !reflect.DeepEqual(before[name], value) {
				changes[name] = audit.Change{Old: before[name], New: value}
			}
		}
		if len(changes) == 0 {
			return nil
		}
		params := queries.SaveCheckoutSettingsParams{
			Phone: settings.Phone, CurrencyCode: string(money.TJS),
			PickupEnabled: settings.PickupEnabled, PickupAddressRu: settings.PickupAddressRU, PickupAddressTg: settings.PickupAddressTG,
			DeliveryEnabled: settings.DeliveryEnabled, DeliveryTermsRu: settings.DeliveryTermsRU, DeliveryTermsTg: settings.DeliveryTermsTG,
		}
		if price := settings.DeliveryPrice; price != nil {
			params.DeliveryPriceMinor = pgtype.Int8{Int64: price.Minor, Valid: true}
			params.CurrencyCode = string(price.Currency)
		}
		if err := q.SaveCheckoutSettings(ctx, params); err != nil {
			return fmt.Errorf("save checkout settings: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.CheckoutUpdate, ObjectID: storeID, Changes: changes})
	})
	if err != nil {
		return CheckoutSettings{}, err
	}
	return settings, nil
}

// LoadCheckout - то же, что Checkout, в транзакции вызывающего кода.
func LoadCheckout(ctx context.Context, q *queries.Queries) (CheckoutSettings, error) {
	row, err := q.GetCheckoutSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return CheckoutSettings{}, nil
	}
	if err != nil {
		return CheckoutSettings{}, fmt.Errorf("get checkout settings: %w", err)
	}
	settings := CheckoutSettings{
		Phone: row.Phone, PickupEnabled: row.PickupEnabled, PickupAddressRU: row.PickupAddressRu, PickupAddressTG: row.PickupAddressTg,
		DeliveryEnabled: row.DeliveryEnabled, DeliveryTermsRU: row.DeliveryTermsRu, DeliveryTermsTG: row.DeliveryTermsTg,
	}
	if row.DeliveryPriceMinor.Valid {
		settings.DeliveryPrice = &money.Amount{Minor: row.DeliveryPriceMinor.Int64, Currency: money.Currency(row.CurrencyCode)}
	}
	return settings, nil
}

func cleanCheckout(c CheckoutSettings) (CheckoutSettings, error) {
	var err error
	if c.Phone = strings.TrimSpace(c.Phone); c.Phone != "" {
		if c.Phone, err = phone.Normalize(c.Phone); err != nil {
			return c, err
		}
	}
	if !cleanTexts(&c.PickupAddressRU, &c.PickupAddressTG) || (c.PickupEnabled && c.PickupAddressRU == "") {
		return c, ErrInvalidPickupAddress
	}
	if c.DeliveryEnabled && c.DeliveryPrice == nil {
		return c, ErrInvalidDeliveryPrice
	}
	if !cleanTexts(&c.DeliveryTermsRU, &c.DeliveryTermsTG) {
		return c, ErrInvalidDeliveryTerms
	}
	return c, nil
}

// cleanTexts убирает пробелы по краям необязательного текста на двух языках и
// сообщает, подходит ли он. Таджикский без русского не подходит.
func cleanTexts(ru, tg *string) bool {
	for _, text := range []*string{ru, tg} {
		if *text = strings.TrimSpace(*text); *text == "" {
			continue
		}
		var err error
		if *text, err = CleanLine(*text, maxCheckoutText); err != nil {
			return false
		}
	}
	return *ru != "" || *tg == ""
}

// fields - содержимое настроек для сравнения и аудит-лога.
func (c CheckoutSettings) fields() map[string]any {
	var price any // nil - не указана
	if c.DeliveryPrice != nil {
		price = c.DeliveryPrice.String()
	}
	return map[string]any{
		"phone":          c.Phone,
		"pickup_enabled": c.PickupEnabled, "pickup_address_ru": c.PickupAddressRU, "pickup_address_tg": c.PickupAddressTG,
		"delivery_enabled": c.DeliveryEnabled, "delivery_price": price,
		"delivery_terms_ru": c.DeliveryTermsRU, "delivery_terms_tg": c.DeliveryTermsTG,
	}
}
