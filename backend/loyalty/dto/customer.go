package dto

import (
	"time"

	"provisions-loyalty/loyalty/model"
)

type LookupOrCreateCustomerRequest struct {
	PhoneNumber string  `json:"phone_number" binding:"required,max=32"`
	FullName    *string `json:"full_name" binding:"omitempty,min=1,max=120"`
}

type LookupOrCreateCustomerResponse struct {
	Customer model.Customer `json:"customer"`
	Created  bool           `json:"created"`
}

type CustomerSummaryRequest struct {
	PhoneNumber string `json:"-"`
}

type CustomerSummaryResponse struct {
	Customer         model.Customer           `json:"customer"`
	TotalSpendKobo   int64                    `json:"total_spend_kobo"`
	PointsBalance    int64                    `json:"points_balance"`
	TransactionCount int                      `json:"transaction_count"`
	LineItemsCount   int                      `json:"line_items_count"`
	LastPurchaseAt   *time.Time               `json:"last_purchase_at"`
	TopItems         []model.TopItem          `json:"top_items"`
	RecentPoints     []model.PointsEntry      `json:"recent_points"`
	Consent          map[string]model.Consent `json:"consent"`
	BulkTier         *string                  `json:"bulk_tier"`
}
