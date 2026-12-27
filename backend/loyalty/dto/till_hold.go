package dto

import (
	"time"

	"github.com/gofrs/uuid"
)

// ReplaceHoldsRequest is every sale a till has on hold right now.
type ReplaceHoldsRequest struct {
	Holds []HoldRequest `json:"holds" binding:"max=50,dive"`
}

// HoldRequest is one held sale: its ID on the till, when it was held, and the items it keeps back.
type HoldRequest struct {
	ID     uuid.UUID         `json:"id" binding:"required"`
	HeldAt time.Time         `json:"held_at" binding:"required"`
	Lines  []HoldLineRequest `json:"lines" binding:"required,min=1,max=200,dive"`
}

// HoldLineRequest is one item in a held sale: items, or grams for weighed products.
type HoldLineRequest struct {
	SKU             string `json:"sku" binding:"required,max=64"`
	QuantityOrGrams int64  `json:"quantity_or_grams" binding:"required,gt=0,lte=100000000"`
}
