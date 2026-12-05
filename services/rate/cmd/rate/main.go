// Команда rate — сервис ставок Банка России (дизайн 9).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"economist/rate/internal/cbr"
	"economist/rate/internal/config"
	"economist/rate/internal/httpapi"
	"economist/rate/internal/storage"
	"economist/rate/internal/syncer"
)

func main() {
	// JSON, а не текст: docker compose logs читают люди, но в будущем
	// сборщик логов разберёт поля без регулярных выражений.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(os.Args[1:]); err != nil {
		slog.Error("rate stopped with error", "error", err)
		os.Exit(1)
	}
}

// run отделён от main, чтобы defer срабатывали: os.Exit их не выполняет.
// Подкоманды — первым аргументом, без библиотеки флагов: их три
// (без аргумента — сервер, migrate — миграции, sync — разовая синхронизация).
func run(args []string) error {
	// SIGTERM шлёт docker compose stop, SIGINT — Ctrl+C в терминале.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}

	command := ""
	if len(args) > 0 {
		command = args[0]
	}

	switch command {
	case "":
		return serve(ctx, cfg)
	case "migrate":
		// Отдельной командой, а не при старте сервера: как в PHP, схему меняет
		// make build, а make up её не трогает (дизайн 7.2).
		return storage.Migrate(ctx, cfg.DatabaseURL)
	case "sync":
		// Ручной запуск того же прохода, что делает таймер сервера: например,
		// сразу после make build, чтобы не ждать старта. Повторный upsert
		// идемпотентен, поэтому гонка с работающим сервером безвредна.
		return syncOnce(ctx, cfg)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func serve(ctx context.Context, cfg config.Config) error {
	pool, err := newPool(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Свой cancel: если HTTP-сервер упадёт сам (порт занят), синхронизация
	// тоже должна остановиться, иначе wg.Wait ждал бы её вечно.
	ctx, cancel := context.WithCancel(ctx)
	// defer выполняются в обратном порядке: cancel → Wait → pool.Close.
	// Пул закрывается, только когда синхронизация точно им не пользуется.
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()

	s := newSyncer(pool)
	wg.Go(func() { s.Run(ctx, cfg.SyncInterval) })

	// Repository — тонкая обёртка над пулом: у syncer и API свои, соединения общие.
	srv := httpapi.NewServer(cfg.HTTPAddr, httpapi.NewRouter(storage.NewRepository(pool)))

	slog.InfoContext(ctx, "rate started", "addr", cfg.HTTPAddr, "sync_interval", cfg.SyncInterval.String())
	if err := httpapi.Serve(ctx, srv); err != nil {
		return err
	}
	slog.InfoContext(ctx, "rate stopped")

	return nil
}

func syncOnce(ctx context.Context, cfg config.Config) error {
	pool, err := newPool(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	_, err = newSyncer(pool).Sync(ctx)
	return err
}

// newPool не подключается к базе сразу: pgxpool открывает соединения
// по требованию. Поэтому сервер стартует и при недоступной базе — health
// отвечает, а синхронизация пишет ошибку в лог и повторит на следующем тике.
func newPool(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	return pool, nil
}

// newSyncer — единственное место, где встречаются ЦБ, база и синхронизация:
// syncer знает их только через свои интерфейсы Source и Store.
func newSyncer(pool *pgxpool.Pool) *syncer.Syncer {
	return syncer.New(
		cbr.NewClient(cbr.DefaultBaseURL, cbr.DefaultTimeout),
		storage.NewRepository(pool),
		time.Now,
	)
}
