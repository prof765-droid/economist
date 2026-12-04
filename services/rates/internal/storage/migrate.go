package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"

	// Регистрирует драйвер "pgx" для database/sql: goose работает только через него.
	// Это тот же драйвер pgx, что у пула, просто другой вход.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// SQL встроен в бинарник: в контейнере не нужен каталог с миграциями,
// и версия схемы всегда совпадает с версией кода.
//
//go:embed migrations/*.sql
var migrations embed.FS

// Migrate применяет новые миграции. Каждая идёт в своей транзакции
// (поведение goose по умолчанию): если SQL упал, база остаётся в прежней
// версии, а не в «грязном» состоянии, как у golang-migrate.
func Migrate(ctx context.Context, databaseURL string) error {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database for migrations: %w", err)
	}
	defer func() { _ = db.Close() }()

	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("migrations dir: %w", err)
	}

	// NewProvider, а не глобальные goose.Up/SetDialect: без общего состояния
	// пакета, поэтому тесты и команда не мешают друг другу.
	provider, err := goose.NewProvider(goose.DialectPostgres, db, dir)
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	for _, r := range results {
		slog.InfoContext(ctx, "migration applied", "version", r.Source.Version, "duration", r.Duration)
	}

	return nil
}
