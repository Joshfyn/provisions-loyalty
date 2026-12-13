package dto

import "provisions-loyalty/loyalty/model"

// Error codes for points endpoints.
const (
	CodeInsufficientPoints  = "insufficient_points"
	CodeIdempotencyConflict = "idempotency_conflict"
)

// RedeemPointsRequest is the body for spending points at the till.
type RedeemPointsRequest struct {
	PhoneNumber    string `json:"-"`
	IdempotencyKey string `json:"idempotency_key" binding:"required,uuid"`
	Points         int64  `json:"points" binding:"required,gt=0,lte=100000000"`
}

// AdjustPointsRequest is the body for the owner adding or removing points with a reason.
type AdjustPointsRequest struct {
	PhoneNumber    string `json:"-"`
	IdempotencyKey string `json:"idempotency_key" binding:"required,uuid"`
	Points         int64  `json:"points" binding:"required,ne=0,gte=-100000000,lte=100000000"`
	Reason         string `json:"reason" binding:"required,max=200"`
}

// PointsChangeResponse is a saved redemption or adjustment and the balance after it.
type PointsChangeResponse struct {
	Entry         model.PointsEntry `json:"entry"`
	PointsBalance int64             `json:"points_balance"`
}
