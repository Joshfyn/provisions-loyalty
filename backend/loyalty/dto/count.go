package dto

import "encoding/json"

// Error codes for stock count endpoints.
const (
	CodeEmptyCount     = "empty_count"
	CodeNotInCount     = "not_in_count"
	CodeCountNotOpen   = "count_not_open"
	CodeCountNotClosed = "count_not_closed"
	CodeInvalidCount   = "invalid_count"
)

// StartStockCountRequest is the body for starting a count of some items, or of every active item.
type StartStockCountRequest struct {
	SKUs []string `json:"skus" binding:"omitempty,max=5000,dive,required,max=64"`
	All  bool     `json:"all"`
	Note *string  `json:"note" binding:"omitempty,max=200"`
}

// CountedLineRequest is one counted item: kg for weighed products, whole items for the rest.
type CountedLineRequest struct {
	SKU     string      `json:"sku" binding:"required,max=64"`
	Counted json.Number `json:"counted" binding:"required"`
}

// RecordCountsRequest is the body for entering counted quantities.
type RecordCountsRequest struct {
	CountID string               `json:"-"`
	Lines   []CountedLineRequest `json:"lines" binding:"required,min=1,max=500,dive"`
}
