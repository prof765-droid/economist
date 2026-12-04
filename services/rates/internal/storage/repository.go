// Package storage хранит ставки в PostgreSQL: pgx без ORM, SQL руками (дизайн 9.2).
// SQL живёт только здесь, наружу выходят типы пакета rate.
package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"economist/rates/internal/rate"
)

// DBTX — то, через что репозиторий ходит в базу. Ему подходят и *pgxpool.Pool,
// и pgx.Tx. Пул передаёт main; транзакцию — тесты (откат после теста, как dama
// в PHP) и в будущем код, которому нужно записать несколько вещей атомарно:
// например, ставку и событие outbox (фича 39). Отвергнуто: репозиторий на
// *pgxpool.Pool — тогда тесты чистили бы таблицы TRUNCATE и оставляли данные.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Repository читает и пишет ставки. С пулом он безопасен для горутин:
// синхронизация и HTTP API используют один Repository. С транзакцией — нет:
// pgx.Tx — одно соединение.
type Repository struct {
	db DBTX
}

// NewRepository не открывает соединений сам: пул живёт столько же, сколько
// процесс, и закрывает его main.
func NewRepository(db DBTX) *Repository {
	return &Repository{db: db}
}

// Ставки и даты передаём в Postgres строками, а NUMERIC приводит их сам:
// rate.Rate — строка без арифметики, переводить её во float нельзя.
// Все строки уходят одним INSERT ... SELECT FROM unnest: история ключевой
// ставки — 3305 записей, по запросу на строку это 3305 обходов до базы.
// Один оператор атомарен, отдельная транзакция ему не нужна.
//
// WHERE ... IS DISTINCT FROM сравнивает NUMERIC, а не строки: 14.00 и 14.0000 —
// одна ставка. Неизменённые строки не перезаписываются и не попадают в счётчик.

const upsertKeyRates = `
INSERT INTO key_rate (date, value)
SELECT * FROM unnest($1::date[], $2::numeric[])
ON CONFLICT (date) DO UPDATE
    SET value = EXCLUDED.value
    WHERE key_rate.value IS DISTINCT FROM EXCLUDED.value`

// SaveKeyRates добавляет новые даты и обновляет изменённые значения.
// Повторная загрузка тех же данных ничего не меняет. Возвращает число
// добавленных и изменённых строк.
func (r *Repository) SaveKeyRates(ctx context.Context, rates []rate.KeyRate) (int64, error) {
	dates := make([]string, len(rates))
	values := make([]string, len(rates))
	for i, kr := range rates {
		dates[i] = kr.Date.String()
		values[i] = kr.Value.String()
	}

	tag, err := r.db.Exec(ctx, upsertKeyRates, dates, values)
	if err != nil {
		return 0, fmt.Errorf("upsert key rates: %w", err)
	}

	return tag.RowsAffected(), nil
}

const upsertDepositRates = `
INSERT INTO deposit_rate (period_start, period_end, value)
SELECT * FROM unnest($1::date[], $2::date[], $3::numeric[])
ON CONFLICT (period_start) DO UPDATE
    SET period_end = EXCLUDED.period_end,
        value = EXCLUDED.value
    WHERE (deposit_rate.period_end, deposit_rate.value)
        IS DISTINCT FROM (EXCLUDED.period_end, EXCLUDED.value)`

// SaveDepositRates — то же, что SaveKeyRates, для ставок по вкладам.
// Ключ — начало периода.
func (r *Repository) SaveDepositRates(ctx context.Context, rates []rate.DepositRate) (int64, error) {
	starts := make([]string, len(rates))
	ends := make([]string, len(rates))
	values := make([]string, len(rates))
	for i, dr := range rates {
		starts[i] = dr.PeriodStart.String()
		ends[i] = dr.PeriodEnd.String()
		values[i] = dr.Value.String()
	}

	tag, err := r.db.Exec(ctx, upsertDepositRates, starts, ends, values)
	if err != nil {
		return 0, fmt.Errorf("upsert deposit rates: %w", err)
	}

	return tag.RowsAffected(), nil
}

// Читаем текстом и пропускаем через конструкторы rate. NUMERIC в строку
// иначе не получить без float, а DATE в time.Time зависел бы от того, как
// драйвер выбирает пояс. to_char, а не ::text: вывод ::text зависит от
// настройки DateStyle сервера.

const selectKeyRates = `
SELECT to_char(date, 'YYYY-MM-DD'), value::text
FROM key_rate
WHERE date BETWEEN $1::date AND $2::date
ORDER BY date`

// KeyRates возвращает ставки за даты от from до to включительно, по возрастанию даты.
func (r *Repository) KeyRates(ctx context.Context, from, to rate.Date) ([]rate.KeyRate, error) {
	rows, err := r.db.Query(ctx, selectKeyRates, from.String(), to.String())
	if err != nil {
		return nil, fmt.Errorf("select key rates: %w", err)
	}

	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (rate.KeyRate, error) {
		var date, value string
		if err := row.Scan(&date, &value); err != nil {
			return rate.KeyRate{}, err
		}

		return parseKeyRate(date, value)
	})
	if err != nil {
		return nil, fmt.Errorf("read key rates: %w", err)
	}

	return result, nil
}

// Период попадает в выборку, если пересекается с [from, to]: декада,
// начатая до from, всё ещё действует на from. Конец периода не включается,
// поэтому period_end > from, а не >=.
const selectDepositRates = `
SELECT to_char(period_start, 'YYYY-MM-DD'), to_char(period_end, 'YYYY-MM-DD'), value::text
FROM deposit_rate
WHERE period_start <= $2::date AND period_end > $1::date
ORDER BY period_start`

// DepositRates возвращает периоды, пересекающие [from, to], по возрастанию начала.
// Правило то же, что у cbr.Client.DepositRates.
func (r *Repository) DepositRates(ctx context.Context, from, to rate.Date) ([]rate.DepositRate, error) {
	rows, err := r.db.Query(ctx, selectDepositRates, from.String(), to.String())
	if err != nil {
		return nil, fmt.Errorf("select deposit rates: %w", err)
	}

	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (rate.DepositRate, error) {
		var start, end, value string
		if err := row.Scan(&start, &end, &value); err != nil {
			return rate.DepositRate{}, err
		}

		return parseDepositRate(start, end, value)
	})
	if err != nil {
		return nil, fmt.Errorf("read deposit rates: %w", err)
	}

	return result, nil
}

func parseKeyRate(date, value string) (rate.KeyRate, error) {
	d, err := rate.ParseDate(date)
	if err != nil {
		return rate.KeyRate{}, err
	}
	v, err := rate.ParseRate(value)
	if err != nil {
		return rate.KeyRate{}, err
	}

	return rate.KeyRate{Date: d, Value: v}, nil
}

func parseDepositRate(start, end, value string) (rate.DepositRate, error) {
	s, err := rate.ParseDate(start)
	if err != nil {
		return rate.DepositRate{}, err
	}
	e, err := rate.ParseDate(end)
	if err != nil {
		return rate.DepositRate{}, err
	}
	v, err := rate.ParseRate(value)
	if err != nil {
		return rate.DepositRate{}, err
	}

	return rate.DepositRate{PeriodStart: s, PeriodEnd: e, Value: v}, nil
}
