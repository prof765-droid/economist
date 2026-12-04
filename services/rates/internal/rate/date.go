package rate

import (
	"fmt"
	"time"
)

const dateLayout = "2006-01-02"

// Date — календарная дата без времени и часового пояса. В стандартной
// библиотеке Go такого типа нет, а time.Time — всегда момент времени:
// 2026-10-11T00:00+03:00 в UTC уже 10-е число, и дата съезжает на сутки.
// Поэтому внутри всегда полночь UTC: время и пояс у всех дат одинаковые,
// остаётся только сама дата. Создать Date можно только через конструктор
// (дизайн 9.2, решение 2026-12-04). Отвергнуты голый time.Time (пояс
// протекает наружу) и строка (ни проверки, ни арифметики).
type Date struct {
	t time.Time
}

// ParseDate принимает только YYYY-MM-DD. time.Parse без пояса в формате
// возвращает UTC, а несуществующую дату (2026-02-30) отвергает сам.
func ParseDate(s string) (Date, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return Date{}, fmt.Errorf("parse date %q: %w", s, err)
	}

	return Date{t: t}, nil
}

// NewDate не нормализует переполнение, в отличие от time.Date: 30 февраля —
// ошибка, а не 2 марта. Иначе опечатка в коде молча дала бы другую дату.
func NewDate(year int, month time.Month, day int) (Date, error) {
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || t.Month() != month || t.Day() != day {
		return Date{}, fmt.Errorf("date %04d-%02d-%02d does not exist", year, month, day)
	}

	return Date{t: t}, nil
}

// Year — год даты.
func (d Date) Year() int { return d.t.Year() }

// Month — месяц даты.
func (d Date) Month() time.Month { return d.t.Month() }

// Day — день месяца.
func (d Date) Day() int { return d.t.Day() }

// StartOfNextMonth — 1-е число следующего месяца, с переходом года.
// Отдельный метод вместо AddMonths: прибавление месяца к 31-му числу
// переносит дату через месяц (31 января → 3 марта), а от 1-го числа — нет.
func (d Date) StartOfNextMonth() Date {
	return Date{t: time.Date(d.Year(), d.Month()+1, 1, 0, 0, 0, 0, time.UTC)}
}

// Compare возвращает -1, 0 или +1, как time.Time.Compare; подходит для slices.SortFunc.
func (d Date) Compare(other Date) int { return d.t.Compare(other.t) }

// IsZero сообщает, что дата не задана (Date{}).
func (d Date) IsZero() bool { return d.t.IsZero() }

// String — YYYY-MM-DD.
func (d Date) String() string { return d.t.Format(dateLayout) }
