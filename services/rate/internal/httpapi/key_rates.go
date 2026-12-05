package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"economist/rate/internal/problem"
	"economist/rate/internal/rate"
)

// KeyRateStore — то, что API нужно от хранилища. Объявлен здесь, у потребителя,
// как Source и Store у syncer: httpapi не импортирует storage, а тест
// обходится без базы. Реализует storage.Repository, связывает их main.
type KeyRateStore interface {
	AllKeyRates(ctx context.Context) ([]rate.KeyRate, error)
}

// keyRatesResponse — объект, а не голый массив: новое поле (например, время
// синхронизации) добавится без поломки фронта (дизайн 9.2). Отдельного
// «на какое число» нет: это дата последней точки, второе поле дублировало бы её.
type keyRatesResponse struct {
	Rates []keyRateJSON `json:"rates"`
}

// Ставка — строкой, как в PHP: rate.Rate без арифметики, float потерял бы
// точность.
type keyRateJSON struct {
	Date  string `json:"date"`
	Value string `json:"value"`
}

// listKeyRates отдаёт всю историю ключевой ставки по возрастанию даты.
// Параметров нет (дизайн 9.2), лишние в строке запроса игнорируются, как
// принято в HTTP API: ?from=... не ошибка, а просто не влияет на ответ.
func listKeyRates(store KeyRateStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rates, err := store.AllKeyRates(r.Context())
		if err != nil {
			slog.ErrorContext(r.Context(), "list key rates failed", "error", err)
			problem.Write(w, http.StatusInternalServerError)
			return
		}

		// make, а не var: пустая база — {"rates":[]}, а не {"rates":null},
		// фронту не нужно отличать null от пустого списка.
		resp := keyRatesResponse{Rates: make([]keyRateJSON, 0, len(rates))}
		for _, kr := range rates {
			resp.Rates = append(resp.Rates, keyRateJSON{Date: kr.Date.String(), Value: kr.Value.String()})
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}
}
