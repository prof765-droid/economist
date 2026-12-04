package cbr_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"economist/rates/internal/cbr"
	"economist/rates/internal/rate"
)

// Ответы в testdata/ получены от настоящего ЦБ и скопированы байт в байт
// (docs/03, приложение). Сам ЦБ в тестах не вызываем: тесты не должны
// зависеть от сети и от того, что ЦБ опубликует завтра.

func TestDepositRatesConvertsDecadesToPeriods(t *testing.T) {
	srv := serveFile(t, http.StatusOK, "testdata/month.xml")
	client := cbr.NewClient(srv.URL, time.Second)

	got, err := client.DepositRates(t.Context(), date(t, "2026-10-01"), date(t, "2026-11-20"))
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"[2026-10-01, 2026-10-11) 13.0550",
		"[2026-10-11, 2026-10-21) 13.0550",
		"[2026-10-21, 2026-11-01) 13.0850",
		"[2026-11-01, 2026-11-11) 13.3050",
	}
	assertLines(t, depositLines(got), want)
}

// ЦБ фильтрует по условной дате D0, поэтому клиент просит весь месяц,
// а декады вне [from, to] отсекает сам.
func TestDepositRatesRequestsWholeMonthAndKeepsOverlappingPeriods(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		writeFile(t, w, "testdata/month.xml")
	}))
	t.Cleanup(srv.Close)

	got, err := cbr.NewClient(srv.URL, time.Second).
		DepositRates(t.Context(), date(t, "2026-10-15"), date(t, "2026-10-20"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(body, "<DateFrom>2026-10-01T00:00:00</DateFrom><DateTo>2026-10-20T00:00:00</DateTo>") {
		t.Errorf("тело запроса = %s, want DateFrom с 1-го числа месяца", body)
	}
	assertLines(t, depositLines(got), []string{"[2026-10-11, 2026-10-21) 13.0550"})
}

func TestDepositRatesEmptyPeriodIsNotError(t *testing.T) {
	srv := serveFile(t, http.StatusOK, "testdata/empty.xml")

	got, err := cbr.NewClient(srv.URL, time.Second).
		DepositRates(t.Context(), date(t, "2026-11-15"), date(t, "2026-11-16"))
	if err != nil {
		t.Fatalf("DepositRates() = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Errorf("DepositRates() = %v, want empty", got)
	}
}

func TestKeyRatesSortedByDateAscending(t *testing.T) {
	srv := serveFile(t, http.StatusOK, "testdata/key.xml")

	got, err := cbr.NewClient(srv.URL, time.Second).
		KeyRates(t.Context(), date(t, "2026-09-01"), date(t, "2026-11-20"))
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 58 {
		t.Fatalf("len = %d, want 58", len(got))
	}
	first, last := got[0], got[len(got)-1]
	if first.Date.String() != "2026-09-01" || last.Date.String() != "2026-11-20" {
		t.Errorf("первая %s, последняя %s, want 2026-09-01 и 2026-11-20", first.Date, last.Date)
	}
	if first.Value.String() != "14.0000" {
		t.Errorf("ставка = %s, want 14.0000", first.Value)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Date.Compare(got[i].Date) >= 0 {
			t.Fatalf("порядок нарушен: %s перед %s", got[i-1].Date, got[i].Date)
		}
	}
}

func TestSendsSoapRequest(t *testing.T) {
	tests := map[string]struct {
		call       func(ctx context.Context, c *cbr.Client, from, to rate.Date) error
		from, to   string
		path       string
		soapAction string
		params     string
	}{
		"ключевая ставка": {
			call: func(ctx context.Context, c *cbr.Client, from, to rate.Date) error {
				_, err := c.KeyRates(ctx, from, to)
				return err
			},
			from:       "2026-09-01",
			to:         "2026-11-20",
			path:       "/DailyInfoWebServ/DailyInfo.asmx",
			soapAction: `"http://web.cbr.ru/KeyRateXML"`,
			params:     "<fromDate>2026-09-01T00:00:00</fromDate><ToDate>2026-11-20T00:00:00</ToDate>",
		},
		"ставка по вкладам": {
			call: func(ctx context.Context, c *cbr.Client, from, to rate.Date) error {
				_, err := c.DepositRates(ctx, from, to)
				return err
			},
			from:       "2026-10-01",
			to:         "2026-11-20",
			path:       "/secinfo/secinfo.asmx",
			soapAction: `"http://web.cbr.ru/AvgprocstavXML"`,
			params:     "<DateFrom>2026-10-01T00:00:00</DateFrom><DateTo>2026-11-20T00:00:00</DateTo>",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got *http.Request
			var body string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				got, body = r, string(b)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			t.Cleanup(srv.Close)

			_ = tt.call(t.Context(), cbr.NewClient(srv.URL, time.Second), date(t, tt.from), date(t, tt.to))

			if got == nil {
				t.Fatal("запрос не дошёл до сервера")
			}
			if got.Method != http.MethodPost || got.URL.Path != tt.path {
				t.Errorf("запрос = %s %s, want POST %s", got.Method, got.URL.Path, tt.path)
			}
			if h := got.Header.Get("SOAPAction"); h != tt.soapAction {
				t.Errorf("SOAPAction = %s, want %s", h, tt.soapAction)
			}
			if h := got.Header.Get("Content-Type"); h != "text/xml; charset=utf-8" {
				t.Errorf("Content-Type = %s", h)
			}
			if !strings.Contains(body, tt.params) {
				t.Errorf("тело = %s, want параметры %s", body, tt.params)
			}
		})
	}
}

// Настоящий SOAP Fault от ЦБ получить не удалось (на ошибку он отдаёт HTML),
// поэтому этот ответ составлен по SOAP 1.1 вручную.
const soapFault = `<?xml version="1.0" encoding="utf-8"?><soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><soap:Fault><faultcode>soap:Server</faultcode><faultstring>Server was unable to process request.</faultstring></soap:Fault></soap:Body></soap:Envelope>`

func TestFailures(t *testing.T) {
	tests := map[string]struct {
		status  int
		body    string
		wantErr string
	}{
		"HTML-страница ЦБ с кодом 500": {
			status: http.StatusInternalServerError, body: readFile(t, "testdata/error500.html"), wantErr: "HTTP 500",
		},
		"SOAP Fault с кодом 500": {
			status: http.StatusInternalServerError, body: soapFault, wantErr: "HTTP 500: Server was unable to process request.",
		},
		"SOAP Fault с кодом 200": {
			status: http.StatusOK, body: soapFault, wantErr: "SOAP fault: Server was unable to process request.",
		},
		"HTML с кодом 200": {
			status: http.StatusOK, body: readFile(t, "testdata/error500.html"), wantErr: "parse response",
		},
		"ответ другого метода": {
			status: http.StatusOK, body: readFile(t, "testdata/key.xml"), wantErr: "parse response",
		},
		"пустой Body": {
			status:  http.StatusOK,
			body:    `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body></soap:Body></soap:Envelope>`,
			wantErr: "no result element",
		},
		"ставка в неожиданном формате": {
			status:  http.StatusOK,
			body:    strings.Replace(readFile(t, "testdata/month.xml"), "13.3050", "13,3050", 1),
			wantErr: `parse rate "13,3050"`,
		},
		"декада вне 1–3": {
			status:  http.StatusOK,
			body:    strings.Replace(readFile(t, "testdata/month.xml"), "2026-11-01T", "2026-11-04T", 1),
			wantErr: "decade 4",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(srv.Close)

			_, err := cbr.NewClient(srv.URL, time.Second).
				DepositRates(t.Context(), date(t, "2026-10-01"), date(t, "2026-11-20"))

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want содержащую %q", err, tt.wantErr)
			}
		})
	}
}

