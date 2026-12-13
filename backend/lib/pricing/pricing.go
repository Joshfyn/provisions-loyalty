package pricing

import "errors"

type UnitType string

const (
	UnitTypeWeightGrams UnitType = "weight_grams"
	UnitTypeUnit        UnitType = "unit"
)

const GramsPerKg = 1000

var (
	ErrNegativeValue   = errors.New("quantity and price must not be negative")
	ErrUnknownUnitType = errors.New("unknown unit type")
)

// LineTotalKobo prices unit items per item and weight items per kilogram, rounding half up to the kobo.
func LineTotalKobo(unitType UnitType, quantityOrGrams, unitPriceKobo int64) (int64, error) {
	if quantityOrGrams < 0 || unitPriceKobo < 0 {
		return 0, ErrNegativeValue
	}

	switch unitType {
	case UnitTypeUnit:
		return quantityOrGrams * unitPriceKobo, nil
	case UnitTypeWeightGrams:
		return (quantityOrGrams*unitPriceKobo + GramsPerKg/2) / GramsPerKg, nil
	}

	return 0, ErrUnknownUnitType
}
