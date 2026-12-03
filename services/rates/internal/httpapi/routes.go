// Package httpapi — HTTP-слой сервиса: маршруты, обработчики и сервер.
package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// NewRouter — единственное место, где код знает про chi (дизайн 9.2):
// обработчики — обычные http.HandlerFunc, поэтому роутер можно заменить,
// не трогая их.
func NewRouter() http.Handler {
	r := chi.NewRouter()

	// Путь полный, с /api/rates: nginx передаёт URI без изменений,
	// а срезать префикс в nginx значило бы держать маршрут в двух местах.
	r.Get("/api/rates/health", health)

	return r
}
