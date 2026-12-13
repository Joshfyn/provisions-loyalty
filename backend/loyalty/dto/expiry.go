package dto

// ExpiringStockRequest is the query for stock that expires soon.
type ExpiringStockRequest struct {
	Days *int `form:"days" binding:"omitempty,min=0,max=90"`
}

// RecordWasteRequest is the body for stock thrown away. Quantity is grams for weighed products.
type RecordWasteRequest struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required,uuid"`
	SKU            string `json:"sku" binding:"required,max=64"`
	Quantity       int64  `json:"quantity" binding:"required,gt=0,lte=1000000000"`
	Reason         string `json:"reason" binding:"required,oneof=thawed expired damaged"`
}
