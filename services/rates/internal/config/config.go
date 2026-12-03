// Package config читает настройки сервиса из переменных окружения.
package config

// Config — настройки процесса. Добавляются по мере появления: БД — в фиче 24,
// период синхронизации — в фиче 25.
type Config struct {
	HTTPAddr string
}

const defaultHTTPAddr = ":8080"

// Load принимает функцию поиска вместо прямого os.LookupEnv, чтобы тест
// не менял окружение процесса: os.Setenv в тестах ломает параллельный запуск.
func Load(lookup func(string) (string, bool)) Config {
	cfg := Config{HTTPAddr: defaultHTTPAddr}

	if addr, ok := lookup("RATES_HTTP_ADDR"); ok && addr != "" {
		cfg.HTTPAddr = addr
	}

	return cfg
}
