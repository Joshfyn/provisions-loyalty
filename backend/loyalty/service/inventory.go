package service

import (
	"errors"
	"net/http"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (svc *LoyaltyService) GetStock(c *gin.Context) {
	level := model.StockLevel{SKU: c.Param("sku")}
	err := level.GetStockBySKU(c.Request.Context(), svc.DB)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting stock: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, level)
}

func (svc *LoyaltyService) ListStock(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyListStock).(dto.ListStockRequest)

	var level model.StockLevel
	levels, err := level.GetStockLevels(c.Request.Context(), svc.DB, req.OnlyNegative, req.Limit, req.Offset)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error listing stock: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": levels})
}
