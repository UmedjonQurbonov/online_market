package photos

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// MaxBanners - наибольшее число баннеров на главной.
const MaxBanners = 3

// BannerKey - ключ файла баннера.
func BannerKey(storeID, bannerID pgtype.UUID, size images.Size) string {
	return fmt.Sprintf("stores/%s/banners/%s/%s", storeID, bannerID, size.File())
}

// BannerURLs - адреса всех размеров баннера для браузера.
func (s *Service) BannerURLs(storeID, bannerID pgtype.UUID) map[string]string {
	return s.urls(func(size images.Size) string { return BannerKey(storeID, bannerID, size) })
}

// AddBanner обрабатывает файл и добавляет баннер последним. ErrLimit - баннеров
// уже MaxBanners. Право EditSettings проверяет вызывающий код.
func (s *Service) AddBanner(ctx context.Context, userID, storeID pgtype.UUID, data []byte) (store.Branding, error) {
	// Дешёвая проверка до обработки файла. Под блокировкой она повторяется.
	if err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		_, err := bannerRoom(ctx, queries.New(tx))
		return err
	}); err != nil {
		return store.Branding{}, err
	}
	variants, err := s.processor.Process(ctx, data)
	if err != nil {
		return store.Branding{}, err
	}
	full := variants[len(variants)-1]
	banner := store.Banner{ID: newID(), Width: int32(full.Width), Height: int32(full.Height)}
	cleanup, err := s.write(ctx, storeID, variants, func(size images.Size) string { return BannerKey(storeID, banner.ID, size) })
	if err != nil {
		return store.Branding{}, err
	}
	var updated store.Branding
	err = s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := q.LockBanners(ctx); err != nil {
			return fmt.Errorf("lock banners: %w", err)
		}
		last, err := bannerRoom(ctx, q)
		if err != nil {
			return err
		}
		if err := q.CreateBanner(ctx, queries.CreateBannerParams{
			ID: banner.ID, Position: last + 1, Width: banner.Width, Height: banner.Height,
		}); err != nil {
			return fmt.Errorf("create banner: %w", err)
		}
		if err := audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.BrandingUpdate, ObjectID: storeID,
			Changes: map[string]audit.Change{"banner": {New: banner.ID}},
		}); err != nil {
			return err
		}
		updated, err = store.LoadBranding(ctx, q)
		return err
	})
	if err != nil {
		cleanup()
		return store.Branding{}, err
	}
	return updated, nil
}

// bannerRoom проверяет, что баннеров меньше MaxBanners, и возвращает последнюю позицию.
func bannerRoom(ctx context.Context, q *queries.Queries) (int32, error) {
	list, err := q.ListBanners(ctx)
	if err != nil {
		return 0, fmt.Errorf("list banners: %w", err)
	}
	if len(list) >= MaxBanners {
		return 0, ErrLimit
	}
	if len(list) == 0 {
		return 0, nil
	}
	return list[len(list)-1].Position, nil
}

// DeleteBanner убирает баннер. Файлы удаляются после фиксации транзакции.
func (s *Service) DeleteBanner(ctx context.Context, userID, storeID, bannerID pgtype.UUID) (store.Branding, error) {
	var updated store.Branding
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := q.LockBanners(ctx); err != nil {
			return fmt.Errorf("lock banners: %w", err)
		}
		n, err := q.DeleteBanner(ctx, bannerID)
		if err != nil {
			return fmt.Errorf("delete banner: %w", err)
		}
		if n == 0 {
			return ErrNotFound
		}
		if err := audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.BrandingUpdate, ObjectID: storeID,
			Changes: map[string]audit.Change{"banner": {Old: bannerID, New: nil}},
		}); err != nil {
			return err
		}
		updated, err = store.LoadBranding(ctx, q)
		return err
	})
	if err != nil {
		return store.Branding{}, err
	}
	s.removeFiles(context.WithoutCancel(ctx), storeID, keys(func(size images.Size) string { return BannerKey(storeID, bannerID, size) }))
	return updated, nil
}

// CategoryKey - ключ файла фото категории. У нового фото новый ID.
func CategoryKey(storeID, imageID pgtype.UUID, size images.Size) string {
	return fmt.Sprintf("stores/%s/categories/%s/%s", storeID, imageID, size.File())
}

// CategoryURLs - адреса всех размеров фото категории для браузера.
func (s *Service) CategoryURLs(storeID, imageID pgtype.UUID) map[string]string {
	return s.urls(func(size images.Size) string { return CategoryKey(storeID, imageID, size) })
}

// RemoveCategoryFiles удаляет файлы фото удалённой категории (catalog.ImageFiles).
func (s *Service) RemoveCategoryFiles(ctx context.Context, storeID, imageID pgtype.UUID) {
	s.removeFiles(ctx, storeID, keys(func(size images.Size) string { return CategoryKey(storeID, imageID, size) }))
}

// SetCategoryImage заменяет фото категории. Право EditCatalog проверяет
// вызывающий код.
func (s *Service) SetCategoryImage(ctx context.Context, userID, storeID, categoryID pgtype.UUID, data []byte) (Image, error) {
	variants, err := s.processor.Process(ctx, data)
	if err != nil {
		return Image{}, err
	}
	full := variants[len(variants)-1]
	image := &Image{ID: newID(), Width: int32(full.Width), Height: int32(full.Height)}
	cleanup, err := s.write(ctx, storeID, variants, func(size images.Size) string { return CategoryKey(storeID, image.ID, size) })
	if err != nil {
		return Image{}, err
	}
	if err := s.replaceCategoryImage(ctx, userID, storeID, categoryID, image); err != nil {
		cleanup()
		return Image{}, err
	}
	return *image, nil
}

// DeleteCategoryImage убирает фото категории. Если его нет, ничего не меняет.
func (s *Service) DeleteCategoryImage(ctx context.Context, userID, storeID, categoryID pgtype.UUID) error {
	return s.replaceCategoryImage(ctx, userID, storeID, categoryID, nil)
}

func (s *Service) replaceCategoryImage(ctx context.Context, userID, storeID, categoryID pgtype.UUID, image *Image) error {
	var old pgtype.UUID
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		// Та же блокировка, что у изменений каталога: категорию не удалят посреди записи.
		if err := q.LockCategories(ctx); err != nil {
			return fmt.Errorf("lock categories: %w", err)
		}
		list, err := q.ListCategories(ctx)
		if err != nil {
			return fmt.Errorf("list categories: %w", err)
		}
		found := false
		for _, c := range list {
			if c.ID == categoryID {
				found, old = true, c.ImageID
			}
		}
		if !found {
			return ErrNotFound
		}
		params := queries.SetCategoryImageParams{ID: categoryID}
		var next any // nil - фото нет
		if image != nil {
			params.ImageID = image.ID
			params.ImageWidth = pgtype.Int4{Int32: image.Width, Valid: true}
			params.ImageHeight = pgtype.Int4{Int32: image.Height, Valid: true}
			next = image.ID
		}
		if !old.Valid && image == nil {
			return nil
		}
		if err := q.SetCategoryImage(ctx, params); err != nil {
			return fmt.Errorf("set category image: %w", err)
		}
		var previous any
		if old.Valid {
			previous = old
		}
		return audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.CategoryUpdate, ObjectID: categoryID,
			Changes: map[string]audit.Change{"image": {Old: previous, New: next}},
		})
	})
	if err != nil {
		return err
	}
	if old.Valid {
		s.RemoveCategoryFiles(context.WithoutCancel(ctx), storeID, old)
	}
	return nil
}
