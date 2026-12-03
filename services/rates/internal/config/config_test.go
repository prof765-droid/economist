package config_test

import (
	"testing"

	"economist/rates/internal/config"
)

func TestLoad(t *testing.T) {
	tests := map[string]struct {
		env  map[string]string
		want config.Config
	}{
		"без переменных — значение по умолчанию": {
			env:  map[string]string{},
			want: config.Config{HTTPAddr: ":8080"},
		},
		"пустая переменная — значение по умолчанию": {
			env:  map[string]string{"RATES_HTTP_ADDR": ""},
			want: config.Config{HTTPAddr: ":8080"},
		},
		"адрес из окружения": {
			env:  map[string]string{"RATES_HTTP_ADDR": "127.0.0.1:9000"},
			want: config.Config{HTTPAddr: "127.0.0.1:9000"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			lookup := func(key string) (string, bool) {
				value, ok := tt.env[key]
				return value, ok
			}

			if got := config.Load(lookup); got != tt.want {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
