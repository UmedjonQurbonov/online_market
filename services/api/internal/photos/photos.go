// Package photos ведёт фотографии товаров и логотип магазина (ADR-008): проверка и обработка
// файла, запись в FileStorage, порядок в базе. Права сотрудника проверяет
// вызывающий код.
package photos

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/files"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/outbox"
)

// MaxPerProduct - наибольшее число фотографий у товара.
const MaxPerProduct = 10

var (
	// ErrNotFound - такого товара или фотографии в магазине нет.
	ErrNotFound = errors.New("photos: not found")
	// ErrLimit - у товара уже MaxPerProduct фотографий.
	ErrLimit = errors.New("photos: too many images")
)

// Image - фотография товара. Размеры - у самой большой версии (full).
type Image struct {
	ID            pgtype.UUID
	Width, Height int32
}

// Database - транзакция в контексте магазина.
type Database interface {
	WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error
}

// Service - фотографии товаров.
type Service struct {
	db        Database
	storage   files.Storage
	processor *images.Processor
}

// NewService создаёт сервис.
func NewService(db Database, storage files.Storage, processor *images.Processor) *Service {
	return &Service{db: db, storage: storage, processor: processor}
}

// Key - ключ файла одного размера. ID берутся только из базы магазина, поэтому
// магазин не может сослаться на чужой файл.
func Key(storeID, productID, imageID pgtype.UUID, size images.Size) string {
	return fmt.Sprintf("stores/%s/products/%s/%s/%s", storeID, productID, imageID, size.File())
}

// URLs - адреса всех размеров фотографии для браузера.
func (s *Service) URLs(storeID, productID, imageID pgtype.UUID) map[string]string {
	return s.urls(func(size images.Size) string { return Key(storeID, productID, imageID, size) })
}

func (s *Service) urls(key func(size images.Size) string) map[string]string {
	urls := make(map[string]string, len(images.Sizes))
	for _, size := range images.Sizes {
		urls[size.Name] = s.storage.URL(key(size))
	}
	return urls
}

// Add проверяет и обрабатывает файл, записывает его размеры в хранилище и
// добавляет фотографию последней. Ошибки файла - images.ErrInvalid и
// images.ErrTooLarge.
func (s *Service) Add(ctx context.Context, userID, storeID, productID pgtype.UUID, data []byte) (Image, error) {
	// Сначала дешёвые проверки, чтобы не обрабатывать фото зря. Под блокировкой
	// они повторяются: тем временем могли добавить другое фото.
	if err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		_, err := checkRoom(ctx, queries.New(tx), productID, false)
		return err
	}); err != nil {
		return Image{}, err
	}

	// Обработка - вне транзакции: она занимает около секунды.
	variants, err := s.processor.Process(ctx, data)
	if err != nil {
		return Image{}, err
	}
	image := Image{ID: newID(), Width: int32(variants[len(variants)-1].Width), Height: int32(variants[len(variants)-1].Height)}
	cleanup, err := s.write(ctx, storeID, variants, func(size images.Size) string { return Key(storeID, productID, image.ID, size) })
	if err != nil {
		return Image{}, err
	}

	err = s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		last, err := checkRoom(ctx, q, productID, true)
		if err != nil {
			return err
		}
		if err := q.CreateImage(ctx, queries.CreateImageParams{
			ID: image.ID, ProductID: productID, Position: last + 1, Width: image.Width, Height: image.Height,
		}); err != nil {
			return fmt.Errorf("create image: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.ImageAdd, ObjectID: productID,
			Changes: map[string]audit.Change{"image": {New: image.ID}},
		})
	})
	if err != nil {
		cleanup()
		return Image{}, err
	}
	return image, nil
}

// write записывает все размеры в хранилище. cleanup удаляет их, если строка в
// базе не появилась: эти файлы никто не видит.
func (s *Service) write(ctx context.Context, storeID pgtype.UUID, variants []images.Variant, key func(size images.Size) string) (cleanup func(), err error) {
	written := make([]string, 0, len(variants))
	cleanup = func() { s.removeFiles(context.WithoutCancel(ctx), storeID, written) }
	for _, v := range variants {
		k := key(v.Size)
		if err := s.storage.Put(ctx, k, bytes.NewReader(v.Data), v.Size.ContentType()); err != nil {
			cleanup()
			return nil, fmt.Errorf("put %s: %w", v.Size.Name, err)
		}
		written = append(written, k)
	}
	return cleanup, nil
}

// checkRoom проверяет, что товар есть и у него меньше MaxPerProduct фото, и
// возвращает последнюю позицию. lock - заблокировать товар до конца транзакции.
func checkRoom(ctx context.Context, q *queries.Queries, productID pgtype.UUID, lock bool) (int32, error) {
	if lock {
		if _, err := q.LockProductForImages(ctx, productID); errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		} else if err != nil {
			return 0, fmt.Errorf("lock product: %w", err)
		}
	} else if _, err := q.GetProduct(ctx, productID); errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	} else if err != nil {
		return 0, fmt.Errorf("get product: %w", err)
	}
	state, err := q.ProductImagesState(ctx, productID)
	if err != nil {
		return 0, fmt.Errorf("images state: %w", err)
	}
	if state.Count >= MaxPerProduct {
		return 0, ErrLimit
	}
	return state.LastPosition, nil
}

