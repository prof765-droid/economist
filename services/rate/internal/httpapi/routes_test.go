package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"economist/rate/internal/httpapi"
	"economist/rate/internal/rate"
)

// stubStore отдаёт заранее заданное: API проверяем без базы, SQL проверяют
// тесты storage. panics — чтобы проверить recoverer на настоящем маршруте.
type stubStore struct {
	rates  []rate.KeyRate
	err    error
	panics bool
}

func (s stubStore) AllKeyRates(context.Context) ([]rate.KeyRate, error) {
	if s.panics {
		panic("сбой в хранилище")
	}
	return s.rates, s.err
}

func serve(t *testing.T, store httpapi.KeyRateStore, method, target string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	httpapi.NewRouter(store).ServeHTTP(rec, req)

	return rec
}

func TestListReturnsAllKeyRates(t *testing.T) {
	store := stubStore{rates: []rate.KeyRate{
		keyRate(t, "2026-10-24", "16.5"),
		keyRate(t, "2026-10-27", "16"),
	}}

	// Лишний параметр не ошибка и не фильтр: API отдаёт всё (дизайн 9.2).
	rec := serve(t, store, http.MethodGet, "/api/rate/list?from=2026-10-27")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	// Строкой целиком: проверяем и имена полей, и что ставка — строка с 4 знаками.
	want := `{"rates":[{"date":"2026-10-24","value":"16.5000"},{"date":"2026-10-27","value":"16.0000"}]}` + "\n"
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestListOnEmptyStoreReturnsEmptyArray(t *testing.T) {
	rec := serve(t, stubStore{}, http.MethodGet, "/api/rate/list")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Body.String(); got != `{"rates":[]}`+"\n" {
		t.Errorf("body = %s, want пустой массив, а не null", got)
	}
}

func TestErrorsAreProblemDetails(t *testing.T) {
	tests := map[string]struct {
		store      stubStore
		method     string
		target     string
		wantStatus int
		wantTitle  string
	}{
		"неизвестный путь — 404": {
			method: http.MethodGet, target: "/api/rate/unknown",
			wantStatus: http.StatusNotFound, wantTitle: "Not Found",
		},
		"чужой метод — 405": {
			method: http.MethodPost, target: "/api/rate/list",
			wantStatus: http.StatusMethodNotAllowed, wantTitle: "Method Not Allowed",
		},
		"сбой хранилища — 500 без подробностей": {
			store:  stubStore{err: errors.New(`relation "key_rate" does not exist`)},
			method: http.MethodGet, target: "/api/rate/list",
			wantStatus: http.StatusInternalServerError, wantTitle: "Internal Server Error",
		},
		"паника в обработчике — 500, а не оборванное соединение": {
			store:  stubStore{panics: true},
			method: http.MethodGet, target: "/api/rate/list",
			wantStatus: http.StatusInternalServerError, wantTitle: "Internal Server Error",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := serve(t, tt.store, tt.method, tt.target)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}

			// Сравниваем всё тело: лишнее поле (например, текст ошибки с SQL) — тоже провал.
			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("тело не JSON: %q", rec.Body.String())
			}
			want := map[string]any{"type": "about:blank", "title": tt.wantTitle, "status": float64(tt.wantStatus)}
			if len(got) != len(want) || got["type"] != want["type"] || got["title"] != want["title"] || got["status"] != want["status"] {
				t.Errorf("body = %v, want %v", got, want)
			}
		})
	}
}

// RFC 9110 требует Allow в каждом 405; свой обработчик chi его теряет.
func TestMethodNotAllowedListsAllowedMethods(t *testing.T) {
	rec := serve(t, stubStore{}, http.MethodDelete, "/api/rate/list")

	if got := rec.Header().Get("Allow"); got != "GET" {
		t.Errorf("Allow = %q, want GET", got)
	}
}

func keyRate(t *testing.T, date, value string) rate.KeyRate {
	t.Helper()

	d, err := rate.ParseDate(date)
	if err != nil {
		t.Fatal(err)
	}
	v, err := rate.ParseRate(value)
	if err != nil {
		t.Fatal(err)
	}

	return rate.KeyRate{Date: d, Value: v}
}
