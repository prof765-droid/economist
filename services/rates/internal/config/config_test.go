package config_test

import (
	"errors"
	"testing"
	"time"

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
			want: config.Config{HTTPAddr: ":8080", DatabaseURL: dsn, SyncInterval: 3 * time.Hour},
		},
		"пустой адрес — адрес по умолчанию": {
			env:  map[string]string{"RATES_HTTP_ADDR": "", "RATES_DATABASE_URL": dsn},
			want: config.Config{HTTPAddr: ":8080", DatabaseURL: dsn, SyncInterval: 3 * time.Hour},
		},
		"адрес из окружения": {
			env:  map[string]string{"RATES_HTTP_ADDR": "127.0.0.1:9000", "RATES_DATABASE_URL": dsn},
			want: config.Config{HTTPAddr: "127.0.0.1:9000", DatabaseURL: dsn, SyncInterval: 3 * time.Hour},
		},
		"пустой период — период по умолчанию": {
			env:  map[string]string{"RATES_DATABASE_URL": dsn, "RATES_SYNC_INTERVAL": ""},
			want: config.Config{HTTPAddr: ":8080", DatabaseURL: dsn, SyncInterval: 3 * time.Hour},
		},
		"период из окружения": {
			env:  map[string]string{"RATES_DATABASE_URL": dsn, "RATES_SYNC_INTERVAL": "90m"},
			want: config.Config{HTTPAddr: ":8080", DatabaseURL: dsn, SyncInterval: 90 * time.Minute},
		},
		"период ровно минута": {
			env:  map[string]string{"RATES_DATABASE_URL": dsn, "RATES_SYNC_INTERVAL": "1m"},
			want: config.Config{HTTPAddr: ":8080", DatabaseURL: dsn, SyncInterval: time.Minute},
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

func TestLoadRejectsInvalidSyncInterval(t *testing.T) {
	tests := map[string]string{
		"не длительность":      "3",
		"опечатка в единице":   "3hours",
		"меньше минуты":        "59s",
		"ноль":                 "0s",
		"отрицательный период": "-3h",
	}

	for name, interval := range tests {
		t.Run(name, func(t *testing.T) {
			env := map[string]string{"RATES_DATABASE_URL": dsn, "RATES_SYNC_INTERVAL": interval}
			_, err := config.Load(lookupIn(env))
			if !errors.Is(err, config.ErrSyncIntervalInvalid) {
				t.Errorf("Load() error = %v, want %v", err, config.ErrSyncIntervalInvalid)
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
