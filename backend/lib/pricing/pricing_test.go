package pricing

import (
	"errors"
	"testing"
)

func TestLineTotalKobo(t *testing.T) {
	tests := []struct {
		name          string
		unitType      UnitType
		quantity      int64
		unitPriceKobo int64
		want          int64
	}{
		{"maggi star x3", UnitTypeUnit, 3, 190_000, 570_000},
		{"kings oil x2", UnitTypeUnit, 2, 1_350_000, 2_700_000},
		{"1.5kg soft chicken", UnitTypeWeightGrams, 1500, 450_000, 675_000},
		{"2kg hard chicken lap", UnitTypeWeightGrams, 2000, 520_000, 1_040_000},
		{"1kg turkey wings", UnitTypeWeightGrams, 1000, 785_000, 785_000},
		{"750g soft chicken", UnitTypeWeightGrams, 750, 450_000, 337_500},
		{"1.5kg titus at odd price", UnitTypeWeightGrams, 1500, 648_500, 972_750},
		{"333g rounds half up", UnitTypeWeightGrams, 333, 499_500, 166_334},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LineTotalKobo(tt.unitType, tt.quantity, tt.unitPriceKobo)
			if err != nil {
				t.Fatalf("LineTotalKobo returned error: %v", err)
			}
			if got != tt.want {
				t.Errorf("LineTotalKobo(%s, %d, %d) = %d, want %d", tt.unitType, tt.quantity, tt.unitPriceKobo, got, tt.want)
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
