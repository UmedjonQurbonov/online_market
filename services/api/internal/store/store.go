// Package store управляет магазинами от имени их сотрудников.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const maxNameLength = 100

// StatusActive - магазин работает. В остальных состояниях его нельзя менять.
const StatusActive = "active"

var (
	// ErrNotFound - магазина нет, он удалён или пользователь в нём не состоит.
	ErrNotFound = errors.New("store: not found")
	// ErrInvalidName - пустое, слишком длинное или содержит управляющие символы.
	ErrInvalidName = errors.New("store: invalid name")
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

// Rename меняет название и возвращает его в сохранённом виде. Право
// EditSettings проверяет вызывающий код.
//
// TODO(stage-3): запись в аудит-лог.
func (s *Service) Rename(ctx context.Context, storeID pgtype.UUID, name string) (string, error) {
	name = strings.TrimSpace(name)
	// encoding/json заменяет байты не в UTF-8 на RuneError, то есть текст уже испорчен.
	if name == "" || strings.ContainsRune(name, utf8.RuneError) || utf8.RuneCountInString(name) > maxNameLength ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrInvalidName
	}
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		changed, err := queries.New(tx).RenameStore(ctx, name)
		if err == nil && changed != 1 {
			err = ErrNotFound
		}
		return err
	})
	if err != nil {
		return "", fmt.Errorf("rename store: %w", err)
	}
	return name, nil
}

func fromRow(row queries.GetMyStoreRow) Store {
	return Store{
		ID: row.ID, Slug: row.Slug, Name: row.Name, Status: row.Status,
		Published: row.Published, Role: Role(row.Role),
	}
}
