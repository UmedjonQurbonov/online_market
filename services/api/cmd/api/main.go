// Command api запускает HTTP-сервер Online Market.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/account"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/cleanup"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/config"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/errtrack"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/files"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/httpapi"
	imageproc "github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/outbox"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/photos"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/platform"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/sms"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/stock"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/telegram"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/whatsapp"
)

const (
	shutdownTimeout = 10 * time.Second
	reportsTimeout  = 3 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	var log slog.Handler = slog.NewTextHandler(os.Stderr, nil)
	if cfg.Production {
		log = slog.NewJSONHandler(os.Stderr, nil)
	}
	slog.SetDefault(slog.New(log))
	if cfg.SentryDSN != "" {
		reports, err := errtrack.New(cfg.SentryDSN, cfg.Version)
		if err != nil {
			return err
		}
		slog.SetDefault(slog.New(errtrack.NewHandler(log, reports)))
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), reportsTimeout)
			defer cancel()
			reports.Close(ctx)
		}()
	}

	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := imageproc.CheckCodec(); err != nil {
		return err
	}
	var storage files.Storage
	var opener httpapi.FileOpener // nil: файлы отдаёт само хранилище
	if cfg.S3 != nil {
		if storage, err = files.NewS3(*cfg.S3, cfg.FilesPublicURL); err != nil {
			return err
		}
	} else {
		local, err := files.NewLocal(cfg.FilesDir, cfg.FilesPublicURL)
		if err != nil {
			return err
		}
		defer local.Close()
		storage, opener = local, local
		if dir, err := filepath.Abs(cfg.FilesDir); err == nil {
			slog.Info("files stored locally", "dir", dir)
		}
	}
	// Одновременно обрабатываются 2 фото: каждое занимает до ~170 МБ памяти (ADR-008).
	images := photos.NewService(db, storage, imageproc.NewProcessor(2))

	var bot *telegram.Client
	if cfg.TelegramToken != "" {
		bot = telegram.NewClient(cfg.TelegramToken, cfg.TelegramAPI)
	}
	notices := telegram.NewService(db, bot, cfg.AdminURL)

	sender := otp.SMS(sms.Fake{Out: os.Stdout}) // только в разработке, см. config.Load
	switch {
	case cfg.TelegramCodes:
		sender = notices
	case cfg.WhatsApp != nil:
		sender = whatsapp.NewClient(*cfg.WhatsApp, whatsapp.APIURL)
	case cfg.Oson != nil:
		oson := sms.NewOson(*cfg.Oson, sms.OsonURL)
		sender = otp.SMS(oson)
		go sms.WatchBalance(ctx, oson, float64(cfg.SMSMinBalance))
	}
	codes := otp.NewService(db, sender, cfg.OTPSecret, otp.Limits{
		PerNetworkHour: cfg.OTPMaxPerIPHour,
		PerDay:         cfg.OTPMaxPerDay,
	})

	if cfg.TelegramCodes {
		notices.EnableCodes(codes)
	}

	events := outbox.NewWorker(db, map[outbox.Kind]outbox.Handler{
		outbox.OrderCreated:   notices.HandleOrderCreated,
		telegram.OrderMessage: notices.HandleOrderMessage,
		photos.FilesDelete:    images.HandleFilesDelete,
	})
	var background sync.WaitGroup
	background.Go(func() { events.Run(ctx) })
	background.Go(func() { cleanup.Run(ctx, db) })
	background.Go(func() { notices.Run(ctx) })

	sessions := session.NewService(db, session.User)
	server := &http.Server{
		Addr: cfg.Addr,
		Handler: httpapi.NewRouter(httpapi.Deps{
			DB:          db,
			Stores:      db,
			OTP:         codes,
			Accounts:    account.NewService(db, codes, sessions),
			Sessions:    sessions,
			StoreAdmin:  store.NewService(db),
			Catalog:     catalog.NewService(db, catalog.WithImageFiles(images)),
			Stock:       stock.NewService(db),
			Orders:      order.NewService(db, cfg.OrdersMaxPerIPHour),
			Photos:      images,
			Telegram:    notices,
			Files:       opener,
			Platform:    platform.NewService(cfg.PlatformAdmins, codes, session.NewService(db, session.Platform), db),
			InternalKey: cfg.InternalKey,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("api starting", "addr", cfg.Addr)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("listen on %s: %w", cfg.Addr, err)
	case <-ctx.Done():
	}

	slog.Info("api shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	// Начатые события нужно закончить: иначе сообщение может уйти дважды.
	finished := make(chan struct{})
	go func() { background.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-shutdownCtx.Done():
		slog.Warn("background work is interrupted")
	}
	return nil
}
