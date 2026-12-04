package rate_test

import (
	"testing"
	"time"

	"economist/rates/internal/rate"
)

func TestParseDate(t *testing.T) {
	valid := map[string]string{
		"обычная дата":           "2026-10-11",
		"29 февраля високосного": "2028-02-29",
	}
	for name, s := range valid {
		t.Run(name, func(t *testing.T) {
			d, err := rate.ParseDate(s)
			if err != nil {
				t.Fatalf("ParseDate(%q) = %v", s, err)
			}
			if d.String() != s {
				t.Errorf("String() = %q, want %q", d, s)
			}
		})
	}

	invalid := map[string]string{
		"пустая строка":            "",
		"29 февраля невисокосного": "2026-02-29",
		"месяц одной цифрой":       "2026-1-01",
		"со временем":              "2026-10-11T00:00:00",
		"точки вместо дефисов":     "11.10.2026",
		"тринадцатый месяц":        "2026-13-01",
	}
	for name, s := range invalid {
		t.Run(name, func(t *testing.T) {
			if _, err := rate.ParseDate(s); err == nil {
				t.Errorf("ParseDate(%q) = nil, want error", s)
			}
		})
	}
}

// NewDate, в отличие от time.Date, не переносит лишние дни в следующий месяц.
func TestNewDateRejectsNonExistentDate(t *testing.T) {
	if d, err := rate.NewDate(2026, time.February, 30); err == nil {
		t.Errorf("NewDate(2026-02-30) = %s, want error", d)
	}
}

func TestStartOfNextMonth(t *testing.T) {
	tests := map[string]struct{ from, want string }{
		"середина месяца":      {"2026-10-21", "2026-11-01"},
		"31-е число":           {"2026-01-31", "2026-02-01"},
		"декабрь — смена года": {"2026-12-21", "2027-01-01"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := mustDate(t, tt.from).StartOfNextMonth().String(); got != tt.want {
				t.Errorf("StartOfNextMonth(%s) = %s, want %s", tt.from, got, tt.want)
			}
		})
	}
}

// Главное свойство типа: даты, созданные разными путями, равны, если равен
// календарный день. С голым time.Time полночь MSK и полночь UTC различались бы.
func TestDatesFromDifferentConstructorsAreEqual(t *testing.T) {
	parsed := mustDate(t, "2026-10-11")
	built, err := rate.NewDate(2026, time.October, 11)
	if err != nil {
		t.Fatal(err)
	}

	if parsed != built || parsed.Compare(built) != 0 {
		t.Errorf("ParseDate = %#v, NewDate = %#v, want equal", parsed, built)
	}
}

func TestCompare(t *testing.T) {
	earlier, later := mustDate(t, "2026-10-11"), mustDate(t, "2026-10-12")

	if earlier.Compare(later) != -1 || later.Compare(earlier) != 1 {
		t.Errorf("Compare: %s и %s в неверном порядке", earlier, later)
	}
}

func mustDate(t *testing.T, s string) rate.Date {
	t.Helper()
	d, err := rate.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}

	return d
}
