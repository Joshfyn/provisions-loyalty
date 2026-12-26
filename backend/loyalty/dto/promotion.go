package dto

import "time"

// Error codes for sale prices.
const (
	CodePromoTooBig  = "promo_too_big"
	CodePromoOverlap = "promo_overlap"
	CodePromoInPast  = "promo_in_past"
)

// CreatePromotionRequest is a sale price: percent off (1 to 90) or kobo off per item, or per kilogram when weighed.
type CreatePromotionRequest struct {
	SKU      string    `json:"-"`
	Kind     string    `json:"kind" binding:"required,oneof=percent amount"`
	Value    int64     `json:"value" binding:"required,gt=0,lte=1000000000"`
	StartsAt time.Time `json:"starts_at" binding:"required"`
	EndsAt   time.Time `json:"ends_at" binding:"required,gtfield=StartsAt"`
}
