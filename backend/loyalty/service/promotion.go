package service

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// CreatePromotion adds a sale price to a product for a set time. Tills apply it, offline too.
func (svc *LoyaltyService) CreatePromotion(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCreatePromotion).(dto.CreatePromotionRequest)

	promo := model.Promotion{Kind: req.Kind, Value: req.Value, StartsAt: req.StartsAt, EndsAt: req.EndsAt}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return model.CreatePromotion(c.Request.Context(), tx, req.SKU, &promo)
	})
	svc.finishPromotion(c, "CreatePromotion", req.SKU, http.StatusCreated, err)
}

// CancelPromotion ends a product's sale price now.
func (svc *LoyaltyService) CancelPromotion(c *gin.Context) {
	sku := c.Param("sku")
	id, parseErr := strconv.ParseInt(c.Param("id"), 10, 64)
	if parseErr != nil {
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "sale price not found")
		return
	}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return model.CancelPromotion(c.Request.Context(), tx, sku, id)
	})
	svc.finishPromotion(c, "CancelPromotion", sku, http.StatusOK, err)
}

func (svc *LoyaltyService) finishPromotion(c *gin.Context, name, sku string, status int, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "product or sale price not found")
	case errors.Is(err, model.ErrPromoTooBig):
		respondWithError(c, http.StatusBadRequest, dto.CodePromoTooBig, err.Error())
	case errors.Is(err, model.ErrPromoInPast):
		respondWithError(c, http.StatusBadRequest, dto.CodePromoInPast, err.Error())
	case errors.Is(err, model.ErrPromoOverlap):
		respondWithError(c, http.StatusConflict, dto.CodePromoOverlap, err.Error())
	case err != nil:
		svc.failInternal(c, name+" failed to commit", err)
	default:
		svc.respondProduct(c, status, sku)
	}
}
