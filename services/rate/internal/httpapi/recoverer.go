package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"

	"economist/rate/internal/problem"
)

// recoverer заменяет middleware.Recoverer из chi: тот отвечает пустым 500
// и печатает стек текстом в stderr мимо slog. Наш отвечает Problem Details,
// как ExceptionListener в PHP, а стек пишет в JSON-лог полем (дизайн 9.2).
// Без recover паника тоже не уронит процесс — net/http ловит её сам, — но
// клиент получит оборванное соединение вместо ответа.
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			// ErrAbortHandler — штатный способ прервать ответ (так делает
			// httputil.ReverseProxy): это не сбой, его не логируем и не глотаем.
			if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(rec)
			}

			slog.ErrorContext(r.Context(), "panic in handler",
				"panic", rec, "method", r.Method, "path", r.URL.Path, "stack", string(debug.Stack()))
			// Если обработчик уже начал ответ, статус не поменять: net/http
			// проигнорирует WriteHeader и допишет тело к начатому. Это редкий
			// случай, и лог о нём уже есть.
			problem.Write(w, http.StatusInternalServerError)
		}()

		next.ServeHTTP(w, r)
	})
}
