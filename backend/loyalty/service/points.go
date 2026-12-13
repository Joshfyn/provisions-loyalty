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

// RedeemPoints spends a customer's points. A retry with the same key returns the first result.
func (svc *LoyaltyService) RedeemPoints(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyRedeemPoints).(dto.RedeemPointsRequest)

	key := uuid.FromStringOrNil(req.IdempotencyKey)
	entry := model.PointsEntry{IdempotencyKey: &key, PointsDelta: -req.Points, Reason: "redemption"}
	if device, ok := c.Get(middleware.CtxDevice); ok {
		id := device.(model.Device).ID
		entry.DeviceID = &id
	}
	svc.savePointsChange(c, "RedeemPoints", req.PhoneNumber, &entry)
}

// AdjustPoints adds or removes points with the owner's reason.
func (svc *LoyaltyService) AdjustPoints(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyAdjustPoints).(dto.AdjustPointsRequest)

	key := uuid.FromStringOrNil(req.IdempotencyKey)
	entry := model.PointsEntry{IdempotencyKey: &key, PointsDelta: req.Points, Reason: "adjustment", Note: &req.Reason}
	svc.savePointsChange(c, "AdjustPoints", req.PhoneNumber, &entry)
}

func (svc *LoyaltyService) savePointsChange(c *gin.Context, name, phoneNumber string, entry *model.PointsEntry) {
	ctx := c.Request.Context()

	customer := model.Customer{PhoneNumber: phoneNumber}
	err := customer.GetCustomerByPhone(ctx, svc.DB)
	if errors.Is(err, pgx.ErrNoRows) {
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "customer not found")
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "%s failed to load the customer: %v", name, err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	entry.CustomerID = customer.ID

	var balance int64
	var created bool
	err = pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		var err error
		balance, created, err = entry.SavePointsChange(ctx, tx)
		return err
	})
	switch {
	case errors.Is(err, model.ErrInsufficientPoints):
		respondWithError(c, http.StatusConflict, dto.CodeInsufficientPoints, err.Error())
		return
	case errors.Is(err, model.ErrIdempotencyConflict):
		respondWithError(c, http.StatusConflict, dto.CodeIdempotencyConflict, err.Error())
		return
	case err != nil:
		svc.Logger.WithField("customerID", customer.ID).Errorf(c.Request, "%s failed to commit: %v", name, err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, dto.PointsChangeResponse{Entry: *entry, PointsBalance: balance})
}
