package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"

	"provisions-loyalty/loyalty/dto"
)

func countIDParam(c *gin.Context) (string, bool) {
	id := c.Param("id")
	if _, err := uuid.FromString(id); err != nil {
		c.AbortWithStatusJSON(http.StatusNotFound, dto.ErrorResponse{Error: dto.CodeNotFound, Message: "stock count not found"})
		return "", false
	}
	return id, true
}

// ValidateStartStockCountRequest binds a new count, which needs SKUs or all set.
func ValidateStartStockCountRequest(c *gin.Context) {
	req := dto.StartStockCountRequest{}
	if err := c.ShouldBindJSON(&req); err != nil || (len(req.SKUs) == 0 && !req.All) {
		abortValidation(c, "send skus to count, or all: true to count every item")
		return
	}

	c.Set(ReqBodyStartStockCount, req)
	c.Next()
}

// ValidateRecordCountsRequest binds counted quantities for a count.
func ValidateRecordCountsRequest(c *gin.Context) {
	req := dto.RecordCountsRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "at least one line with sku and counted is required")
		return
	}
	id, ok := countIDParam(c)
	if !ok {
		return
	}
	req.CountID = id

	c.Set(ReqBodyRecordCounts, req)
	c.Next()
}

// ValidateCountIDParam checks the count ID in the path.
func ValidateCountIDParam(c *gin.Context) {
	id, ok := countIDParam(c)
	if !ok {
		return
	}

	c.Set(ReqBodyCountID, id)
	c.Next()
}
