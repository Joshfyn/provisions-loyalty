package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
)

// ValidateStockListRequest binds the stock list's search and filter.
func ValidateStockListRequest(c *gin.Context) {
	req := dto.StockListRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		abortValidation(c, "filter must be all, low, out or expiring; q is at most 60 characters")
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Filter == "" {
		req.Filter = "all"
	}

	c.Set(ReqBodyStockList, req)
	c.Next()
}
