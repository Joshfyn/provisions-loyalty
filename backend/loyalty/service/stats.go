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

// segmentRule returns the configured rule, or the default when none is set.
func (svc *LoyaltyService) segmentRule() model.SegmentRule {
	if svc.SegmentRule == (model.SegmentRule{}) {
		return model.DefaultSegmentRule
	}
	return svc.SegmentRule
}

// RefreshCustomerStats runs the nightly refresh now and returns how many customers changed segment.
func (svc *LoyaltyService) RefreshCustomerStats(c *gin.Context) {
	ctx := c.Request.Context()

	var changed int64
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		var err error
		changed, err = model.RefreshAndClassify(ctx, tx, time.Now(), svc.segmentRule())
		return err
	})
	if err != nil {
		svc.Logger.Errorf(c.Request, "RefreshCustomerStats failed to commit: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"segments_changed": changed})
}

// GetAtRiskCustomers lists regulars who have stopped coming, as of the last refresh.
func (svc *LoyaltyService) GetAtRiskCustomers(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyAtRisk).(dto.AtRiskRequest)

	list, err := model.GetAtRiskCustomers(c.Request.Context(), svc.DB, req.Limit, req.Offset)
	if err != nil {
		svc.Logger.Errorf(c.Request, "GetAtRiskCustomers failed to list: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"customers": list})
}

// SetSegment sets a customer's segment by hand, or hands it back to the rule.
func (svc *LoyaltyService) SetSegment(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodySetSegment).(dto.SetSegmentRequest)
	ctx := c.Request.Context()

	customer := model.Customer{PhoneNumber: req.PhoneNumber}
	err := customer.GetCustomerByPhone(ctx, svc.DB)
	if errors.Is(err, pgx.ErrNoRows) {
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "customer not found")
		return
	}
	if err == nil {
		err = customer.SetSegment(ctx, svc.DB, req.Segment)
	}
	if err == nil {
		err = customer.GetCustomerByPhone(ctx, svc.DB)
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "SetSegment failed to save: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"customer": customer})
}
