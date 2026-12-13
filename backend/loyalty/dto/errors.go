package dto

// Error codes shared by every endpoint.
const (
	CodeValidation = "validation_error"
	CodeNotFound   = "not_found"
	CodeInternal   = "internal_error"
)

// ErrorResponse is the error body for endpoints added from PL-20 on.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}
