// Команда rates — сервис ставок Банка России (дизайн 9).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"economist/rates/internal/config"
	"economist/rates/internal/httpapi"
)

func main() {
	// JSON, а не текст: docker compose logs читают люди, но в будущем
	// сборщик логов разберёт поля без регулярных выражений.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("rates stopped with error", "error", err)
		os.Exit(1)
	}
}

// run отделён от main, чтобы defer срабатывали: os.Exit их не выполняет.
func run() error {
	// SIGTERM шлёт docker compose stop, SIGINT — Ctrl+C в терминале.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load(os.LookupEnv)
	srv := httpapi.NewServer(cfg.HTTPAddr, httpapi.NewRouter())

	slog.Info("rates started", "addr", cfg.HTTPAddr)
	if err := httpapi.Serve(ctx, srv); err != nil {
		return err
	}
	slog.Info("rates stopped")

	return nil
}
