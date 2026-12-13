package dto

// Error codes.
const (
	CodeValidation       = "validation_error"
	CodeInvalidSignature = "invalid_signature"
	CodeForbidden        = "forbidden"
	CodeInternal         = "internal_error"
)

// ErrorResponse is the error body for every engagement endpoint.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}
