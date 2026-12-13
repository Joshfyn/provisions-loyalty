package service

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// GetExpiringStock lists batches with stock left that expire within the window, soonest first.
func (svc *LoyaltyService) GetExpiringStock(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyExpiringStock).(dto.ExpiringStockRequest)

	batches, err := model.GetExpiringBatches(c.Request.Context(), svc.DB, *req.Days)
	if err != nil {
		svc.Logger.Errorf(c.Request, "GetExpiringStock failed to list batches: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}

	var total int64
	for _, b := range batches {
		total += b.ValueKobo
	}
	c.JSON(http.StatusOK, gin.H{"days": *req.Days, "total_value_kobo": total, "batches": batches})
}

// RecordWaste takes thrown-away stock out with its reason and cost value.
func (svc *LoyaltyService) RecordWaste(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyRecordWaste).(dto.RecordWasteRequest)

	waste := model.WasteMovement{
		IdempotencyKey: uuid.FromStringOrNil(req.IdempotencyKey),
		SKU:            req.SKU,
		Reason:         req.Reason,
	}
	err := waste.RecordWaste(c.Request.Context(), svc.DB, req.Quantity)
	if errors.Is(err, pgx.ErrNoRows) {
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "product not found")
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "RecordWaste failed to save: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusCreated, waste)
}
