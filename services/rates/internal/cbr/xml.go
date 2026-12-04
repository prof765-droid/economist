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
