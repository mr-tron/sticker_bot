package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	ydbsdk "github.com/ydb-platform/ydb-go-sdk/v3"
	"github.com/ydb-platform/ydb-go-sdk/v3/query"
	yc "github.com/ydb-platform/ydb-go-yc"

	"sticker_bot/internal/app"
	"sticker_bot/internal/config"
	"sticker_bot/internal/httpapi"
	"sticker_bot/internal/store"
	"sticker_bot/internal/store/postgres"
	"sticker_bot/internal/store/ydb"
	"sticker_bot/internal/telegram"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, closeStore, err := openStore(ctx, cfg)
	if err != nil {
		logger.Error("open store", "error", err)
		os.Exit(1)
	}
	defer closeStore()

	if err := st.Init(ctx); err != nil {
		logger.Error("init store", "error", err)
		os.Exit(1)
	}

	tg := telegram.NewClient(cfg.TelegramToken, cfg.TelegramAPIBase, cfg.TelegramFileBase, http.DefaultClient)
	service := app.NewService(st, tg, logger, cfg.TelegramRPS)
	handler := httpapi.NewHandler(service, logger)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("server started", "addr", cfg.HTTPAddr, "db", cfg.DBKind)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http shutdown", "error", err)
	}
}

func openStore(ctx context.Context, cfg config.Config) (store.Store, func(), error) {
	switch cfg.DBKind {
	case "ydb":
		opts := make([]ydbsdk.Option, 0, 2)
		if cfg.YDBInternalCA {
			opts = append(opts, yc.WithInternalCA())
		}
		if cfg.YDBSAKeyFile != "" {
			opts = append(opts, yc.WithServiceAccountKeyFileCredentials(cfg.YDBSAKeyFile))
		}
		db, err := ydbsdk.Open(ctx, cfg.DBDSN, opts...)
		if err != nil {
			return nil, func() {}, err
		}
		row, err := db.Query().QueryRow(ctx, "SELECT 1 AS ok;", query.WithIdempotent())
		if err != nil {
			_ = db.Close(ctx)
			return nil, func() {}, err
		}
		var ok int32
		if err := row.ScanNamed(query.Named("ok", &ok)); err != nil {
			_ = db.Close(ctx)
			return nil, func() {}, err
		}
		return ydb.New(db), func() { _ = db.Close(context.Background()) }, nil
	case "postgres":
		db, err := sql.Open("pgx", cfg.DBDSN)
		if err != nil {
			return nil, func() {}, err
		}
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
		return postgres.New(db), func() { _ = db.Close() }, nil
	default:
		return nil, func() {}, errors.New("DB_KIND must be ydb or postgres")
	}
}
