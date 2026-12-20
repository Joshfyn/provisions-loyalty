package dto

import "provisions-loyalty/lib/campaign"

// Error codes for owner endpoints.
const (
	CodeUnauthorized    = "unauthorized"
	CodeTooManyAttempts = "too_many_attempts"
	CodeOwnerRoutesOff  = "owner_routes_off"
)

// OwnerLoginRequest is the owner's password.
type OwnerLoginRequest struct {
	Password string `json:"password" binding:"required,max=200"`
}

// CreateCampaignRequest sends an approved message to a segment.
type CreateCampaignRequest struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required,uuid"`
	Segment        string `json:"segment" binding:"required,oneof=at_risk household commercial all"`
	Template       string `json:"template" binding:"required"`
}

// TemplateOption is an approved message the owner can pick.
type TemplateOption struct {
	Name string `json:"name"`
	campaign.Template
}
