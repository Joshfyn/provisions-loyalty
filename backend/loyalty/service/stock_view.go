package service

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// GetStockList lists products with what is on hand, their value and whether they are low, with totals.
func (svc *LoyaltyService) GetStockList(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyStockList).(dto.StockListRequest)

	by := time.Now().In(model.Lagos).AddDate(0, 0, model.ExpiringSoonDays)
	if req.By != "" {
		// format already checked by the binding tag
		by, _ = time.Parse(time.DateOnly, req.By)
	}
	items, err := model.ListStock(c.Request.Context(), svc.DB, req.Query, req.Filter, by)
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
	c.JSON(http.StatusOK, gin.H{"items": items, "total_value_kobo": value, "low": low, "out": out, "expiring_by": by.Format(time.DateOnly)})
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

// CorrectBatch fixes one batch on hand: a recount, stock written off as thawed, expired or damaged, or a new expiry date.
func (svc *LoyaltyService) CorrectBatch(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCorrectBatch).(dto.CorrectBatchRequest)

	correction := model.BatchCorrection{
		BatchID:     req.BatchID,
		Counted:     req.CountedQuantity,
		Reason:      req.Reason,
		ExpiryDate:  parseDate(req.ExpiryDate),
		ClearExpiry: req.ClearExpiry,
	}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return model.CorrectBatch(c.Request.Context(), tx, req.SKU, correction)
	})
	svc.finishStockChange(c, "CorrectBatch", req.SKU, err)
}

// AddBatch gives stock with no batch, such as opening stock, an expiry date.
func (svc *LoyaltyService) AddBatch(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyAddBatch).(dto.AddBatchRequest)

	expiry := parseDate(&req.ExpiryDate)
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return model.AddBatchToUnbatched(c.Request.Context(), tx, req.SKU, req.Quantity, *expiry, req.BatchNumber)
	})
	svc.finishStockChange(c, "AddBatch", req.SKU, err)
}

func (svc *LoyaltyService) finishStockChange(c *gin.Context, name, sku string, err error) {
	switch {
	case model.IsNotFound(err):
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "product or batch not found")
	case errors.Is(err, model.ErrNothingToChange):
		respondWithError(c, http.StatusBadRequest, dto.CodeNothingToChange, err.Error())
	case errors.Is(err, model.ErrNoUnbatchedStock):
		respondWithError(c, http.StatusConflict, dto.CodeNoUnbatchedStock, err.Error())
	case errors.Is(err, model.ErrWasteMustReduce):
		respondWithError(c, http.StatusBadRequest, dto.CodeWasteMustReduce, err.Error())
	case err != nil:
		svc.failInternal(c, name+" failed to commit", err)
	default:
		c.Params = append(c.Params, gin.Param{Key: "sku", Value: sku})
		svc.GetStockDetail(c)
	}
}
