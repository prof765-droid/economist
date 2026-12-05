// Package syncer переносит ключевую ставку из ЦБ в базу (дизайн 9.2, фича 25).
// Ни ЦБ, ни базу пакет не знает: работает через свои интерфейсы Source и Store,
// а настоящие cbr.Client и storage.Repository подставляет main.
package syncer

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"economist/rate/internal/rate"
)

// Source — откуда берутся ставки. Интерфейс объявлен здесь, у потребителя,
// а не в cbr: так принято в Go, и syncer не импортирует клиент ЦБ. В тестах
// вместо ЦБ — простая структура, без httptest.Server.
type Source interface {
	KeyRates(ctx context.Context, from, to rate.Date) ([]rate.KeyRate, error)
}

// Store — куда ставки сохраняются. Повторное сохранение тех же данных
// ничего не меняет (upsert в storage), поэтому пересечение периодов
// после сбоя безвредно.
type Store interface {
	// LatestKeyRateDate возвращает нулевую дату, если ставок ещё нет.
	LatestKeyRateDate(ctx context.Context) (rate.Date, error)
	SaveKeyRates(ctx context.Context, rates []rate.KeyRate) (int64, error)
}

// moscow — пояс ЦБ: его даты — московские календарные дни. FixedZone,
// а не time.LoadLocation("Europe/Moscow"): в образе Alpine нет базы
// часовых поясов, а переходов на летнее время в Москве нет с 2014 года.
// В UTC с 00:00 до 03:00 по Москве было бы ещё «вчера», и запись
// за сегодняшний день попала бы в период только на следующем тике.
var moscow = time.FixedZone("MSK", 3*60*60)

// Syncer — одна операция «догрузить из ЦБ то, чего нет в базе».
type Syncer struct {
	source Source
	store  Store
	now    func() time.Time
}

// New принимает now функцией, а не зовёт time.Now сам: тест задаёт «сегодня»
// и проверяет период без зависимости от дня запуска (аналог MockClock в PHP).
func New(source Source, store Store, now func() time.Time) *Syncer {
	return &Syncer{source: source, store: store, now: now}
}

// Sync догружает ключевую ставку, которой ещё нет в базе (дизайн 9.2):
//   - ставка на сегодня уже есть — в ЦБ не ходим;
//   - база пуста (первый запуск) — берём год;
//   - иначе — со дня после последней записи по сегодня. В обычный день это
//     одно «сегодня», а после простоя период сам закрывает пропущенные дни.
//
// Правило одно на старте и на каждом тике: отдельного режима «первый запуск»
// нет. Исправления ЦБ задним числом не подтягиваются — решение пользователя:
// ключевую ставку объявляют заранее, исправлений не бывает на практике.
// Возвращает число добавленных и изменённых строк.
func (s *Syncer) Sync(ctx context.Context) (int64, error) {
	today := s.now().In(moscow)
	todayDate, err := dateOf(today)
	if err != nil {
		return 0, err
	}

	latest, err := s.store.LatestKeyRateDate(ctx)
	if err != nil {
		return 0, fmt.Errorf("sync key rates: %w", err)
	}
	// >= , а не ==: если ЦБ когда-нибудь опубликует ставку на будущую дату,
	// «сегодня» уже покрыто и ходить незачем.
	if !latest.IsZero() && latest.Compare(todayDate) >= 0 {
		slog.InfoContext(ctx, "key rates up to date", "latest", latest.String())
		return 0, nil
	}

	from, err := s.from(today, latest)
	if err != nil {
		return 0, err
	}

	rates, err := s.source.KeyRates(ctx, from, todayDate)
	if err != nil {
		return 0, fmt.Errorf("sync key rates: %w", err)
	}

	// Пустой ответ — обычное дело: в выходные и праздники ЦБ ставку
	// не публикует. Это не ошибка, и в базу идти не с чем.
	var changed int64
	if len(rates) > 0 {
		changed, err = s.store.SaveKeyRates(ctx, rates)
		if err != nil {
			return 0, fmt.Errorf("sync key rates: %w", err)
		}
	}

	slog.InfoContext(ctx, "key rates synced",
		"from", from.String(), "to", todayDate.String(), "received", len(rates), "changed", changed)

	return changed, nil
}

// Run синхронизирует сразу при старте, затем раз в interval, пока не отменён ctx.
// Ошибка одного прохода не останавливает цикл: ЦБ бывает недоступен, а API
// продолжает отдавать то, что уже в базе. Отдельного повтора после сбоя нет —
// повтор и есть следующий тик (план 03: два режима ради того же результата).
func (s *Syncer) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		// Ошибку при остановке сервиса не логируем: запрос прервала отмена
		// ctx, а не ЦБ, и запись «sync failed» при каждом docker compose stop
		// только сбивала бы с толку.
		if _, err := s.Sync(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "key rates sync failed", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// from — начало периода: для пустой базы — год назад, иначе — день после
// последней записи, как бы давно она ни была (решение пользователя, фича 26,
// дизайн 9.2). Так долгий простой не оставляет дыры: после двух лет без
// запуска догрузятся оба года — ~500 записей, ~30 КБ, ЦБ отдаёт их за
// полсекунды. Отвергнуто: ограничение «не раньше года назад» (фича 25) —
// экономило копейки, а промежуток между старыми данными и последним годом
// не закрывался никогда.
// Арифметика на time.Time, а не на rate.Date: у Date её нет, а AddDate
// сам переносит 31 января + 1 день в 1 февраля и 29 февраля − год в 1 марта.
func (s *Syncer) from(today time.Time, latest rate.Date) (rate.Date, error) {
	if latest.IsZero() {
		return dateOf(today.AddDate(-1, 0, 0))
	}

	next := time.Date(latest.Year(), latest.Month(), latest.Day(), 0, 0, 0, 0, moscow).AddDate(0, 0, 1)
	return dateOf(next)
}

// dateOf берёт календарную дату из t в его собственном поясе. Ошибки на деле
// не бывает: time.Time всегда содержит существующую дату. Но rate.NewDate
// её возвращает, и глотать её молча хуже, чем передать наверх.
func dateOf(t time.Time) (rate.Date, error) {
	year, month, day := t.Date()
	return rate.NewDate(year, month, day)
}
