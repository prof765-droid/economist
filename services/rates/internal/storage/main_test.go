package storage_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"economist/rates/internal/rate"
	"economist/rates/internal/storage"
)

// Пул — рабочий вариант DBTX, транзакция — тестовый (newRepository).
// Проверка на этапе компиляции: main пока не передаёт пул в репозиторий.
var _ storage.DBTX = (*pgxpool.Pool)(nil)

// pool — к тестовой базе rates_db_test, общий для всех тестов пакета.
var pool *pgxpool.Pool

// TestMain один раз на прогон применяет миграции тем же storage.Migrate,
// что и команда rates migrate: схема тестовой базы всегда совпадает с кодом,
// отдельная цель make не нужна.
func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests отделён от TestMain, чтобы defer pool.Close сработал: os.Exit его не выполняет.
func runTests(m *testing.M) int {
	// Без базы тесты падают, а не пропускаются: пропуск выглядел бы
	// в CI как успешный прогон, хотя ни один SQL не проверен.
	url, ok := os.LookupEnv("RATES_TEST_DATABASE_URL")
	if !ok || url == "" {
		fmt.Fprintln(os.Stderr, "RATES_TEST_DATABASE_URL не задан: тестам storage нужна база rates_db_test")
		return 1
	}

	// У TestMain нет *testing.T, а значит, и t.Context().
	ctx := context.Background()

	if err := storage.Migrate(ctx, url); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	var err error
	pool, err = pgxpool.New(ctx, url)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer pool.Close()

	return m.Run()
}

// newRepository даёт репозиторий внутри транзакции, которая откатывается
// после теста, как dama в PHP: каждый тест видит пустые таблицы и ничего
// не оставляет в базе. Если прогон оборвали, Postgres откатит транзакцию
// сам, когда закроется соединение.
func newRepository(t *testing.T) *storage.Repository {
	t.Helper()

	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("начало транзакции: %v", err)
	}
	// context.Background, а не t.Context(): t.Context() отменяется до вызова
	// Cleanup, и откат с отменённым контекстом не дошёл бы до базы.
	t.Cleanup(func() {
		if err := tx.Rollback(context.Background()); err != nil {
			t.Errorf("откат транзакции: %v", err)
		}
	})

	return storage.NewRepository(tx)
}

func mustDate(t *testing.T, s string) rate.Date {
	t.Helper()

	d, err := rate.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func mustRate(t *testing.T, s string) rate.Rate {
	t.Helper()

	r, err := rate.ParseRate(s)
	if err != nil {
		t.Fatal(err)
	}

	return r
}
