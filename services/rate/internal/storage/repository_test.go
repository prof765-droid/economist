package storage_test

import (
	"slices"
	"testing"

	"economist/rate/internal/rate"
	"economist/rate/internal/storage"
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

	changed, err := repo.SaveKeyRates(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 0 {
		t.Errorf("сохранение пустого списка изменило строки: %d", changed)
	}
}

// Второй запуск миграций ничего не делает: make build повторяют после каждого pull.
func TestMigrateIsIdempotent(t *testing.T) {
	if err := storage.Migrate(t.Context(), pool.Config().ConnString()); err != nil {
		t.Errorf("повторный Migrate() = %v", err)
	}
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

// keyRates сворачивает результат в строки: так ожидание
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

func TestLatestKeyRateDate(t *testing.T) {
	tests := map[string]struct {
		saved []string
		want  string
	}{
		"таблица пуста — нулевая дата": {
			saved: nil, want: "",
		},
		"самая поздняя дата, а не последняя вставленная": {
			saved: []string{"2026-10-27", "2026-12-04", "2026-11-15"}, want: "2026-12-04",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := newRepository(t)
			ctx := t.Context()

			rates := make([]rate.KeyRate, len(tt.saved))
			for i, d := range tt.saved {
				rates[i] = rate.KeyRate{Date: mustDate(t, d), Value: mustRate(t, "16.5")}
			}
			if _, err := repo.SaveKeyRates(ctx, rates); err != nil {
				t.Fatal(err)
			}

			got, err := repo.LatestKeyRateDate(ctx)
			if err != nil {
				t.Fatalf("LatestKeyRateDate() error = %v", err)
			}
			if tt.want == "" {
				if !got.IsZero() {
					t.Errorf("LatestKeyRateDate() = %s, want нулевая дата", got)
				}
				return
			}
			if got.String() != tt.want {
				t.Errorf("LatestKeyRateDate() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestAllKeyRatesReturnsWholeHistoryAscending(t *testing.T) {
	repo := newRepository(t)

	// Вставляем не по порядку: порядок обязан задавать ORDER BY, а не вставка.
	saveKeyRates(t, repo, "2026-12-04", "2013-09-17", "2026-10-27")

	rates, err := repo.AllKeyRates(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, r := range rates {
		got = append(got, r.Date.String())
	}
	want := []string{"2013-09-17", "2026-10-27", "2026-12-04"}
	if !slices.Equal(got, want) {
		t.Errorf("AllKeyRates() = %v, want %v", got, want)
	}
}

func TestAllKeyRatesOnEmptyTable(t *testing.T) {
	rates, err := newRepository(t).AllKeyRates(t.Context())
	if err != nil {
		t.Fatalf("AllKeyRates() error = %v", err)
	}
	if len(rates) != 0 {
		t.Errorf("AllKeyRates() = %v, want empty", rates)
	}
}
