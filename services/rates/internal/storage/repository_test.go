package storage_test

import (
	"slices"
	"testing"

	"economist/rates/internal/rate"
	"economist/rates/internal/storage"
)

func TestKeyRatesRoundTrip(t *testing.T) {
	repo := newRepository(t)
	ctx := t.Context()

	// Порядок вставки — как у ЦБ, от новых к старым: читать должны по возрастанию.
	// 999.9999 и 0.0001 — края NUMERIC(7, 4): ни переполнения, ни округления.
	saved := []rate.KeyRate{
		{Date: mustDate(t, "2026-10-27"), Value: mustRate(t, "16.5")},
		{Date: mustDate(t, "2026-09-15"), Value: mustRate(t, "999.9999")},
		{Date: mustDate(t, "2026-07-28"), Value: mustRate(t, "0.0001")},
	}
	changed, err := repo.SaveKeyRates(ctx, saved)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 3 {
		t.Errorf("SaveKeyRates() = %d, want 3", changed)
	}

	got := keyRates(t, repo, "2026-01-01", "2026-12-31")
	want := []string{"2026-07-28 0.0001", "2026-09-15 999.9999", "2026-10-27 16.5000"}
	if !slices.Equal(got, want) {
		t.Errorf("KeyRates() = %v, want %v", got, want)
	}
}

func TestSaveKeyRatesIsIdempotent(t *testing.T) {
	tests := map[string]struct {
		second      string
		wantChanged int64
		wantValue   string
	}{
		"та же ставка — строка не перезаписывается": {
			second: "16.5", wantChanged: 0, wantValue: "16.5000",
		},
		"ставка изменилась — строка обновляется": {
			second: "17", wantChanged: 1, wantValue: "17.0000",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := newRepository(t)
			ctx := t.Context()
			date := mustDate(t, "2026-10-27")

			if _, err := repo.SaveKeyRates(ctx, []rate.KeyRate{{Date: date, Value: mustRate(t, "16.5")}}); err != nil {
				t.Fatal(err)
			}
			changed, err := repo.SaveKeyRates(ctx, []rate.KeyRate{{Date: date, Value: mustRate(t, tt.second)}})
			if err != nil {
				t.Fatal(err)
			}
			if changed != tt.wantChanged {
				t.Errorf("повторный SaveKeyRates() = %d, want %d", changed, tt.wantChanged)
			}

			got := keyRates(t, repo, "2026-10-27", "2026-10-27")
			want := []string{"2026-10-27 " + tt.wantValue}
			if !slices.Equal(got, want) {
				t.Errorf("KeyRates() = %v, want %v", got, want)
			}
		})
	}
}

func TestKeyRatesIncludesBothBounds(t *testing.T) {
	repo := newRepository(t)

	saveKeyRates(t, repo, "2026-10-24", "2026-10-25", "2026-10-26", "2026-10-27", "2026-10-28")

	got := keyRates(t, repo, "2026-10-25", "2026-10-27")
	want := []string{"2026-10-25 16.5000", "2026-10-26 16.5000", "2026-10-27 16.5000"}
	if !slices.Equal(got, want) {
		t.Errorf("KeyRates() = %v, want %v", got, want)
	}
}

