// Package problem пишет ошибки в формате RFC 9457 Problem Details — тот же
// контракт, что у PHP (дизайн 5 и 9.2): фронт разбирает ошибки всех сервисов
// за nginx одним toApiError. Не зависит от chi: подходит любому http.Handler.
package problem

import (
	"encoding/json"
	"net/http"
)

// ContentType — тип тела ошибки по RFC 9457.
const ContentType = "application/problem+json"

// body — поля и их порядок как у ProblemDetails в PHP. violations (422) нет:
// параметров у API rate нет, проверять нечего. Добавим вместе с первым
// эндпоинтом, которому они понадобятся, а не заранее.
type body struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
}

// Write отвечает ошибкой без своего типа: type — about:blank, title — текст
// статуса, как требует RFC 9457. Подробностей нет намеренно: текст ошибки
// может содержать SQL и адреса, его место — в логе, а не в ответе.
func Write(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", ContentType)
	w.WriteHeader(status)

	// Ошибку записи не обрабатываем: заголовки уже ушли, сообщить клиенту
	// нечем, а оборванное соединение — его забота, не сервера.
	_ = json.NewEncoder(w).Encode(body{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
	})
}
