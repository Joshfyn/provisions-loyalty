package pricing

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestLineTotalKobo(t *testing.T) {
	content, err := os.ReadFile("../../../docs/fixtures/pricing.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name            string   `json:"name"`
		UnitType        UnitType `json:"unit_type"`
		QuantityOrGrams int64    `json:"quantity_or_grams"`
		UnitPriceKobo   int64    `json:"unit_price_kobo"`
		LineTotalKobo   int64    `json:"line_total_kobo"`
	}
	if err := json.Unmarshal(content, &cases); err != nil {
		t.Fatal(err)
	}

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := LineTotalKobo(tc.UnitType, tc.QuantityOrGrams, tc.UnitPriceKobo)
			if err != nil || got != tc.LineTotalKobo {
				t.Errorf("LineTotalKobo(%s, %d, %d) = %d %v, want %d", tc.UnitType, tc.QuantityOrGrams, tc.UnitPriceKobo, got, err, tc.LineTotalKobo)
			}
		})
	}
}

func TestLineTotalKoboRejectsBadInput(t *testing.T) {
	if _, err := LineTotalKobo(UnitTypeUnit, -1, 100); !errors.Is(err, ErrNegativeValue) {
		t.Errorf("negative quantity error = %v, want ErrNegativeValue", err)
	}
	if _, err := LineTotalKobo(UnitTypeUnit, 1, -100); !errors.Is(err, ErrNegativeValue) {
		t.Errorf("negative price error = %v, want ErrNegativeValue", err)
	}
	if _, err := LineTotalKobo("crate", 1, 100); !errors.Is(err, ErrUnknownUnitType) {
		t.Errorf("unknown unit type error = %v, want ErrUnknownUnitType", err)
	}
}
