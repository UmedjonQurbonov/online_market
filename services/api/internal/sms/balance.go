package sms

import (
	"context"
	"log/slog"
	"time"
)

// balanceInterval - как часто проверяется счёт.
const balanceInterval = time.Hour

// WatchBalance раз в час проверяет счёт, пока не завершится ctx. Когда на нём
// меньше minimum, пишет ошибку: о ней придёт оповещение.
func WatchBalance(ctx context.Context, o *Oson, minimum float64) {
	ticker := time.NewTicker(balanceInterval)
	defer ticker.Stop()
	for {
		checkBalance(ctx, o, minimum)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func checkBalance(ctx context.Context, o *Oson, minimum float64) {
	balance, err := o.Balance(ctx)
	switch {
	case ctx.Err() != nil:
	case err != nil:
		slog.Error("check sms balance", "error", err)
	case balance < minimum:
		slog.Error("sms balance is low", "balance", balance, "minimum", minimum)
	}
}
