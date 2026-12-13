package service

import (
	"errors"
	"net/http"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (svc *LoyaltyService) LookupOrCreateCustomer(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyLookupOrCreateCustomer).(dto.LookupOrCreateCustomerRequest)

	customer := model.Customer{
		PhoneNumber: req.PhoneNumber,
		FullName:    req.FullName,
	}
	created, err := customer.FindOrCreateCustomer(c.Request.Context(), svc.DB)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error finding or creating customer: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, dto.LookupOrCreateCustomerResponse{Customer: customer, Created: created})
}

func (svc *LoyaltyService) GetCustomerSummary(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCustomerSummary).(dto.CustomerSummaryRequest)
	ctx := c.Request.Context()

	customer := model.Customer{PhoneNumber: req.PhoneNumber}
	err := customer.GetCustomerByPhone(ctx, svc.DB)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "customer not found"})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting customer: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	totals, err := customer.GetCustomerTotals(ctx, svc.DB)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting customer totals: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	topItems, err := customer.GetTopItems(ctx, svc.DB, 5)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting top items: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	recentPoints, err := model.GetRecentPoints(ctx, svc.DB, customer.ID, 10)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting recent points: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	consents, err := model.GetConsents(ctx, svc.DB, customer.ID)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting consent: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	bulkTier, err := model.GetBulkTier(ctx, svc.DB, customer.ID)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting bulk tier: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusOK, dto.CustomerSummaryResponse{
		Customer:         customer,
		TotalSpendKobo:   totals.TotalSpendKobo,
		PointsBalance:    totals.PointsBalance,
		TransactionCount: totals.TransactionCount,
		LineItemsCount:   totals.LineItemsCount,
		LastPurchaseAt:   totals.LastPurchaseAt,
		TopItems:         topItems,
		RecentPoints:     recentPoints,
		Consent:          consents,
		BulkTier:         bulkTier,
	})
}
