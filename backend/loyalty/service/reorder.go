package service

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// SetReorderSettings saves an item's reorder point, safety stock, supplier and order pack.
func (svc *LoyaltyService) SetReorderSettings(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodySetReorderSettings).(dto.SetReorderSettingsRequest)

	settings := model.ReorderSettings{
		SKU:          req.SKU,
		ReorderPoint: req.ReorderPoint,
		SafetyStock:  req.SafetyStock,
		SupplierID:   req.SupplierID,
		PackName:     req.PackName,
	}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return settings.SetReorderSettings(c.Request.Context(), tx)
	})
	var unknown *model.UnknownProductError
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &unknown) && unknown.PackName == nil:
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "product not found")
	case errors.As(err, &unknown):
		respondWithError(c, http.StatusBadRequest, dto.CodeUnknownProduct, unknown.Error())
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		respondWithError(c, http.StatusBadRequest, dto.CodeValidation, "supplier does not exist")
	case err != nil:
		svc.Logger.Errorf(c.Request, "SetReorderSettings failed to save: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
	default:
		c.JSON(http.StatusOK, settings)
	}
}

// BuildReorderSuggestions works out fresh suggestions now and returns them.
func (svc *LoyaltyService) BuildReorderSuggestions(c *gin.Context) {
	ctx := c.Request.Context()
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		_, err := model.BuildReorderSuggestions(ctx, tx, time.Now())
		return err
	})
	if err != nil {
		svc.Logger.Errorf(c.Request, "BuildReorderSuggestions failed to commit: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	svc.GetReorderSuggestions(c)
}

// GetReorderSuggestions lists open suggestions.
func (svc *LoyaltyService) GetReorderSuggestions(c *gin.Context) {
	list, err := model.GetOpenReorderSuggestions(c.Request.Context(), svc.DB)
	if err != nil {
		svc.Logger.Errorf(c.Request, "GetReorderSuggestions failed to list: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"suggestions": list})
}

// AcceptReorderSuggestion turns a suggestion into a draft purchase order.
func (svc *LoyaltyService) AcceptReorderSuggestion(c *gin.Context) {
	ctx := c.Request.Context()
	suggestion := model.ReorderSuggestion{ID: c.MustGet(middleware.ReqBodySuggestionID).(int64)}

	var po *model.PurchaseOrder
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		var err error
		po, err = suggestion.AcceptReorderSuggestion(ctx, tx)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "suggestion not found")
	case errors.Is(err, model.ErrSuggestionNotOpen):
		respondWithError(c, http.StatusConflict, dto.CodeSuggestionNotOpen, err.Error())
	case err != nil:
		svc.Logger.WithField("suggestionID", suggestion.ID).Errorf(c.Request, "AcceptReorderSuggestion failed to commit: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
	default:
		c.JSON(http.StatusCreated, gin.H{"suggestion": suggestion, "purchase_order": po})
	}
}
