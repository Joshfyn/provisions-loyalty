package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
)

// ValidateReplaceHoldsRequest binds a till's held sales.
func ValidateReplaceHoldsRequest(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxSyncBodyBytes)

	req := dto.ReplaceHoldsRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "holds is a list of at most 50, each with an id, held_at and 1 to 200 lines of sku and quantity_or_grams above 0")
		return
	}

	c.Set(ReqBodyReplaceHolds, req)
	c.Next()
}