func TestSaveEmptyListChangesNothing(t *testing.T) {
	repo := newRepository(t)
	ctx := t.Context()

	keyChanged, err := repo.SaveKeyRates(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	depositChanged, err := repo.SaveDepositRates(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if keyChanged != 0 || depositChanged != 0 {
		t.Errorf("сохранение пустого списка изменило строки: %d и %d", keyChanged, depositChanged)
	}
}

func TestDepositRatesRoundTrip(t *testing.T) {
	repo := newRepository(t)

	// Третья декада декабря заканчивается 1 января следующего года.
	saveDepositRates(t, repo,
		deposit(t, "2026-12-21", "2027-01-01", "13.305"),
		deposit(t, "2026-12-11", "2026-12-21", "13.4120"),
	)

	got := depositRates(t, repo, "2026-12-01", "2026-12-31")
	want := []string{"2026-12-11..2026-12-21 13.4120", "2026-12-21..2027-01-01 13.3050"}
	if !slices.Equal(got, want) {
		t.Errorf("DepositRates() = %v, want %v", got, want)
	}
}

func TestDepositRatesReturnsOverlappingPeriods(t *testing.T) {
	repo := newRepository(t)
	saveDepositRates(t, repo,
		deposit(t, "2026-10-01", "2026-10-11", "13.1000"),
		deposit(t, "2026-10-11", "2026-10-21", "13.2000"),
		deposit(t, "2026-10-21", "2026-11-01", "13.3000"),
	)

	tests := map[string]struct {
		from, to string
		want     []string
	}{
		"период начат до from и ещё действует — попадает": {
			from: "2026-10-15", to: "2026-10-15",
			want: []string{"2026-10-11..2026-10-21 13.2000"},
		},
		"конец периода не включается: from = period_end — не попадает": {
			from: "2026-10-21", to: "2026-10-21",
			want: []string{"2026-10-21..2026-11-01 13.3000"},
		},
		"начало периода включается: to = period_start — попадает": {
			from: "2026-10-05", to: "2026-10-11",
			want: []string{"2026-10-01..2026-10-11 13.1000", "2026-10-11..2026-10-21 13.2000"},
		},
		"за пределами всех периодов — пусто": {
			from: "2026-11-01", to: "2026-11-30",
			want: nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := depositRates(t, repo, tt.from, tt.to)
			if !slices.Equal(got, tt.want) {
				t.Errorf("DepositRates(%s, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}
}

func TestSaveDepositRatesIsIdempotent(t *testing.T) {
	tests := map[string]struct {
		second      rateRow
		wantChanged int64
		want        string
	}{
		"тот же период и ставка — строка не перезаписывается": {
			second:      rateRow{"2026-10-11", "2026-10-21", "13.2"},
			wantChanged: 0,
			want:        "2026-10-11..2026-10-21 13.2000",
		},
		"ставка изменилась — строка обновляется": {
			second:      rateRow{"2026-10-11", "2026-10-21", "13.25"},
			wantChanged: 1,
			want:        "2026-10-11..2026-10-21 13.2500",
		},
		"конец периода изменился — строка обновляется": {
			second:      rateRow{"2026-10-11", "2026-10-20", "13.2"},
			wantChanged: 1,
			want:        "2026-10-11..2026-10-20 13.2000",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := newRepository(t)

			saveDepositRates(t, repo, deposit(t, "2026-10-11", "2026-10-21", "13.2"))
			changed, err := repo.SaveDepositRates(t.Context(),
				[]rate.DepositRate{deposit(t, tt.second.start, tt.second.end, tt.second.value)})
			if err != nil {
				t.Fatal(err)
			}
			if changed != tt.wantChanged {
				t.Errorf("повторный SaveDepositRates() = %d, want %d", changed, tt.wantChanged)
			}

			got := depositRates(t, repo, "2026-10-01", "2026-10-31")
			if !slices.Equal(got, []string{tt.want}) {
				t.Errorf("DepositRates() = %v, want [%s]", got, tt.want)
			}
		})
	}
}

// Тип rate.DepositRate не проверяет порядок дат, поэтому последний рубеж —
// CHECK в таблице: пустой или вывернутый период не должен попасть в базу.
func TestSaveDepositRatesRejectsEmptyPeriod(t *testing.T) {
	tests := map[string]rateRow{
		"начало равно концу": {"2026-10-11", "2026-10-11", "13.2"},
		"начало позже конца": {"2026-10-21", "2026-10-11", "13.2"},
	}

	for name, row := range tests {
		t.Run(name, func(t *testing.T) {
			repo := newRepository(t)

			_, err := repo.SaveDepositRates(t.Context(),
				[]rate.DepositRate{deposit(t, row.start, row.end, row.value)})
			if err == nil {
				t.Error("SaveDepositRates() без ошибки, want нарушение deposit_rate_period_check")
			}
		})
	}
}

// Второй запуск миграций ничего не делает: make build повторяют после каждого pull.
func TestMigrateIsIdempotent(t *testing.T) {
	if err := storage.Migrate(t.Context(), pool.Config().ConnString()); err != nil {
		t.Errorf("повторный Migrate() = %v", err)
	}
}

type rateRow struct {
	start, end, value string
}

func deposit(t *testing.T, start, end, value string) rate.DepositRate {
	t.Helper()

	return rate.DepositRate{PeriodStart: mustDate(t, start), PeriodEnd: mustDate(t, end), Value: mustRate(t, value)}
}

func saveKeyRates(t *testing.T, repo *storage.Repository, dates ...string) {
	t.Helper()

	rates := make([]rate.KeyRate, len(dates))
	for i, d := range dates {
		rates[i] = rate.KeyRate{Date: mustDate(t, d), Value: mustRate(t, "16.5")}
	}
	if _, err := repo.SaveKeyRates(t.Context(), rates); err != nil {
		t.Fatal(err)
	}
}

func saveDepositRates(t *testing.T, repo *storage.Repository, rates ...rate.DepositRate) {
	t.Helper()

	if _, err := repo.SaveDepositRates(t.Context(), rates); err != nil {
		t.Fatal(err)
	}
}

// keyRates и depositRates сворачивают результат в строки: так ожидание
// читается одной строкой, а сравнение не зависит от устройства rate.Date.
func keyRates(t *testing.T, repo *storage.Repository, from, to string) []string {
	t.Helper()

	rates, err := repo.KeyRates(t.Context(), mustDate(t, from), mustDate(t, to))
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, r := range rates {
		got = append(got, r.Date.String()+" "+r.Value.String())
	}

	return got
}

func depositRates(t *testing.T, repo *storage.Repository, from, to string) []string {
	t.Helper()

	rates, err := repo.DepositRates(t.Context(), mustDate(t, from), mustDate(t, to))
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, r := range rates {
		got = append(got, r.PeriodStart.String()+".."+r.PeriodEnd.String()+" "+r.Value.String())
	}

	return got
}
