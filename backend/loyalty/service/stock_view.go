package service

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// GetStockList lists products with what is on hand, their value and whether they are low, with totals.
func (svc *LoyaltyService) GetStockList(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyStockList).(dto.StockListRequest)

	items, err := model.ListStock(c.Request.Context(), svc.DB, req.Query, req.Filter)
	if err != nil {
		svc.failInternal(c, "GetStockList failed to list", err)
		return
	}
	var value int64
	low, out := 0, 0
	for _, it := range items {
		value += it.StockValue
		switch it.Status {
		case model.StockLow:
			low++
		case model.StockOut:
			out++
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total_value_kobo": value, "low": low, "out": out})
}

// GetStockDetail returns one product with its stock, batches on hand and recent stock changes.
func (svc *LoyaltyService) GetStockDetail(c *gin.Context) {
	detail, err := model.GetStockDetail(c.Request.Context(), svc.DB, c.Param("sku"))
	if model.IsNotFound(err) {
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "product not found")
		return
	}
	if err != nil {
		svc.failInternal(c, "GetStockDetail failed to load", err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

// GetTillStockLevels gives the till what is in stock, so it can refuse to sell what isn't there.
func (svc *LoyaltyService) GetTillStockLevels(c *gin.Context) {
	levels, err := model.ListTillStockLevels(c.Request.Context(), svc.DB)
	if err != nil {
		svc.failInternal(c, "GetTillStockLevels failed to list", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"levels": levels})
}
