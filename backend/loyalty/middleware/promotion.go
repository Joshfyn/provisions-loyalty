package middleware

import (
	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
)

// ValidateCreatePromotionRequest binds a sale price.
func ValidateCreatePromotionRequest(c *gin.Context) {
	req := dto.CreatePromotionRequest{SKU: c.Param("sku")}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "kind is percent or amount; value is above 0; starts_at and ends_at are times, and the end comes after the start")
		return
	}
	if req.Kind == "percent" && req.Value > 90 {
		abortValidation(c, "a percent off is 1 to 90")
		return
	}

	c.Set(ReqBodyCreatePromotion, req)
	c.Next()
}
