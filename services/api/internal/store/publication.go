package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

// ErrNotReady - магазину не хватает чего-то из Requirement.
var ErrNotReady = errors.New("store: not ready to be published")

// Requirement - то, без чего магазин нельзя открыть покупателям (ADR-010).
type Requirement string

const (
	NeedsPhone   Requirement = "phone"
	NeedsMethod  Requirement = "method" // самовывоз или доставка
	NeedsProduct Requirement = "product"
)

// Missing возвращает, чего не хватает для публикации.
func (s *Service) Missing(ctx context.Context, storeID pgtype.UUID) ([]Requirement, error) {
	var needs []Requirement
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		var err error
		needs, err = missing(ctx, queries.New(tx))
		return err
	})
	return needs, err
}

func missing(ctx context.Context, q *queries.Queries) ([]Requirement, error) {
	checkout, err := LoadCheckout(ctx, q)
	if err != nil {
		return nil, err
	}
	hasProducts, err := q.HasActiveProducts(ctx)
	if err != nil {
		return nil, fmt.Errorf("find active products: %w", err)
	}
	needs := []Requirement{}
	if checkout.Phone == "" {
		needs = append(needs, NeedsPhone)
	}
	if !checkout.PickupEnabled && !checkout.DeliveryEnabled {
		needs = append(needs, NeedsMethod)
	}
	if !hasProducts {
		needs = append(needs, NeedsProduct)
	}
	return needs, nil
}

// SetPublished открывает магазин покупателям или закрывает его от имени userID.
// Закрыть можно всегда. Право EditSettings проверяет вызывающий код.
func (s *Service) SetPublished(ctx context.Context, userID, storeID pgtype.UUID, published bool) error {
	return s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		old, err := q.LockPublication(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock store: %w", err)
		}
		if old == published {
			return nil
		}
		action := audit.StoreUnpublish
		if published {
			action = audit.StorePublish
			needs, err := missing(ctx, q)
			if err != nil {
				return err
			}
			if len(needs) > 0 {
				return ErrNotReady
			}
		}
		if err := q.SetPublished(ctx, published); err != nil {
			return fmt.Errorf("set published: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: action, ObjectID: storeID})
	})
}

// CreatePreview возвращает токен, который час открывает неопубликованный
// магазин. Право EditSettings проверяет вызывающий код.
func (s *Service) CreatePreview(ctx context.Context, storeID pgtype.UUID) (string, error) {
	raw := make([]byte, sha256.Size)
	rand.Read(raw) // не возвращает ошибку: при сбое программа завершается
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := q.DeleteExpiredPreviews(ctx); err != nil {
			return fmt.Errorf("delete expired previews: %w", err)
		}
		if err := q.CreatePreview(ctx, hash[:]); err != nil {
			return fmt.Errorf("create preview: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return token, nil
}
