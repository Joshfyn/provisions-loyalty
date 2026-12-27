package service

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// ReplaceHolds saves every sale the till has on hold, so other tills count those items as taken.
func (svc *LoyaltyService) ReplaceHolds(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyReplaceHolds).(dto.ReplaceHoldsRequest)
	device := c.MustGet(middleware.CtxDevice).(model.Device)

	holds := make([]model.TillHold, 0, len(req.Holds))
	for _, h := range req.Holds {
		hold := model.TillHold{ID: h.ID, HeldAt: h.HeldAt}
		for _, l := range h.Lines {
			hold.Lines = append(hold.Lines, model.TillHoldLine{SKU: l.SKU, Quantity: l.QuantityOrGrams})
		}
		holds = append(holds, hold)
	}

	var items int64
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		var err error
		items, err = model.ReplaceTillHolds(c.Request.Context(), tx, device.ID, holds)
		return err
	})
	if err != nil {
		svc.failInternal(c, "ReplaceHolds failed to commit", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"holds": len(holds), "items": items})
}
