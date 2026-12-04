// Package config читает настройки сервиса из переменных окружения.
package config

import (
	"errors"
	"fmt"
	"time"
)

// Config — настройки процесса. Добавляются по мере появления.
type Config struct {
	HTTPAddr     string
	DatabaseURL  string
	SyncInterval time.Duration
}

const defaultHTTPAddr = ":8080"

// defaultSyncInterval — новая ставка появится в базе не позже чем через 3 часа,
// сбой ЦБ повторится сам на следующем тике (план 03, фича 25).
const defaultSyncInterval = 3 * time.Hour

// minSyncInterval защищает ЦБ от опечатки: "3s" вместо "3h" — это 1200 запросов
// в час к чужому сервису, который нас за это может и заблокировать.
const minSyncInterval = time.Minute

// ErrDatabaseURLMissing — нет RATES_DATABASE_URL. Значения по умолчанию у DSN
// нет: в нём пароль, и тихо подключиться не к той базе хуже, чем упасть при старте.
var ErrDatabaseURLMissing = errors.New("RATES_DATABASE_URL is not set")

// ErrSyncIntervalInvalid — RATES_SYNC_INTERVAL не разобран или меньше минуты.
// Ошибка, а не тихий откат к 3h: опечатка в настройке должна быть видна сразу.
var ErrSyncIntervalInvalid = errors.New("RATES_SYNC_INTERVAL must be a duration of at least 1m")

// Load принимает функцию поиска вместо прямого os.LookupEnv, чтобы тест
// не менял окружение процесса: os.Setenv в тестах ломает параллельный запуск.
func Load(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{HTTPAddr: defaultHTTPAddr, SyncInterval: defaultSyncInterval}

	if addr, ok := lookup("RATES_HTTP_ADDR"); ok && addr != "" {
		cfg.HTTPAddr = addr
	}

	url, ok := lookup("RATES_DATABASE_URL")
	if !ok || url == "" {
		return Config{}, ErrDatabaseURLMissing
	}
	cfg.DatabaseURL = url

	// Формат time.ParseDuration ("3h", "90m"), а не число секунд:
	// единица видна в самой настройке, и "3" не спутать с часами.
	if raw, ok := lookup("RATES_SYNC_INTERVAL"); ok && raw != "" {
		interval, err := time.ParseDuration(raw)
		if err != nil || interval < minSyncInterval {
			return Config{}, fmt.Errorf("%w: got %q", ErrSyncIntervalInvalid, raw)
		}
		cfg.SyncInterval = interval
	}

	return cfg, nil
}
