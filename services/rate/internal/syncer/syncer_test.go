package syncer_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"economist/rate/internal/rate"
	"economist/rate/internal/syncer"
)

func TestSyncRequestsOnlyMissingDays(t *testing.T) {
	tests := map[string]struct {
		now    time.Time
		latest string // "" — в базе ничего нет
		want   []string
	}{
		"база пуста — год": {
			now:  at(2026, time.December, 4, 12),
			want: []string{"2025-12-04…2026-12-04"},
		},
		"последняя запись вчера — только сегодня": {
			now:    at(2026, time.December, 4, 12),
			latest: "2026-12-03",
			want:   []string{"2026-12-04…2026-12-04"},
		},
		"сервис не работал три дня — пропущенные дни": {
			now:    at(2026, time.December, 4, 12),
			latest: "2026-12-01",
			want:   []string{"2026-12-02…2026-12-04"},
		},
		"последняя запись в конце месяца — со следующего месяца": {
			now:    at(2026, time.February, 3, 12),
			latest: "2026-01-31",
			want:   []string{"2026-02-01…2026-02-03"},
		},
		"последняя запись ровно год назад — со следующего дня": {
			now:    at(2026, time.December, 4, 12),
			latest: "2025-12-04",
			want:   []string{"2025-12-05…2026-12-04"},
		},
		"последняя запись старше года — весь пропуск, без дыры": {
			now:    at(2026, time.December, 4, 12),
			latest: "2024-06-10",
			want:   []string{"2024-06-11…2026-12-04"},
		},
		"ставка на сегодня уже есть — в ЦБ не ходим": {
			now:    at(2026, time.December, 4, 12),
			latest: "2026-12-04",
			want:   nil,
		},
		"есть ставка на будущую дату — в ЦБ не ходим": {
			now:    at(2026, time.December, 4, 12),
			latest: "2026-12-07",
			want:   nil,
		},
		"в Москве уже завтра, в UTC ещё сегодня": {
			now:    at(2026, time.December, 4, 22),
			latest: "2026-12-04",
			want:   []string{"2026-12-05…2026-12-05"},
		},
		"29 февраля — год назад такого дня нет": {
			now:  at(2028, time.February, 29, 12),
			want: []string{"2027-03-01…2028-02-29"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			source := &fakeSource{}
			store := &fakeStore{}
			if tt.latest != "" {
				store.latest = mustDate(t, tt.latest)
			}
			s := syncer.New(source, store, func() time.Time { return tt.now })

			if _, err := s.Sync(t.Context()); err != nil {
				t.Fatalf("Sync() error = %v", err)
			}

			if got := source.windows(); !slices.Equal(got, tt.want) {
				t.Errorf("запросы к ЦБ = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSyncSavesWhatSourceReturned(t *testing.T) {
	rates := []rate.KeyRate{
		keyRate(t, "2026-10-27", "16.5"),
		keyRate(t, "2026-10-28", "16.5"),
	}
	store := &fakeStore{changed: 1}
	s := syncer.New(&fakeSource{rates: rates}, store, fixedNow)

	changed, err := s.Sync(t.Context())
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}

	if changed != 1 {
		t.Errorf("Sync() = %d, want 1", changed)
	}
	if got := store.saved(); len(got) != 1 || !slices.Equal(got[0], rates) {
		t.Errorf("сохранено %v, want [%v]", got, rates)
	}
}

func TestSyncSkipsSaveWhenSourceReturnedNothing(t *testing.T) {
	store := &fakeStore{}
	s := syncer.New(&fakeSource{}, store, fixedNow)

	changed, err := s.Sync(t.Context())
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}

	if changed != 0 {
		t.Errorf("Sync() = %d, want 0", changed)
	}
	if got := store.saved(); len(got) != 0 {
		t.Errorf("при пустом ответе ЦБ сохранено %v, want ничего", got)
	}
}

func TestSyncDoesNotSaveWhenSourceFails(t *testing.T) {
	errCBR := errors.New("ЦБ недоступен")
	store := &fakeStore{}
	s := syncer.New(&fakeSource{err: errCBR}, store, fixedNow)

	_, err := s.Sync(t.Context())

	if !errors.Is(err, errCBR) {
		t.Errorf("Sync() error = %v, want %v", err, errCBR)
	}
	if got := store.saved(); len(got) != 0 {
		t.Errorf("при сбое ЦБ сохранено %v, want ничего", got)
	}
}

func TestSyncDoesNotRequestSourceWhenStoreCannotRead(t *testing.T) {
	errDB := errors.New("база недоступна")
	source := &fakeSource{}
	s := syncer.New(source, &fakeStore{latestErr: errDB}, fixedNow)

	_, err := s.Sync(t.Context())

	if !errors.Is(err, errDB) {
		t.Errorf("Sync() error = %v, want %v", err, errDB)
	}
	if got := source.calls(); got != 0 {
		t.Errorf("запросов к ЦБ = %d, want 0: без последней даты период неизвестен", got)
	}
}

func TestSyncReturnsStoreSaveError(t *testing.T) {
	errDB := errors.New("база недоступна")
	rates := []rate.KeyRate{keyRate(t, "2026-12-04", "16.5")}
	s := syncer.New(&fakeSource{rates: rates}, &fakeStore{saveErr: errDB}, fixedNow)

	if _, err := s.Sync(t.Context()); !errors.Is(err, errDB) {
		t.Errorf("Sync() error = %v, want %v", err, errDB)
	}
}

// synctest: внутри «пузыря» часы ненастоящие и идут вперёд, только когда
// все горутины пузыря ждут. Тик через 3 часа проходит мгновенно, без sleep
// в тесте и без флаки на медленном CI.
func TestRunSyncsAtStartAndThenEveryInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = 3 * time.Hour
		source := &fakeSource{}
		s := syncer.New(source, &fakeStore{}, time.Now)
		ctx, cancel := context.WithCancel(t.Context())
		done := runInBackground(ctx, s, interval)

		synctest.Wait()
		if got := source.calls(); got != 1 {
			t.Fatalf("сразу после старта запросов = %d, want 1", got)
		}

		time.Sleep(interval - time.Nanosecond)
		synctest.Wait()
		if got := source.calls(); got != 1 {
			t.Fatalf("до первого тика запросов = %d, want 1", got)
		}

		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if got := source.calls(); got != 2 {
			t.Fatalf("после первого тика запросов = %d, want 2", got)
		}

		cancel()
		<-done
	})
}

func TestRunKeepsGoingAfterSourceFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = time.Hour
		source := &fakeSource{err: errors.New("ЦБ недоступен")}
		s := syncer.New(source, &fakeStore{}, time.Now)
		ctx, cancel := context.WithCancel(t.Context())
		done := runInBackground(ctx, s, interval)

		time.Sleep(2 * interval)
		synctest.Wait()

		if got := source.calls(); got != 3 {
			t.Errorf("запросов за два интервала = %d, want 3: старт и два тика", got)
		}

		cancel()
		<-done
	})
}

func TestRunStopsWhenContextIsCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := syncer.New(&fakeSource{}, &fakeStore{}, time.Now)
		ctx, cancel := context.WithCancel(t.Context())
		done := runInBackground(ctx, s, time.Hour)

		synctest.Wait()
		cancel()
		synctest.Wait()

		// Run вернулся сам, не дожидаясь тика: время в пузыре не сдвигалось.
		select {
		case <-done:
		default:
			t.Fatal("Run не вернулся после отмены контекста")
		}
	})
}

func runInBackground(ctx context.Context, s *syncer.Syncer, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx, interval)
	}()
	return done
}

func fixedNow() time.Time {
	return at(2026, time.December, 4, 12)
}

// at — момент в UTC: «сегодня» по Москве из него считает сам Syncer.
func at(year int, month time.Month, day, hour int) time.Time {
	return time.Date(year, month, day, hour, 0, 0, 0, time.UTC)
}

// Фейки с мьютексом: Run зовёт их из своей горутины, а тест читает из своей,
// и без синхронизации go test -race нашёл бы гонку.
type fakeSource struct {
	rates []rate.KeyRate
	err   error

	mu        sync.Mutex
	requested []string
}

func (f *fakeSource) KeyRates(_ context.Context, from, to rate.Date) ([]rate.KeyRate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requested = append(f.requested, from.String()+"…"+to.String())
	return f.rates, f.err
}

func (f *fakeSource) windows() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requested)
}

func (f *fakeSource) calls() int {
	return len(f.windows())
}

// fakeStore не обновляет latest при сохранении: каждый тест задаёт
// состояние базы сам, а тесты Run проверяют только тики.
type fakeStore struct {
	latest    rate.Date
	latestErr error
	changed   int64
	saveErr   error

	mu    sync.Mutex
	saves [][]rate.KeyRate
}

func (f *fakeStore) LatestKeyRateDate(context.Context) (rate.Date, error) {
	return f.latest, f.latestErr
}

func (f *fakeStore) SaveKeyRates(_ context.Context, rates []rate.KeyRate) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return 0, f.saveErr
	}
	f.saves = append(f.saves, rates)
	return f.changed, nil
}

func (f *fakeStore) saved() [][]rate.KeyRate {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.saves)
}

func keyRate(t *testing.T, date, value string) rate.KeyRate {
	t.Helper()
	v, err := rate.ParseRate(value)
	if err != nil {
		t.Fatal(err)
	}
	return rate.KeyRate{Date: mustDate(t, date), Value: v}
}

func mustDate(t *testing.T, s string) rate.Date {
	t.Helper()
	d, err := rate.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