// ЦБ завис: клиент сам обрывает запрос по таймауту, не дожидаясь ответа.
func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(hangingHandler())
	t.Cleanup(srv.Close)

	_, err := cbr.NewClient(srv.URL, 50*time.Millisecond).
		KeyRates(t.Context(), date(t, "2026-09-01"), date(t, "2026-11-20"))

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
}

// Остановка сервиса отменяет ctx: запрос к ЦБ прерывается сразу, а не по таймауту.
func TestCancelledContextAbortsRequest(t *testing.T) {
	srv := httptest.NewServer(hangingHandler())
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := cbr.NewClient(srv.URL, time.Minute).
		KeyRates(ctx, date(t, "2026-09-01"), date(t, "2026-11-20"))

	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// hangingHandler изображает зависший ЦБ. Тело читаем до конца: только после
// этого сервер следит за соединением и отменяет r.Context() при разрыве.
// Без чтения обработчик не узнает, что клиент ушёл, и srv.Close зависнет.
func hangingHandler() http.Handler {
	return http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	})
}

func serveFile(t *testing.T, status int, path string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		writeFile(t, w, path)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func writeFile(t *testing.T, w io.Writer, path string) {
	t.Helper()
	_, _ = io.WriteString(w, readFile(t, path))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func date(t *testing.T, s string) rate.Date {
	t.Helper()
	d, err := rate.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func depositLines(rates []rate.DepositRate) []string {
	lines := make([]string, 0, len(rates))
	for _, r := range rates {
		lines = append(lines, "["+r.PeriodStart.String()+", "+r.PeriodEnd.String()+") "+r.Value.String())
	}

	return lines
}

func assertLines(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
