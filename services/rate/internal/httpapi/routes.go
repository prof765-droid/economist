// Package httpapi — HTTP-слой сервиса: маршруты, обработчики и сервер.
package httpapi

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"economist/rate/internal/problem"
)

// Методы, которые проверяем для заголовка Allow у 405. CONNECT и TRACE
// не нужны: таких маршрутов у нас нет и не будет.
var allowCandidates = []string{
	http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
	http.MethodPatch, http.MethodDelete, http.MethodOptions,
}

// NewRouter — единственное место, где код знает про chi (дизайн 9.2):
// обработчики — обычные http.HandlerFunc, поэтому роутер можно заменить,
// не трогая их.
func NewRouter(keyRates KeyRateStore) http.Handler {
	r := chi.NewRouter()
	r.Use(recoverer)

	// По умолчанию chi отвечает на 404 текстом, а на 405 пустым телом,
	// поэтому подменяем оба штатными методами, без правки библиотеки.
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		problem.Write(w, http.StatusNotFound)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		// Свой обработчик 405 теряет заголовок Allow: chi ставит его только
		// в стандартном, а список методов не отдаёт. RFC 9110 требует Allow
		// в каждом 405 (PHP его отдаёт), поэтому собираем список сами через
		// r.Match. Отвергнуто: обернуть стандартный обработчик и подменить
		// тело — перехват ResponseWriter ради одного заголовка.
		var allowed []string
		for _, m := range allowCandidates {
			if r.Match(chi.NewRouteContext(), m, req.URL.Path) {
				allowed = append(allowed, m)
			}
		}
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		problem.Write(w, http.StatusMethodNotAllowed)
	})

	// Путь полный, с /api/rate: nginx передаёт URI без изменений,
	// а срезать префикс в nginx значило бы держать маршрут в двух местах.
	r.Get("/api/rate/health", health)
	// list — коллекция, /{id} — один элемент (решение пользователя, дизайн 9.2).
	r.Get("/api/rate/list", listKeyRates(keyRates))

	return r
}
