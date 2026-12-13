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

// bulkTiers returns the configured tiers, or the defaults when none are set.
func (svc *LoyaltyService) bulkTiers() []model.BulkTier {
	if len(svc.BulkTiers) == 0 {
		return model.DefaultBulkTiers
	}
	return svc.BulkTiers
}

// GetProductPairs lists items often bought together in the last 90 days, most above chance first.
func (svc *LoyaltyService) GetProductPairs(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyProductPairs).(dto.ProductPairsRequest)

	pairs, err := model.GetProductPairs(c.Request.Context(), svc.DB, req.MinBaskets, req.Limit)
	if err != nil {
		svc.Logger.Errorf(c.Request, "GetProductPairs failed to list: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"pairs": pairs})
}

// RefreshCustomerStats runs the nightly refresh now and returns how many customers changed segment.
func (svc *LoyaltyService) RefreshCustomerStats(c *gin.Context) {
	ctx := c.Request.Context()

	var changed int64
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		var err error
		changed, err = model.RefreshAndClassify(ctx, tx, time.Now(), svc.segmentRule(), svc.bulkTiers())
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
