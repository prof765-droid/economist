package httpapi

import "net/http"

// health отвечает «процесс жив». Проверку БД не добавляем: базы пока нет,
// а readiness появится вместе с pgxpool в фиче 24.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
}
