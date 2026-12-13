package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/lib/phone"
	"provisions-loyalty/loyalty/dto"
)

func phoneParam(c *gin.Context) (string, bool) {
	phoneNumber, err := phone.Normalize(c.Param("phone"))
	if err != nil {
		abortValidation(c, "invalid phone number")
		return "", false
	}
	return phoneNumber, true
}

// ValidateRedeemPointsRequest binds a redemption and normalises the phone in the path.
func ValidateRedeemPointsRequest(c *gin.Context) {
	req := dto.RedeemPointsRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "idempotency_key and a positive points value are required")
		return
	}
	phoneNumber, ok := phoneParam(c)
	if !ok {
		return
	}
	req.PhoneNumber = phoneNumber

	c.Set(ReqBodyRedeemPoints, req)
	c.Next()
}

// ValidateAdjustPointsRequest binds an adjustment, which needs a written reason.
func ValidateAdjustPointsRequest(c *gin.Context) {
	req := dto.AdjustPointsRequest{}
	err := c.ShouldBindJSON(&req)
	req.Reason = strings.TrimSpace(req.Reason)
	if err != nil || req.Reason == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, dto.ErrorResponse{
			Error:   dto.CodeValidation,
			Message: "idempotency_key, non-zero points and a reason are required",
		})
		return
	}
	phoneNumber, ok := phoneParam(c)
	if !ok {
		return
	}
	req.PhoneNumber = phoneNumber

	c.Set(ReqBodyAdjustPoints, req)
	c.Next()
}
