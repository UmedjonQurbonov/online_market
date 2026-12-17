// Package database - единственная точка доступа API к PostgreSQL.
package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

// DB скрывает пул соединений, чтобы запрос к данным магазина нельзя было
// выполнить в обход WithTenantTx. Запросы без контекста магазина - это
// отдельные методы DB, их список намеренно короткий (ADR-002).
type DB struct {
	pool *pgxpool.Pool
}

// Open создаёт пул соединений. Соединения устанавливаются при первом запросе,
// поэтому недоступность базы не мешает запуску и видна в GET /health.
func Open(ctx context.Context, url string) (*DB, error) {
	if url == "" {
		return nil, errors.New("DATABASE_URL is not set (copy .env.example to .env)")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return &DB{pool: pool}, nil
}

// Close закрывает все соединения.
func (db *DB) Close() { db.pool.Close() }

// Ping проверяет, что база отвечает.
func (db *DB) Ping(ctx context.Context) error { return db.pool.Ping(ctx) }

// WithTenantTx выполняет fn в транзакции, которой через RLS доступны только
// данные магазина tenantID. Транзакция фиксируется, если fn вернула nil,
// иначе откатывается. Права пользователя на магазин проверяет вызывающий код.
func (db *DB) WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error {
	return db.withContextTx(ctx, "app.tenant_id", tenantID, fn)
}

// WithUserTx выполняет fn в транзакции, которой через RLS доступны для чтения
// членство пользователя userID и его магазины. Данные магазинов в ней не видны,
// контексты пользователя и магазина не смешиваются.
func (db *DB) WithUserTx(ctx context.Context, userID pgtype.UUID, fn func(q *queries.Queries) error) error {
	return db.withContextTx(ctx, "app.user_id", userID, func(tx pgx.Tx) error {
		return fn(queries.New(tx))
	})
}

// WithNewStoreTx выполняет fn для ещё не созданного магазина с новым ID. Только
// здесь установлены оба контекста: владельца и магазина, в котором нет данных.
func (db *DB) WithNewStoreTx(ctx context.Context, userID pgtype.UUID, fn func(q *queries.Queries, storeID pgtype.UUID) error) error {
	return db.withContextTx(ctx, "app.user_id", userID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		storeID, err := q.NewStoreID(ctx)
		if err != nil {
			return fmt.Errorf("new store id: %w", err)
		}
		if err := setContext(ctx, tx, "app.tenant_id", storeID); err != nil {
			return err
		}
		return fn(q, storeID)
	})
}

func (db *DB) withContextTx(ctx context.Context, setting string, id pgtype.UUID, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := setContext(ctx, tx, setting, id); err != nil {
			return err
		}
		return fn(tx)
	})
}

func setContext(ctx context.Context, tx pgx.Tx, setting string, id pgtype.UUID) error {
	if !id.Valid {
		return fmt.Errorf("%s is required", setting)
	}
	// true: значение действует до конца транзакции и не остаётся в пуле.
	if _, err := tx.Exec(ctx, "SELECT set_config($1, $2, true)", setting, id.String()); err != nil {
		return fmt.Errorf("set %s: %w", setting, err)
	}
	return nil
}

// GetPublicStoreBySlug ищет опубликованный магазин до установки контекста.
func (db *DB) GetPublicStoreBySlug(ctx context.Context, slug string) (queries.GetPublicStoreBySlugRow, error) {
	return queries.New(db.pool).GetPublicStoreBySlug(ctx, slug)
}

// FindPreviewStore ищет неопубликованный магазин по SHA-256 токена предпросмотра.
// Возвращает pgx.ErrNoRows, если токен не действует или он от другого магазина.
func (db *DB) FindPreviewStore(ctx context.Context, slug string, tokenHash [sha256.Size]byte) (found queries.GetPublicStoreBySlugRow, err error) {
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.preview_token_hash', $1, true)", hex.EncodeToString(tokenHash[:])); err != nil {
			return fmt.Errorf("set preview token: %w", err)
		}
		q := queries.New(tx)
		tenantID, err := q.GetPreviewTenant(ctx)
		if err != nil {
			return err
		}
		if err := setContext(ctx, tx, "app.tenant_id", tenantID); err != nil {
			return err
		}
		row, err := q.GetPreviewStore(ctx, slug)
		found = queries.GetPublicStoreBySlugRow(row)
		return err
	})
	return found, err
}

// FindOrderLink ищет заказ по SHA-256 токена страницы статуса до установки
// контекста магазина. Возвращает pgx.ErrNoRows, если такой ссылки нет. Заказ
// вызывающий код читает в WithTenantTx.
func (db *DB) FindOrderLink(ctx context.Context, tokenHash [sha256.Size]byte) (link queries.GetOrderLinkRow, err error) {
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.order_token_hash', $1, true)", hex.EncodeToString(tokenHash[:])); err != nil {
			return fmt.Errorf("set order token: %w", err)
		}
		link, err = queries.New(tx).GetOrderLink(ctx)
		return err
	})
	return link, err
}

// FindTelegramToken ищет магазин по SHA-256 токена подключения Telegram до
// установки контекста. Возвращает pgx.ErrNoRows, если токен не действует. Гасит
// токен вызывающий код в WithTenantTx.
func (db *DB) FindTelegramToken(ctx context.Context, tokenHash [sha256.Size]byte) (storeID pgtype.UUID, err error) {
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.telegram_token_hash', $1, true)", hex.EncodeToString(tokenHash[:])); err != nil {
			return fmt.Errorf("set telegram token: %w", err)
		}
		storeID, err = queries.New(tx).GetTelegramToken(ctx)
		return err
	})
	return storeID, err
}

// WithPlatformTx выполняет fn в транзакции без контекста магазина. Она для
// общих таблиц платформы: данные магазинов RLS в ней не показывает.
func (db *DB) WithPlatformTx(ctx context.Context, fn func(q *queries.Queries) error) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		return fn(queries.New(tx))
	})
}

// WithWorkerTx выполняет fn в транзакции фонового обработчика. Она только читает
// очередь событий и список всех магазинов, данные магазинов в ней не видны: их
// обработчик читает и меняет в WithTenantTx (ADR-012).
func (db *DB) WithWorkerTx(ctx context.Context, fn func(q *queries.Queries) error) error {
	return pgx.BeginTxFunc(ctx, db.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.worker', 'on', true)"); err != nil {
			return fmt.Errorf("set app.worker: %w", err)
		}
		return fn(queries.New(tx))
	})
}

// UseOTP учитывает попытку и гасит верный код. Возвращает pgx.ErrNoRows, если
// действующего кода нет.
func (db *DB) UseOTP(ctx context.Context, phone string, codeHMAC []byte, maxAttempts int32) (bool, error) {
	return queries.New(db.pool).UseOTP(ctx, queries.UseOTPParams{
		Phone:       phone,
		CodeHmac:    codeHMAC,
		MaxAttempts: maxAttempts,
	})
}
