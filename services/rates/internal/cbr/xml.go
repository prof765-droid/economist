package cbr

import (
	"encoding/xml"
	"fmt"

	"economist/rates/internal/rate"
)

// result — ответ метода внутри Body. name пуст, если элемента ответа не было.
type result interface {
	name() string
}

// envelope — SOAP-конверт с ответом метода R. XMLName с пространством имён:
// HTML-страница с кодом 200 (например, заглушка на время работ) не разберётся
// как пустой ответ, а даст ошибку «expected element type <Envelope>».
type envelope[R result] struct {
	XMLName xml.Name `xml:"http://schemas.xmlsoap.org/soap/envelope/ Envelope"`
	Body    struct {
		Fault *soapFault `xml:"Fault"`
		// ,any — первый элемент Body, кроме Fault. Имя проверяет XMLName внутри R,
		// поэтому ответ другого метода — ошибка, а не тихий пустой список.
		Result R `xml:",any"`
	} `xml:"Body"`
}

type soapFault struct {
	String string `xml:"faultstring"`
}

// faulter позволяет call проверить Fault и наличие ответа, не зная R.
type faulter interface {
	fault() *soapFault
	resultName() string
}

func (e *envelope[R]) fault() *soapFault { return e.Body.Fault }

func (e *envelope[R]) resultName() string { return e.Body.Result.name() }

// anyResult принимает ответ любого метода: нужен, чтобы достать Fault
// из ответа с ошибкой, когда неважно, какой метод вызывали.
type anyResult struct {
	XMLName xml.Name
}

func (r anyResult) name() string { return r.XMLName.Local }

type keyRateResponse struct {
	XMLName xml.Name    `xml:"KeyRateXMLResponse"`
	Records []keyRecord `xml:"KeyRateXMLResult>KeyRate>KR"`
}

func (r keyRateResponse) name() string { return r.XMLName.Local }

type keyRecord struct {
	Date  string `xml:"DT"`
	Value string `xml:"Rate"`
}

func (r keyRecord) toKeyRate() (rate.KeyRate, error) {
	date, err := datePart(r.Date)
	if err != nil {
		return rate.KeyRate{}, err
	}
	value, err := rate.ParseRate(r.Value)
	if err != nil {
		return rate.KeyRate{}, fmt.Errorf("key rate on %s: %w", date, err)
	}

	return rate.KeyRate{Date: date, Value: value}, nil
}

type depositResponse struct {
	XMLName xml.Name        `xml:"AvgprocstavXMLResponse"`
	Records []depositRecord `xml:"AvgprocstavXMLResult>Avgprocstav>AP"`
}

func (r depositResponse) name() string { return r.XMLName.Local }

type depositRecord struct {
	D0    string `xml:"D0"`
	Value string `xml:"Val"`
}

func (r depositRecord) toDepositRate() (rate.DepositRate, error) {
	start, end, err := decadePeriod(r.D0)
	if err != nil {
		return rate.DepositRate{}, err
	}
	value, err := rate.ParseRate(r.Value)
	if err != nil {
		return rate.DepositRate{}, fmt.Errorf("deposit rate for %s: %w", start, err)
	}

	return rate.DepositRate{PeriodStart: start, PeriodEnd: end, Value: value}, nil
}

// decadePeriod переводит условную дату ЦБ в интервал [start, end).
// D0 — не дата: день месяца равен номеру декады (01, 02, 03). Декада 1 —
// с 1-го по 10-е, 2 — с 11-го по 20-е, 3 — с 21-го до конца месяца, поэтому
// её конец — 1-е число следующего месяца, а не 31-е: длина месяца и
// високосный год перестают иметь значение (дизайн 9.2).
func decadePeriod(d0 string) (start, end rate.Date, err error) {
	date, err := datePart(d0)
	if err != nil {
		return rate.Date{}, rate.Date{}, err
	}

	y, m := date.Year(), date.Month()
	// NewDate не вернёт ошибку для 1, 11 и 21 числа: такие дни есть в любом месяце.
	switch date.Day() {
	case 1:
		start, _ = rate.NewDate(y, m, 1)
		end, _ = rate.NewDate(y, m, 11)
	case 2:
		start, _ = rate.NewDate(y, m, 11)
		end, _ = rate.NewDate(y, m, 21)
	case 3:
		start, _ = rate.NewDate(y, m, 21)
		end = start.StartOfNextMonth()
	default:
		return rate.Date{}, rate.Date{}, fmt.Errorf("D0 %q: decade %d is not 1-3", d0, date.Day())
	}

	return start, end, nil
}
