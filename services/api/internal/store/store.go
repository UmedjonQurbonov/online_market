// Package store управляет магазинами от имени их сотрудников.
package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const (
	maxNameLength = 100
	minSlugLength = 3
	maxSlugLength = 40

	// MaxOwned - сколько магазинов может создать один человек. Иначе он занял
	// бы сколько угодно адресов.
	MaxOwned = 3
)

// StatusActive - магазин работает. В остальных состояниях его нельзя менять.
const StatusActive = "active"

var (
	// ErrNotFound - магазина нет, он удалён или пользователь в нём не состоит.
	ErrNotFound = errors.New("store: not found")
	// ErrInvalidName - пустое, слишком длинное или содержит управляющие символы.
	ErrInvalidName = errors.New("store: invalid name")
	// ErrInvalidSlug - адрес не подходит по формату.
	ErrInvalidSlug = errors.New("store: invalid slug")
	// ErrSlugTaken - адрес занят или зарезервирован платформой.
	ErrSlugTaken = errors.New("store: slug is taken")
	// ErrLimitReached - у пользователя уже MaxOwned магазинов.
	ErrLimitReached = errors.New("store: limit reached")
)

// Store - магазин глазами сотрудника.
type Store struct {
	ID        pgtype.UUID
	Slug      string
	Name      string
	Status    string
	Published bool
	Role      Role
}

// Database открывает транзакции от имени пользователя или магазина.
type Database interface {
	WithUserTx(ctx context.Context, userID pgtype.UUID, fn func(q *queries.Queries) error) error
	WithNewStoreTx(ctx context.Context, userID pgtype.UUID, fn func(q *queries.Queries, storeID pgtype.UUID) error) error
	WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error
}

// Service работает с магазинами.
type Service struct{ db Database }

// NewService создаёт сервис.
func NewService(db Database) *Service { return &Service{db: db} }

// List возвращает магазины, в которых состоит пользователь.
func (s *Service) List(ctx context.Context, userID pgtype.UUID) ([]Store, error) {
	var stores []Store
	err := s.db.WithUserTx(ctx, userID, func(q *queries.Queries) error {
		rows, err := q.ListMyStores(ctx)
		for _, row := range rows {
			stores = append(stores, fromRow(queries.GetMyStoreRow(row)))
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list stores: %w", err)
	}
	return stores, nil
}

// Get возвращает магазин и роль пользователя в нём или ErrNotFound.
func (s *Service) Get(ctx context.Context, userID, storeID pgtype.UUID) (Store, error) {
	var found Store
	err := s.db.WithUserTx(ctx, userID, func(q *queries.Queries) error {
		row, err := q.GetMyStore(ctx, storeID)
		found = fromRow(row)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Store{}, ErrNotFound
	}
	if err != nil {
		return Store{}, fmt.Errorf("get store: %w", err)
	}
	return found, nil
}

// Create создаёт неопубликованный магазин, владельцем становится userID.
func (s *Service) Create(ctx context.Context, userID pgtype.UUID, slug, name string) (Store, error) {
	name, err := CleanName(name)
	if err != nil {
		return Store{}, err
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if !ValidSlug(slug) {
		return Store{}, ErrInvalidSlug
	}
	created := Store{Slug: slug, Name: name, Status: StatusActive, Role: Owner}
	err = s.db.WithNewStoreTx(ctx, userID, func(q *queries.Queries, storeID pgtype.UUID) error {
		if err := q.LockStoreCreation(ctx); err != nil {
			return fmt.Errorf("lock store creation: %w", err)
		}
		owned, err := q.CountOwnedStores(ctx)
		if err != nil {
			return fmt.Errorf("count stores: %w", err)
		}
		if owned >= MaxOwned {
			return ErrLimitReached
		}
		if err := q.CreateStore(ctx, queries.CreateStoreParams{Slug: slug, Name: name}); err != nil {
			if slugTaken(err) {
				return ErrSlugTaken
			}
			return fmt.Errorf("create store: %w", err)
		}
		if err := q.CreateOwner(ctx); err != nil {
			return fmt.Errorf("create owner: %w", err)
		}
		created.ID = storeID
		return audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.StoreCreate, ObjectID: storeID,
			Changes: map[string]audit.Change{"slug": {New: slug}, "name": {New: name}},
		})
	})
	if err != nil {
		return Store{}, err
	}
	return created, nil
}

// slugTaken узнаёт отказ по ограничениям таблицы stores: проверка в коде
// пропустила бы два одновременных запроса с одним адресом.
func slugTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) &&
		(pgErr.ConstraintName == "stores_slug_key" || pgErr.ConstraintName == "stores_slug_reserved")
}

// Тот же формат, что в ограничении stores_slug_format.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidSlug проверяет формат адреса магазина, но не то, свободен ли он.
func ValidSlug(slug string) bool {
	return len(slug) >= minSlugLength && len(slug) <= maxSlugLength && slugPattern.MatchString(slug)
}

// Rename меняет название от имени userID и возвращает его в сохранённом виде.
// Право EditSettings проверяет вызывающий код.
func (s *Service) Rename(ctx context.Context, userID, storeID pgtype.UUID, name string) (string, error) {
	name, err := CleanName(name)
	if err != nil {
		return "", err
	}
	err = s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		old, err := q.LockStoreName(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil || old == name {
			return err
		}
		if err := q.RenameStore(ctx, name); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.StoreUpdate, ObjectID: storeID,
			Changes: map[string]audit.Change{"name": {Old: old, New: name}},
		})
	})
	if err != nil {
		return "", fmt.Errorf("rename store: %w", err)
	}
	return name, nil
}

// CleanName убирает пробелы по краям и проверяет название: от 1 до 100 символов
// без управляющих. Иначе возвращает ErrInvalidName.
func CleanName(name string) (string, error) { return CleanLine(name, maxNameLength) }

// CleanLine - то же, но не больше maxLength символов.
func CleanLine(text string, maxLength int) (string, error) {
	text = strings.TrimSpace(text)
	// encoding/json заменяет байты не в UTF-8 на RuneError, то есть текст уже испорчен.
	if text == "" || strings.ContainsRune(text, utf8.RuneError) || utf8.RuneCountInString(text) > maxLength ||
		strings.ContainsFunc(text, unicode.IsControl) {
		return "", ErrInvalidName
	}
	return text, nil
}

func fromRow(row queries.GetMyStoreRow) Store {
	return Store{
		ID: row.ID, Slug: row.Slug, Name: row.Name, Status: row.Status,
		Published: row.Published, Role: Role(row.Role),
	}
}
