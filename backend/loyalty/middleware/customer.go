package middleware

import (
	"net/http"
	"strings"

	"provisions-loyalty/lib/phone"
	"provisions-loyalty/loyalty/dto"

	"github.com/gin-gonic/gin"
)

func ValidateLookupOrCreateCustomerRequest(c *gin.Context) {
	req := dto.LookupOrCreateCustomerRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	phoneNumber, err := phone.Normalize(req.PhoneNumber)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid phone number"})
		return
	}
	req.PhoneNumber = phoneNumber

	if req.FullName != nil {
		fullName := strings.TrimSpace(*req.FullName)
		req.FullName = &fullName
		if fullName == "" {
			req.FullName = nil
		}
	}

	c.Set(ReqBodyLookupOrCreateCustomer, req)
	c.Next()
}

func ValidateCustomerSummaryRequest(c *gin.Context) {
	phoneNumber, err := phone.Normalize(c.Param("phone"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid phone number"})
		return
	}

	c.Set(ReqBodyCustomerSummary, dto.CustomerSummaryRequest{PhoneNumber: phoneNumber})
	c.Next()
}
