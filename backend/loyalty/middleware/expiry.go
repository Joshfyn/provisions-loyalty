package middleware

import (
	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
)

// ValidateExpiringStockRequest reads the days window, 7 by default.
func ValidateExpiringStockRequest(c *gin.Context) {
	req := dto.ExpiringStockRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		abortValidation(c, "days must be 0 to 90")
		return
	}
	if req.Days == nil {
		week := 7
		req.Days = &week
	}

	c.Set(ReqBodyExpiringStock, req)
	c.Next()
}

// ValidateRecordWasteRequest binds the waste body.
func ValidateRecordWasteRequest(c *gin.Context) {
	req := dto.RecordWasteRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "idempotency_key, sku, quantity and reason (thawed, expired or damaged) are required")
		return
	}

	c.Set(ReqBodyRecordWaste, req)
	c.Next()
}
