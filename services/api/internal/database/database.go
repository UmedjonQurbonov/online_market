// Package database - единственная точка доступа API к PostgreSQL.
package database

import (
	"context"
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
	if !tenantID.Valid {
		return errors.New("tenant id is required")
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// true: значение действует до конца транзакции и не остаётся в пуле.
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
			return fmt.Errorf("set tenant context: %w", err)
		}
		return fn(tx)
	})
}

// GetPublicStoreBySlug ищет опубликованный магазин до установки контекста.
func (db *DB) GetPublicStoreBySlug(ctx context.Context, slug string) (queries.GetPublicStoreBySlugRow, error) {
	return queries.New(db.pool).GetPublicStoreBySlug(ctx, slug)
}

// WithOTPSendTx выполняет fn в транзакции, пока другие отправки кодов ждут
// своей очереди: между проверкой лимитов и записью никто не вмешается.
// Внутри нельзя обращаться к внешним сервисам, иначе очередь остановится.
func (db *DB) WithOTPSendTx(ctx context.Context, fn func(q *queries.Queries) error) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := q.LockOTPSends(ctx); err != nil {
			return fmt.Errorf("lock otp sends: %w", err)
		}
		return fn(q)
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
