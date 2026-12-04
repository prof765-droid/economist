// Команда rates — сервис ставок Банка России (дизайн 9).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"economist/rates/internal/config"
	"economist/rates/internal/httpapi"
	"economist/rates/internal/storage"
)

func main() {
	// JSON, а не текст: docker compose logs читают люди, но в будущем
	// сборщик логов разберёт поля без регулярных выражений.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(os.Args[1:]); err != nil {
		slog.Error("rates stopped with error", "error", err)
		os.Exit(1)
	}
}

// run отделён от main, чтобы defer срабатывали: os.Exit их не выполняет.
// Подкоманды — первым аргументом, без библиотеки флагов: их пока две
// (без аргумента — сервер, migrate — миграции), в фиче 25 добавится sync.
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
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func serve(ctx context.Context, cfg config.Config) error {
	srv := httpapi.NewServer(cfg.HTTPAddr, httpapi.NewRouter())

	slog.InfoContext(ctx, "rates started", "addr", cfg.HTTPAddr)
	if err := httpapi.Serve(ctx, srv); err != nil {
		return err
	}
	slog.InfoContext(ctx, "rates stopped")

	return nil
}
