package dto

import (
	"encoding/json"
	"time"

	"provisions-loyalty/loyalty/model"
)

type SyncStatus string

const (
	SyncStatusCreated   SyncStatus = "created"
	SyncStatusDuplicate SyncStatus = "duplicate"
	SyncStatusRejected  SyncStatus = "rejected"
	SyncStatusFailed    SyncStatus = "failed"
)

const (
	RejectValidation     = "VALIDATION_ERROR"
	RejectInvalidPhone   = "INVALID_PHONE"
	RejectUnknownSKU     = "UNKNOWN_SKU"
	RejectFutureSale     = "OCCURRED_AT_IN_FUTURE"
	RejectTotalMismatch  = "TOTAL_MISMATCH"
	RejectPricingFailure = "PRICING_ERROR"
	FailInternal         = "INTERNAL_ERROR"
	WarnPriceMismatch    = "PRICE_MISMATCH"
)

type SyncTransactionsRequest struct {
	Transactions []json.RawMessage `json:"transactions" binding:"required,min=1"`
}

type SyncItem struct {
	SKU             string `json:"sku" binding:"required,max=64"`
	QuantityOrGrams int64  `json:"quantity_or_grams" binding:"required,gt=0,lte=1000000"`
	UnitPriceKobo   int64  `json:"unit_price_kobo" binding:"gte=0,lte=1000000000"`
}

type SyncTransaction struct {
	IdempotencyKey  string              `json:"idempotency_key" binding:"required,uuid"`
	CustomerPhone   *string             `json:"customer_phone" binding:"omitempty,max=32"`
	CustomerName    *string             `json:"customer_name" binding:"omitempty,min=1,max=120"`
	PaymentMethod   model.PaymentMethod `json:"payment_method" binding:"required,oneof=pos_card bank_transfer cash"`
	TotalAmountKobo int64               `json:"total_amount_kobo" binding:"gte=0"`
	OccurredAt      time.Time           `json:"occurred_at" binding:"required"`
	DeviceID        *string             `json:"device_id" binding:"omitempty,max=64"`
	Items           []SyncItem          `json:"items" binding:"required,min=1,max=200,dive"`
}

type SyncError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

type SyncWarning struct {
	Code               string `json:"code"`
	SKU                string `json:"sku"`
	TillPriceKobo      int64  `json:"till_price_kobo"`
	CataloguePriceKobo int64  `json:"catalogue_price_kobo"`
}

type SyncResult struct {
	IdempotencyKey *string            `json:"idempotency_key"`
	Status         SyncStatus         `json:"status"`
	Transaction    *model.Transaction `json:"transaction,omitempty"`
	PointsAwarded  *int64             `json:"points_awarded,omitempty"`
	Error          *SyncError         `json:"error,omitempty"`
	Warnings       []SyncWarning      `json:"warnings,omitempty"`
}

type SyncSummary struct {
	Received  int `json:"received"`
	Created   int `json:"created"`
	Duplicate int `json:"duplicate"`
	Rejected  int `json:"rejected"`
	Failed    int `json:"failed"`
}

type SyncTransactionsResponse struct {
	Results []SyncResult `json:"results"`
	Summary SyncSummary  `json:"summary"`
}
