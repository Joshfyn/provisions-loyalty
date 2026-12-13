package middleware

import (
	"net/http"

	"provisions-loyalty/loyalty/dto"

	"github.com/gin-gonic/gin"
)

func ValidateListStockRequest(c *gin.Context) {
	req := dto.ListStockRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid query"})
		return
	}
	if req.Limit == 0 {
		req.Limit = 100
	}

	c.Set(ReqBodyListStock, req)
	c.Next()
}
