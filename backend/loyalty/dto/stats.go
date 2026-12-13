package dto

// SetSegmentRequest is the body for setting a customer's segment by hand, or auto to hand it back to the rule.
type SetSegmentRequest struct {
	PhoneNumber string `json:"-"`
	Segment     string `json:"segment" binding:"required,oneof=household commercial auto"`
}

// AtRiskRequest pages the at-risk list.
type AtRiskRequest struct {
	Limit  int `form:"limit" binding:"omitempty,min=1,max=500"`
	Offset int `form:"offset" binding:"omitempty,min=0"`
}
