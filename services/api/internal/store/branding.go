package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

// ErrInvalidColor - цвет записан не как #rrggbb.
var ErrInvalidColor = errors.New("store: invalid color")

// ErrInvalidSaleEnd - конец акции уже прошёл или дальше MaxSaleDays.
var ErrInvalidSaleEnd = errors.New("store: invalid sale end")

// MaxSaleDays - на сколько дней вперёд можно назначить конец акции.
const MaxSaleDays = 90

// Цвета магазина, который их не выбирал. Те же - в apps/web/lib/theme.ts.
const (
	defaultPrimary   = "#1e4fd8"
	defaultSecondary = "#ffffff"
)

// Тот же формат, что в ограничении store_branding_colors.
var colorPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Logo - логотип. Размеры - у самой большой версии (full).
type Logo struct {
	ID            pgtype.UUID
	Width, Height int32
}

// Banner - баннер на главной витрины. Размеры - у самой большой версии (full).
type Banner = Logo

// Branding - оформление витрины (ADR-010). Читаемость при любых цветах
// обеспечивает сама витрина.
type Branding struct {
	Primary   string // кнопки и ссылки
	Secondary string // шапка
	Logo      *Logo  // nil - показывается название
	// Banners - по порядку показа. Меняет пакет photos, UpdateBranding их не трогает.
	Banners []Banner
	// SaleEnds - конец акции, nil - акции нет. Прошедшая дата витрине не видна.
	SaleEnds *time.Time
}

// Storefront - то, что витрина показывает на каждой странице.
type Storefront struct {
	Checkout CheckoutSettings
	Branding Branding
}

// Storefront возвращает контакты и оформление магазина.
func (s *Service) Storefront(ctx context.Context, storeID pgtype.UUID) (Storefront, error) {
	var front Storefront
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		var err error
		if front.Checkout, err = LoadCheckout(ctx, q); err != nil {
			return err
		}
		front.Branding, err = LoadBranding(ctx, q)
		return err
	})
	return front, err
}

// SetSale назначает конец акции или, если ends - nil, убирает акцию. Право
// EditSettings проверяет вызывающий код.
func (s *Service) SetSale(ctx context.Context, userID, storeID pgtype.UUID, ends *time.Time) (Branding, error) {
	if ends != nil {
		now := time.Now()
		if !ends.After(now) || ends.After(now.AddDate(0, 0, MaxSaleDays)) {
			return Branding{}, ErrInvalidSaleEnd
		}
		// Секунды владелец не выбирает.
		rounded := ends.Truncate(time.Minute)
		ends = &rounded
	}
	var saved Branding
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		var err error
		_, saved, err = UpdateBranding(ctx, queries.New(tx), userID, storeID, func(b *Branding) { b.SaleEnds = ends })
		return err
	})
	if err != nil {
		return Branding{}, err
	}
	return saved, nil
}

// SaveColors меняет цвета от имени userID и возвращает оформление. Право
// EditSettings проверяет вызывающий код.
func (s *Service) SaveColors(ctx context.Context, userID, storeID pgtype.UUID, primary, secondary string) (Branding, error) {
	primary, secondary = strings.ToLower(primary), strings.ToLower(secondary)
	if !colorPattern.MatchString(primary) || !colorPattern.MatchString(secondary) {
		return Branding{}, ErrInvalidColor
	}
	var saved Branding
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		var err error
		_, saved, err = UpdateBranding(ctx, queries.New(tx), userID, storeID, func(b *Branding) {
			b.Primary, b.Secondary = primary, secondary
		})
		return err
	})
	return saved, err
}

// LoadBranding возвращает оформление в транзакции вызывающего кода.
func LoadBranding(ctx context.Context, q *queries.Queries) (Branding, error) {
	b := Branding{Primary: defaultPrimary, Secondary: defaultSecondary}
	row, err := q.GetBranding(ctx)
	switch {
	case errors.Is(err, pgx.ErrNoRows): // цвета и логотип не менялись
	case err != nil:
		return Branding{}, fmt.Errorf("get branding: %w", err)
	default:
		b.Primary, b.Secondary = row.PrimaryColor, row.SecondaryColor
		if row.LogoID.Valid {
			b.Logo = &Logo{ID: row.LogoID, Width: row.LogoWidth.Int32, Height: row.LogoHeight.Int32}
		}
		if row.SaleEndsAt.Valid {
			ends := row.SaleEndsAt.Time
			b.SaleEnds = &ends
		}
	}
	banners, err := q.ListBanners(ctx)
	if err != nil {
		return Branding{}, fmt.Errorf("list banners: %w", err)
	}
	for _, banner := range banners {
		b.Banners = append(b.Banners, Banner{ID: banner.ID, Width: banner.Width, Height: banner.Height})
	}
	return b, nil
}

// UpdateBranding меняет оформление в транзакции магазина, пишет изменения в
// аудит-лог и возвращает прежнее и новое.
func UpdateBranding(ctx context.Context, q *queries.Queries, userID, storeID pgtype.UUID, change func(*Branding)) (old, updated Branding, err error) {
	// Блокировка не даёт параллельному изменению потеряться и исказить прежние
	// значения в аудит-логе.
	if _, err := q.LockStoreName(ctx); errors.Is(err, pgx.ErrNoRows) {
		return old, updated, ErrNotFound
	} else if err != nil {
		return old, updated, fmt.Errorf("lock store: %w", err)
	}
	if old, err = LoadBranding(ctx, q); err != nil {
		return old, updated, err
	}
	updated = old
	change(&updated)
	changes, before := map[string]audit.Change{}, old.fields()
	for name, value := range updated.fields() {
		if before[name] != value {
			changes[name] = audit.Change{Old: before[name], New: value}
		}
	}
	if len(changes) == 0 {
		return old, updated, nil
	}
	params := queries.SaveBrandingParams{PrimaryColor: updated.Primary, SecondaryColor: updated.Secondary}
	if logo := updated.Logo; logo != nil {
		params.LogoID = logo.ID
		params.LogoWidth = pgtype.Int4{Int32: logo.Width, Valid: true}
		params.LogoHeight = pgtype.Int4{Int32: logo.Height, Valid: true}
	}
	if updated.SaleEnds != nil {
		params.SaleEndsAt = pgtype.Timestamptz{Time: *updated.SaleEnds, Valid: true}
	}
	if err := q.SaveBranding(ctx, params); err != nil {
		return old, updated, fmt.Errorf("save branding: %w", err)
	}
	return old, updated, audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.BrandingUpdate, ObjectID: storeID, Changes: changes})
}

// fields - содержимое для сравнения и аудит-лога.
func (b Branding) fields() map[string]any {
	var logo any // nil - логотипа нет
	if b.Logo != nil {
		logo = b.Logo.ID
	}
	var sale any // nil - акции нет
	if b.SaleEnds != nil {
		sale = b.SaleEnds.UTC().Format(time.RFC3339)
	}
	return map[string]any{"primary_color": b.Primary, "secondary_color": b.Secondary, "logo": logo, "sale_ends_at": sale}
}
