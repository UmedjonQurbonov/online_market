package order

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// ErrLinkExpired - после завершения заказа прошло 30 дней.
var ErrLinkExpired = errors.New("order: link has expired")

// GuestOrder - заказ для страницы статуса. Адрес страницы могут увидеть и
// другие, поэтому имени, комментария, истории и ID здесь нет, а телефон и адрес
// скрыты частично.
type GuestOrder struct {
	Number                     int64
	Status                     Status
	CreatedAt                  time.Time
	Lang                       string
	Method                     Method
	MaskedPhone, MaskedAddress string
	Lines                      []Line
	Subtotal, Discount, Total  money.Amount
	Shipping                   *money.Amount

	// Контакты магазина сейчас, а не в момент заказа. Адрес - только у Pickup.
	StoreName, StorePhone            string
	PickupAddressRU, PickupAddressTG string
	StoreID                          pgtype.UUID
	Branding                         store.Branding
}

// GuestView возвращает заказ по токену из ссылки покупателя. Магазин может быть
// заблокирован или снят с публикации: статус и телефон продавца покупателю всё
// равно нужны. Если ссылки нет, она открыта на сайте другого магазина или магазин
// удалён, возвращает ErrNotFound.
func (s *Service) GuestView(ctx context.Context, slug, token string) (GuestOrder, error) {
	if !store.ValidSlug(slug) {
		return GuestOrder{}, ErrNotFound
	}
	link, err := s.db.FindOrderLink(ctx, sha256.Sum256([]byte(token)))
	if errors.Is(err, pgx.ErrNoRows) {
		return GuestOrder{}, ErrNotFound
	}
	if err != nil {
		return GuestOrder{}, fmt.Errorf("find order link: %w", err)
	}
	var view GuestOrder
	err = s.db.WithTenantTx(ctx, link.TenantID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		name, err := q.GetOrderStore(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get order store: %w", err)
		}
		if link.Expired {
			return ErrLinkExpired
		}
		found, err := loadContent(ctx, q, link.OrderID)
		if err != nil {
			return err
		}
		checkout, err := store.LoadCheckout(ctx, q)
		if err != nil {
			return err
		}
		branding, err := store.LoadBranding(ctx, q)
		if err != nil {
			return err
		}
		view = GuestOrder{
			Number: found.Number, Status: found.Status, CreatedAt: found.CreatedAt, Lang: found.Lang, Method: found.Method,
			MaskedPhone: maskPhone(found.CustomerPhone), MaskedAddress: maskAddress(found.Address), Lines: found.Lines,
			Subtotal: found.Subtotal, Discount: found.Discount, Total: found.Total, Shipping: found.Shipping,
			StoreName: name, StorePhone: checkout.Phone, StoreID: link.TenantID, Branding: branding,
		}
		if found.Method == Pickup {
			view.PickupAddressRU, view.PickupAddressTG = checkout.PickupAddressRU, checkout.PickupAddressTG
		}
		return nil
	})
	if err != nil {
		return GuestOrder{}, err
	}
	return view, nil
}

// maskPhone оставляет последние 3 цифры: "+992 •• ••• •7 57". В базе телефон
// всегда вида +992 и 9 цифр.
func maskPhone(phone string) string {
	last := phone[len(phone)-3:]
	return "+992 •• ••• •" + last[:1] + " " + last[1:]
}

// maskAddress оставляет первые символы: не больше 5 и не больше половины адреса.
func maskAddress(address string) string {
	if address == "" {
		return ""
	}
	letters := []rune(address)
	return string(letters[:min(5, len(letters)/2)]) + "•••"
}
