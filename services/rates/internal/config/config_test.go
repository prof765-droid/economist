package config_test

import (
	"errors"
	"testing"

	"economist/rates/internal/config"
)

const dsn = "postgres://rates:secret@postgres:5432/rates_db"

func TestLoad(t *testing.T) {
	tests := map[string]struct {
		env  map[string]string
		want config.Config
	}{
		"без адреса — адрес по умолчанию": {
			env:  map[string]string{"RATES_DATABASE_URL": dsn},
			want: config.Config{HTTPAddr: ":8080", DatabaseURL: dsn},
		},
		"пустой адрес — адрес по умолчанию": {
			env:  map[string]string{"RATES_HTTP_ADDR": "", "RATES_DATABASE_URL": dsn},
			want: config.Config{HTTPAddr: ":8080", DatabaseURL: dsn},
		},
		"адрес из окружения": {
			env:  map[string]string{"RATES_HTTP_ADDR": "127.0.0.1:9000", "RATES_DATABASE_URL": dsn},
			want: config.Config{HTTPAddr: "127.0.0.1:9000", DatabaseURL: dsn},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := config.Load(lookupIn(tt.env))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	tests := map[string]map[string]string{
		"переменной нет":    {},
		"переменная пустая": {"RATES_DATABASE_URL": ""},
	}

	for name, env := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := config.Load(lookupIn(env))
			if !errors.Is(err, config.ErrDatabaseURLMissing) {
				t.Errorf("Load() error = %v, want %v", err, config.ErrDatabaseURLMissing)
			}
		})
	}
}

func lookupIn(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
}