// Delete удаляет фотографию. Файлы удаляются после фиксации транзакции.
func (s *Service) Delete(ctx context.Context, userID, storeID, productID, imageID pgtype.UUID) error {
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if _, err := q.LockProductForImages(ctx, productID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return fmt.Errorf("lock product: %w", err)
		}
		n, err := q.DeleteImage(ctx, queries.DeleteImageParams{ProductID: productID, ID: imageID})
		if err != nil {
			return fmt.Errorf("delete image: %w", err)
		}
		if n == 0 {
			return ErrNotFound
		}
		return audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.ImageDelete, ObjectID: productID,
			Changes: map[string]audit.Change{"image": {Old: imageID, New: nil}},
		})
	})
	if err != nil {
		return err
	}
	s.RemoveFiles(context.WithoutCancel(ctx), storeID, productID, []pgtype.UUID{imageID})
	return nil
}

// MakeMain ставит фотографию первой и возвращает новый порядок.
func (s *Service) MakeMain(ctx context.Context, storeID, productID, imageID pgtype.UUID) ([]Image, error) {
	var list []Image
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if _, err := q.LockProductForImages(ctx, productID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return fmt.Errorf("lock product: %w", err)
		}
		exists, err := q.ImageExists(ctx, queries.ImageExistsParams{ProductID: productID, ID: imageID})
		if err != nil {
			return fmt.Errorf("image exists: %w", err)
		}
		if !exists {
			return ErrNotFound
		}
		if _, err := q.MakeImageMain(ctx, queries.MakeImageMainParams{ProductID: productID, ID: imageID}); err != nil {
			return fmt.Errorf("make main: %w", err)
		}
		list, err = List(ctx, q, productID)
		return err
	})
	return list, err
}

// List - фотографии товара по порядку, первая - главная. Вызывается в
// транзакции магазина.
func List(ctx context.Context, q *queries.Queries, productID pgtype.UUID) ([]Image, error) {
	rows, err := q.ListImages(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	list := make([]Image, len(rows))
	for i, row := range rows {
		list[i] = Image{ID: row.ID, Width: row.Width, Height: row.Height}
	}
	return list, nil
}

// RemoveFiles удаляет файлы фотографий, строк которых уже нет в базе.
// Ссылок на эти файлы нет, их никто не увидит.
func (s *Service) RemoveFiles(ctx context.Context, storeID, productID pgtype.UUID, imageIDs []pgtype.UUID) {
	for _, id := range imageIDs {
		s.removeFiles(ctx, storeID, keys(func(size images.Size) string { return Key(storeID, productID, id, size) }))
	}
}

// keys - ключи файлов всех размеров.
func keys(key func(size images.Size) string) []string {
	list := make([]string, len(images.Sizes))
	for i, size := range images.Sizes {
		list[i] = key(size)
	}
	return list
}

// removeFiles удаляет файлы. Если хранилище недоступно, оставляет событие:
// обработчик повторит удаление позже.
func (s *Service) removeFiles(ctx context.Context, storeID pgtype.UUID, keys []string) {
	left, failure := s.deleteKeys(ctx, keys)
	if failure == nil {
		return
	}
	slog.Warn("image files will be deleted later", "files", len(left), "error", failure)
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		return outbox.Add(ctx, queries.New(tx), FilesDelete, filesPayload{Keys: left})
	})
	if err != nil {
		slog.Error("delete image files", "keys", left, "error", err)
	}
}

// deleteKeys удаляет файлы и возвращает те, которые удалить не удалось.
func (s *Service) deleteKeys(ctx context.Context, keys []string) (left []string, failure error) {
	for _, key := range keys {
		if err := s.storage.Delete(ctx, key); err != nil {
			left, failure = append(left, key), err
		}
	}
	return left, failure
}

// FilesDelete - событие: файлы остались в хранилище, хотя строки в базе уже нет.
const FilesDelete outbox.Kind = "files.delete"

type filesPayload struct {
	Keys []string `json:"keys"`
}

// HandleFilesDelete повторяет удаление. Уже удалённый файл - не ошибка.
func (s *Service) HandleFilesDelete(ctx context.Context, event outbox.Event) (outbox.Finish, error) {
	var payload filesPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return nil, fmt.Errorf("decode payload: %w", err)
	}
	_, err := s.deleteKeys(ctx, payload.Keys)
	return nil, err
}

// newID - случайный UUID версии 4: адрес фото черновика нельзя подобрать.
func newID() pgtype.UUID {
	var id pgtype.UUID
	rand.Read(id.Bytes[:]) // не возвращает ошибку: при сбое программа завершается
	id.Bytes[6] = id.Bytes[6]&0x0F | 0x40
	id.Bytes[8] = id.Bytes[8]&0x3F | 0x80
	id.Valid = true
	return id
}
