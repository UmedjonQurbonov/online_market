// Package cleanup освобождает просроченные резервы и удаляет устаревшие записи
// во всех магазинах (ADR-012). Сроки описаны в запросах и пакетах, которым
// принадлежат данные.
package cleanup

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/account"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/stock"
)

const (
	reservationsEvery = time.Minute
	recordsEvery      = time.Hour
)

// Database - доступ к магазинам и общим таблицам платформы.
type Database interface {
	WithWorkerTx(ctx context.Context, fn func(q *queries.Queries) error) error
	WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error
	WithPlatformTx(ctx context.Context, fn func(q *queries.Queries) error) error
}

// Run выполняет очистку сразу и затем по расписанию, пока не завершится ctx.
func Run(ctx context.Context, db Database) {
	ticker := time.NewTicker(reservationsEvery)
	defer ticker.Stop()
	var cleaned time.Time
	for {
		ReleaseReservations(ctx, db)
		if now := time.Now(); now.Sub(cleaned) >= recordsEvery {
			cleaned = now
			DeleteOldRecords(ctx, db)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ReleaseReservations возвращает в продажу товар, который держали
// неподтверждённые заказы.
func ReleaseReservations(ctx context.Context, db Database) {
	eachStore(ctx, db, "release reservations", func(q *queries.Queries) error {
		// По очереди с созданием и сменой статуса заказов: они делают то же.
		if err := q.LockOrders(ctx); err != nil {
			return fmt.Errorf("lock orders: %w", err)
		}
		now, err := q.TransactionTime(ctx)
		if err != nil {
			return fmt.Errorf("transaction time: %w", err)
		}
		_, err = stock.ReleaseExpired(ctx, q, now.Time)
		return err
	})
}

// DeleteOldRecords удаляет записи, срок хранения которых истёк.
func DeleteOldRecords(ctx context.Context, db Database) {
	for name, remove := range map[string]func(q *queries.Queries) error{
		"login codes":    func(q *queries.Queries) error { return otp.DeleteExpired(ctx, q) },
		"login attempts": func(q *queries.Queries) error { return account.DeleteOldAttempts(ctx, q) },
		"sessions":       func(q *queries.Queries) error { return session.DeleteInactive(ctx, q) },
		"audit log":      func(q *queries.Queries) error { _, err := q.DeleteOldAudit(ctx); return err },
	} {
		report(ctx, name, db.WithPlatformTx(ctx, remove))
	}
	eachStore(ctx, db, "store records", func(q *queries.Queries) error {
		for _, remove := range []func(context.Context) error{q.DeleteOldOrderIPs, q.DeleteExpiredPreviews, q.DeleteExpiredTelegramTokens, q.DeleteOldEvents} {
			if err := remove(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

// eachStore выполняет fn в отдельной транзакции каждого магазина. Ошибка одного
// магазина не мешает остальным.
func eachStore(ctx context.Context, db Database, name string, fn func(q *queries.Queries) error) {
	var stores []pgtype.UUID
	err := db.WithWorkerTx(ctx, func(q *queries.Queries) error {
		var err error
		stores, err = q.ListStoreIDs(ctx)
		return err
	})
	report(ctx, name, err)
	for _, id := range stores {
		if ctx.Err() != nil {
			return
		}
		report(ctx, name, db.WithTenantTx(ctx, id, func(tx pgx.Tx) error { return fn(queries.New(tx)) }))
	}
}

func report(ctx context.Context, name string, err error) {
	if err != nil && ctx.Err() == nil {
		slog.Error("cleanup", "what", name, "error", err)
	}
}
