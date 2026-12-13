package weight

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKgToGrams(t *testing.T) {
	tests := []struct {
		name     string
		args     string
		expected int64
		err      error
	}{
		{name: "whole kg", args: "12", expected: 12_000},
		{name: "three decimals", args: "12.345", expected: 12_345},
		{name: "one decimal", args: "0.5", expected: 500},
		{name: "half a gram rounds up", args: "1.2345", expected: 1_235},
		{name: "under half a gram rounds down", args: "1.23449", expected: 1_234},
		{name: "no leading zero", args: ".25", expected: 250},
		{name: "negative refused", args: "-1", err: ErrInvalidKg},
		{name: "exponent refused", args: "1e3", err: ErrInvalidKg},
		{name: "trailing dot refused", args: "12.", err: ErrInvalidKg},
		{name: "too large refused", args: "1234567890", err: ErrInvalidKg},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			grams, err := KgToGrams(tt.args)
			assert.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.expected, grams)
		})
	}
}

func TestFormatKg(t *testing.T) {
	tests := []struct {
		name     string
		args     int64
		expected string
	}{
		{name: "whole kg", args: 12_000, expected: "12 kg"},
		{name: "half kg", args: 48_500, expected: "48.5 kg"},
		{name: "grams", args: 1_234, expected: "1.234 kg"},
		{name: "below zero", args: -2_500, expected: "-2.5 kg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, FormatKg(tt.args))
		})
	}
}
