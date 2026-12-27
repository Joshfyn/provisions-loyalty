package service

import (
	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

func toTripBuy(req *dto.TripBuyRequest) *model.TripBuy {
	if req == nil {
		return nil
	}
	return &model.TripBuy{Quantity: req.Quantity, PaidKobo: *req.PaidKobo, SupplierID: req.SupplierID}
}

// AddTripLine adds an item to a shopping list, planned or already bought. Answers with the whole list.
func (svc *LoyaltyService) AddTripLine(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyAddTripLine).(dto.AddTripLineRequest)

	line := model.NewOrderLine{SKU: req.SKU, PackName: req.PackName}
	if req.PlannedQuantity != nil {
		line.QuantityOrdered = *req.PlannedQuantity
	}
	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		_, err := po.AddTripLine(c.Request.Context(), tx, uuid.FromStringOrNil(req.ClientKey), line, toTripBuy(req.Bought))
		return err
	})
	svc.finishOrderChange(c, "AddTripLine", po.ID, err)
}

// SetTripLine ticks a shopping list item: bought, not found, or back to buy. Answers with the whole list.
func (svc *LoyaltyService) SetTripLine(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodySetTripLine).(dto.SetTripLineRequest)

	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return po.SetTripLine(c.Request.Context(), tx, req.LineID, req.State, toTripBuy(req.Bought))
	})
	svc.finishOrderChange(c, "SetTripLine", po.ID, err)
}

// RemoveTripLine takes an item off a shopping list. Answers with the whole list.
func (svc *LoyaltyService) RemoveTripLine(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyTripLine).(dto.TripLineParams)

	po := model.PurchaseOrder{ID: uuid.FromStringOrNil(req.OrderID)}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return po.RemoveTripLine(c.Request.Context(), tx, req.LineID)
	})
	svc.finishOrderChange(c, "RemoveTripLine", po.ID, err)
}
