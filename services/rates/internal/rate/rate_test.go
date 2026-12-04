package rate_test

import (
	"testing"

	"economist/rates/internal/rate"
)

func TestParseRateNormalizesToFourDecimals(t *testing.T) {
	tests := map[string]struct{ in, want string }{
		"ключевая ставка, 2 знака":   {"14.00", "14.0000"},
		"ставка по вкладам, 4 знака": {"13.3050", "13.3050"},
		"без дробной части":          {"7", "7.0000"},
		"ноль":                       {"0", "0.0000"},
		"меньше единицы":             {"0.25", "0.2500"},
		"трёхзначная":                {"100.5", "100.5000"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r, err := rate.ParseRate(tt.in)
			if err != nil {
				t.Fatalf("ParseRate(%q) = %v", tt.in, err)
			}
			if r.String() != tt.want {
				t.Errorf("ParseRate(%q) = %s, want %s", tt.in, r, tt.want)
			}
		})
	}
}

func TestParseRateRejectsUnexpectedFormat(t *testing.T) {
	tests := map[string]string{
		"пять знаков — не округляем": "13.30505",
		"пустая строка":              "",
		"отрицательная":              "-1.00",
		"плюс":                       "+1.00",
		"запятая":                    "13,30",
		"экспонента":                 "1e2",
		"ведущий ноль":               "014.00",
		"четыре цифры целой части":   "1000",
		"точка без дробной части":    "14.",
		"точка без целой части":      ".5",
		"пробелы":                    " 14.00 ",
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			if r, err := rate.ParseRate(in); err == nil {
				t.Errorf("ParseRate(%q) = %s, want error", in, r)
			}
		})
	}
}
