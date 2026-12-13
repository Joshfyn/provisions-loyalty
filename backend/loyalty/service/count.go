package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/pricing"
	"provisions-loyalty/lib/weight"
	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// invalidCountError names a counted value that can't be stored for its item.
type invalidCountError struct {
	message string
}

func (e *invalidCountError) Error() string {
	return e.message
}

// respondCountError maps a stock count error to its response, and reports whether it did.
func respondCountError(c *gin.Context, err error) bool {
	var invalid *invalidCountError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "stock count not found")
	case errors.As(err, &invalid):
		respondWithError(c, http.StatusBadRequest, dto.CodeInvalidCount, invalid.message)
	case errors.Is(err, model.ErrEmptyCount):
		respondWithError(c, http.StatusBadRequest, dto.CodeEmptyCount, err.Error())
	case errors.Is(err, model.ErrNotInCount):
		respondWithError(c, http.StatusBadRequest, dto.CodeNotInCount, err.Error())
	case errors.Is(err, model.ErrCountNotOpen):
		respondWithError(c, http.StatusConflict, dto.CodeCountNotOpen, err.Error())
	case errors.Is(err, model.ErrCountNotClosed):
		respondWithError(c, http.StatusConflict, dto.CodeCountNotClosed, err.Error())
	default:
		return false
	}
	return true
}

// toBaseQuantity turns a counted value into grams for weighed items or whole items for the rest.
func toBaseQuantity(sku string, unit pricing.UnitType, counted string) (int64, error) {
	if unit == pricing.UnitTypeWeightGrams {
		grams, err := weight.KgToGrams(counted)
		if err != nil {
			return 0, &invalidCountError{message: sku + ": " + err.Error()}
		}
		return grams, nil
	}
	items, err := strconv.ParseInt(counted, 10, 64)
	if err != nil || items < 0 || strings.ContainsAny(counted, ".eE") {
		return 0, &invalidCountError{message: sku + ": count whole items, such as 12"}
	}
	return items, nil
}

func (svc *LoyaltyService) respondStockCount(c *gin.Context, status int, id uuid.UUID) {
	sc := model.StockCount{ID: id}
	if err := sc.GetStockCount(c.Request.Context(), svc.DB); err != nil {
		if respondCountError(c, err) {
			return
		}
		svc.Logger.WithField("stockCountID", id).Errorf(c.Request, "GetStockCount failed to load the count: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(status, sc)
}

// finishCountChange sends the count after a change, or the error that stopped it.
func (svc *LoyaltyService) finishCountChange(c *gin.Context, name string, id uuid.UUID, err error) {
	if err != nil {
		if respondCountError(c, err) {
			return
		}
		svc.Logger.WithField("stockCountID", id).Errorf(c.Request, "%s failed to commit: %v", name, err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	svc.respondStockCount(c, http.StatusOK, id)
}

// StartStockCount opens a count and freezes the expected quantity of each item.
func (svc *LoyaltyService) StartStockCount(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyStartStockCount).(dto.StartStockCountRequest)
	ctx := c.Request.Context()

	sc := model.StockCount{Note: req.Note}
	var missing []string
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		var err error
		missing, err = sc.StartStockCount(ctx, tx, req.SKUs, req.All)
		if err == nil && len(missing) > 0 {
			return errors.New("unknown skus")
		}
		return err
	})
	if len(missing) > 0 {
		respondWithError(c, http.StatusBadRequest, dto.CodeUnknownProduct, fmt.Sprintf("unknown sku: %s", strings.Join(missing, ", ")))
		return
	}
	if err != nil {
		if respondCountError(c, err) {
			return
		}
		svc.Logger.Errorf(c.Request, "StartStockCount failed to save: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	svc.respondStockCount(c, http.StatusCreated, sc.ID)
}

// GetStockCount returns a count with its lines.
func (svc *LoyaltyService) GetStockCount(c *gin.Context) {
	svc.respondStockCount(c, http.StatusOK, uuid.FromStringOrNil(c.MustGet(middleware.ReqBodyCountID).(string)))
}

// RecordCounts saves counted quantities on an open count.
func (svc *LoyaltyService) RecordCounts(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyRecordCounts).(dto.RecordCountsRequest)
	ctx := c.Request.Context()

	sc := model.StockCount{ID: uuid.FromStringOrNil(req.CountID)}
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		if err := sc.GetStockCount(ctx, tx); err != nil {
			return err
		}
		if sc.Status != "open" {
			return model.ErrCountNotOpen
		}
		units := map[string]pricing.UnitType{}
		for _, l := range sc.Lines {
			units[l.SKU] = l.UnitType
		}

		items := make([]model.CountedItem, len(req.Lines))
		for i, l := range req.Lines {
			unit, ok := units[l.SKU]
			if !ok {
				return model.ErrNotInCount
			}
			quantity, err := toBaseQuantity(l.SKU, unit, l.Counted.String())
			if err != nil {
				return err
			}
			items[i] = model.CountedItem{SKU: l.SKU, Quantity: quantity}
		}
		return sc.RecordCounts(ctx, tx, items)
	})
	svc.finishCountChange(c, "RecordCounts", sc.ID, err)
}

// CloseStockCount stops counting and works out the differences.
func (svc *LoyaltyService) CloseStockCount(c *gin.Context) {
	svc.countStep(c, "CloseStockCount", func(ctx context.Context, tx pgx.Tx, sc *model.StockCount) error {
		return sc.CloseStockCount(ctx, tx)
	})
}

// ApproveStockCount corrects stock to match a closed count.
func (svc *LoyaltyService) ApproveStockCount(c *gin.Context) {
	svc.countStep(c, "ApproveStockCount", func(ctx context.Context, tx pgx.Tx, sc *model.StockCount) error {
		return sc.ApproveStockCount(ctx, tx)
	})
}

func (svc *LoyaltyService) countStep(c *gin.Context, name string, step func(context.Context, pgx.Tx, *model.StockCount) error) {
	ctx := c.Request.Context()
	sc := model.StockCount{ID: uuid.FromStringOrNil(c.MustGet(middleware.ReqBodyCountID).(string))}
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		return step(ctx, tx, &sc)
	})
	svc.finishCountChange(c, name, sc.ID, err)
}
