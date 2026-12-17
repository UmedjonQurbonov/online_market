package photos

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// LogoKey - ключ файла логотипа. У нового логотипа новый ID: адрес файла не
// меняется вместе с содержимым.
func LogoKey(storeID, logoID pgtype.UUID, size images.Size) string {
	return fmt.Sprintf("stores/%s/logo/%s/%s", storeID, logoID, size.File())
}

// LogoURLs - адреса всех размеров логотипа для браузера.
func (s *Service) LogoURLs(storeID, logoID pgtype.UUID) map[string]string {
	return s.urls(func(size images.Size) string { return LogoKey(storeID, logoID, size) })
}

// SetLogo обрабатывает файл так же, как фотографию товара, и заменяет им
// логотип. Право EditSettings проверяет вызывающий код.
func (s *Service) SetLogo(ctx context.Context, userID, storeID pgtype.UUID, data []byte) (store.Branding, error) {
	variants, err := s.processor.Process(ctx, data)
	if err != nil {
		return store.Branding{}, err
	}
	full := variants[len(variants)-1]
	logo := &store.Logo{ID: newID(), Width: int32(full.Width), Height: int32(full.Height)}
	cleanup, err := s.write(ctx, storeID, variants, func(size images.Size) string { return LogoKey(storeID, logo.ID, size) })
	if err != nil {
		return store.Branding{}, err
	}
	updated, err := s.replaceLogo(ctx, userID, storeID, logo)
	if err != nil {
		cleanup()
	}
	return updated, err
}

// DeleteLogo убирает логотип. Если его нет, ничего не меняет.
func (s *Service) DeleteLogo(ctx context.Context, userID, storeID pgtype.UUID) error {
	_, err := s.replaceLogo(ctx, userID, storeID, nil)
	return err
}

// replaceLogo записывает логотип в базу и после фиксации транзакции удаляет
// файлы прежнего.
func (s *Service) replaceLogo(ctx context.Context, userID, storeID pgtype.UUID, logo *store.Logo) (store.Branding, error) {
	var old, updated store.Branding
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		var err error
		old, updated, err = store.UpdateBranding(ctx, queries.New(tx), userID, storeID, func(b *store.Branding) { b.Logo = logo })
		return err
	})
	if err != nil {
		return store.Branding{}, err
	}
	if old.Logo != nil {
		s.removeFiles(context.WithoutCancel(ctx), storeID, keys(func(size images.Size) string { return LogoKey(storeID, old.Logo.ID, size) }))
	}
	return updated, nil
}
