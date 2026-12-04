// Package cbr — клиент SOAP-сервисов Банка России. Переводит ответы ЦБ
// в типы пакета rate, наружу условные даты и строки ЦБ не выходят.
package cbr

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"economist/rates/internal/rate"
)

// DefaultBaseURL — адрес ЦБ. В тестах подменяется адресом httptest.Server.
const DefaultBaseURL = "https://www.cbr.ru"

// DefaultTimeout с запасом: ЦБ отвечает за 40–80 мс, полная история
// ключевой ставки (~200 КБ) — тоже быстро (проверено 2026-11-20).
const DefaultTimeout = 10 * time.Second

// Полная история ключевой ставки ~200 КБ. Предел нужен, чтобы сломанный
// или подменённый ответ не съел память процесса, где живёт и API.
const maxResponseSize = 10 << 20

const (
	depositPath = "/secinfo/secinfo.asmx"
	keyRatePath = "/DailyInfoWebServ/DailyInfo.asmx"
	soapNS      = "http://web.cbr.ru/"
)

// Client обращается к ЦБ. Таймаут ставит сам, на каждый запрос: вызывающий
// не может его забыть, а отмена ctx (остановка сервиса) прерывает запрос сразу.
type Client struct {
	http    *http.Client
	baseURL string
	timeout time.Duration
}

// NewClient без Timeout у http.Client: срок задаёт context, двум механизмам
// незачем спорить, какой сработал первым.
func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{http: &http.Client{}, baseURL: strings.TrimSuffix(baseURL, "/"), timeout: timeout}
}

// KeyRates возвращает ключевые ставки за [from, to] по возрастанию даты.
// ЦБ присылает их от новых к старым; на порядок источника не полагаемся.
func (c *Client) KeyRates(ctx context.Context, from, to rate.Date) ([]rate.KeyRate, error) {
	var env envelope[keyRateResponse]
	params := fmt.Sprintf("<fromDate>%s</fromDate><ToDate>%s</ToDate>", soapDate(from), soapDate(to))
	if err := c.call(ctx, keyRatePath, "KeyRateXML", params, &env); err != nil {
		return nil, err
	}

	rates := make([]rate.KeyRate, 0, len(env.Body.Result.Records))
	for _, rec := range env.Body.Result.Records {
		kr, err := rec.toKeyRate()
		if err != nil {
			return nil, fmt.Errorf("KeyRateXML: %w", err)
		}
		rates = append(rates, kr)
	}
	slices.SortFunc(rates, func(a, b rate.KeyRate) int { return a.Date.Compare(b.Date) })

	return rates, nil
}

// DepositRates возвращает ставки по вкладам за периоды, которые пересекаются
// с [from, to], по возрастанию начала периода.
//
// Фильтр ЦБ работает по условной дате D0 (день = номер декады), а не по
// настоящей: запрос «15–31 октября» вернул бы пусто. Поэтому просим у ЦБ
// весь месяц from (D0 с 1-го числа), а лишние декады отсекаем сами.
// Пустой ответ — не ошибка: так ЦБ отвечает на период без данных.
func (c *Client) DepositRates(ctx context.Context, from, to rate.Date) ([]rate.DepositRate, error) {
	monthStart, err := rate.NewDate(from.Year(), from.Month(), 1)
	if err != nil {
		return nil, err
	}

	var env envelope[depositResponse]
	params := fmt.Sprintf("<DateFrom>%s</DateFrom><DateTo>%s</DateTo>", soapDate(monthStart), soapDate(to))
	if err := c.call(ctx, depositPath, "AvgprocstavXML", params, &env); err != nil {
		return nil, err
	}

	rates := make([]rate.DepositRate, 0, len(env.Body.Result.Records))
	for _, rec := range env.Body.Result.Records {
		dr, err := rec.toDepositRate()
		if err != nil {
			return nil, fmt.Errorf("AvgprocstavXML: %w", err)
		}
		// Пересечение [start, end) с [from, to]: начался не позже to и закончился после from.
		if dr.PeriodStart.Compare(to) <= 0 && dr.PeriodEnd.Compare(from) > 0 {
			rates = append(rates, dr)
		}
	}
	slices.SortFunc(rates, func(a, b rate.DepositRate) int { return a.PeriodStart.Compare(b.PeriodStart) })

	return rates, nil
}

// call отправляет SOAP 1.1 запрос и разбирает ответ в out.
//
// Отказ — любой код, кроме 200. На неверный параметр ЦБ отвечает не SOAP Fault,
// а HTML-страницей сайта с кодом 500 (проверено 2026-12-03, testdata/error500.html),
// поэтому Fault разбираем только для текста ошибки, если он всё-таки пришёл.
func (c *Client) call(ctx context.Context, path, method, params string, out faulter) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	// Параметры — только даты, которые форматируем сами, поэтому
	// экранировать нечего и шаблон из text/template не нужен.
	payload := `<?xml version="1.0" encoding="utf-8"?>` +
		`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body>` +
		`<` + method + ` xmlns="` + soapNS + `">` + params + `</` + method + `>` +
		`</soap:Body></soap:Envelope>`

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(payload))
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", `"`+soapNS+method+`"`)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer func() { _ = resp.Body.Close() }()

	// +1 байт, чтобы отличить ответ ровно на пределе от обрезанного.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return fmt.Errorf("%s: read response: %w", method, err)
	}
	if len(body) > maxResponseSize {
		return fmt.Errorf("%s: response larger than %d bytes", method, maxResponseSize)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d%s", method, resp.StatusCode, faultDetail(body))
	}

	if err := xml.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%s: parse response: %w", method, err)
	}
	if f := out.fault(); f != nil {
		return fmt.Errorf("%s: SOAP fault: %s", method, f.String)
	}
	if out.resultName() == "" {
		return fmt.Errorf("%s: %w", method, errNoResult)
	}

	return nil
}

var errNoResult = errors.New("response has no result element")

func faultDetail(body []byte) string {
	var env envelope[anyResult]
	if xml.Unmarshal(body, &env) != nil || env.Body.Fault == nil {
		return ""
	}

	return ": " + env.Body.Fault.String
}

// soapDate — формат xs:dateTime без пояса, как в проверенных запросах к ЦБ.
func soapDate(d rate.Date) string {
	return d.String() + "T00:00:00"
}

// datePart берёт YYYY-MM-DD из 2026-10-01T00:00:00+03:00. Через time.Parse
// с поясом нельзя: у старых записей +04:00, у новых +03:00, и перевод
// в общий пояс сдвинул бы дату на сутки.
func datePart(s string) (rate.Date, error) {
	if len(s) < 10 || (len(s) > 10 && s[10] != 'T') {
		return rate.Date{}, fmt.Errorf("unexpected date %q", s)
	}

	return rate.ParseDate(s[:10])
}
