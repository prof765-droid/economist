// Package storage хранит ставки в PostgreSQL: pgx без ORM, SQL руками (дизайн 9.2).
// SQL живёт только здесь, наружу выходят типы пакета rate.
package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"economist/rate/internal/rate"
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
	return r.queryKeyRates(ctx, selectKeyRates, from.String(), to.String())
}

// Без WHERE: API отдаёт всю историю целиком (дизайн 9.2). Граница по датам
// здесь не нужна — объём ограничен самими данными, ~250 строк в год.
const selectAllKeyRates = `
SELECT to_char(date, 'YYYY-MM-DD'), value::text
FROM key_rate
ORDER BY date`

// AllKeyRates возвращает все сохранённые ставки по возрастанию даты.
// Пустая таблица — пустой список, а не ошибка.
func (r *Repository) AllKeyRates(ctx context.Context) ([]rate.KeyRate, error) {
	return r.queryKeyRates(ctx, selectAllKeyRates)
}

func (r *Repository) queryKeyRates(ctx context.Context, sql string, args ...any) ([]rate.KeyRate, error) {
	rows, err := r.db.Query(ctx, sql, args...)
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

// max по пустой таблице даёт одну строку с NULL, а не ноль строк,
// поэтому Scan идёт в *string и NULL отличим от ошибки.
const selectLatestKeyRateDate = `SELECT to_char(max(date), 'YYYY-MM-DD') FROM key_rate`

// LatestKeyRateDate возвращает дату последней сохранённой ставки или нулевую
// rate.Date, если таблица пуста. Нулевое значение, а не (Date, bool, error):
// у Date уже есть IsZero, и третий результат ничего не добавил бы.
func (r *Repository) LatestKeyRateDate(ctx context.Context) (rate.Date, error) {
	rows, err := r.db.Query(ctx, selectLatestKeyRateDate)
	if err != nil {
		return rate.Date{}, fmt.Errorf("select latest key rate date: %w", err)
	}
	latest, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[*string])
	if err != nil {
		return rate.Date{}, fmt.Errorf("read latest key rate date: %w", err)
	}
	if latest == nil {
		return rate.Date{}, nil
	}
	return rate.ParseDate(*latest)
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
