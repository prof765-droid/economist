// Package config читает настройки сервиса из переменных окружения.
package config

import "errors"

// Config — настройки процесса. Добавляются по мере появления:
// период синхронизации — в фиче 25.
type Config struct {
	HTTPAddr    string
	DatabaseURL string
}

const defaultHTTPAddr = ":8080"

// ErrDatabaseURLMissing — нет RATES_DATABASE_URL. Значения по умолчанию у DSN
// нет: в нём пароль, и тихо подключиться не к той базе хуже, чем упасть при старте.
var ErrDatabaseURLMissing = errors.New("RATES_DATABASE_URL is not set")

// Load принимает функцию поиска вместо прямого os.LookupEnv, чтобы тест
// не менял окружение процесса: os.Setenv в тестах ломает параллельный запуск.
func Load(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{HTTPAddr: defaultHTTPAddr}

	if addr, ok := lookup("RATES_HTTP_ADDR"); ok && addr != "" {
		cfg.HTTPAddr = addr
	}

	url, ok := lookup("RATES_DATABASE_URL")
	if !ok || url == "" {
		return Config{}, ErrDatabaseURLMissing
	}
	cfg.DatabaseURL = url

	return cfg, nil
}
