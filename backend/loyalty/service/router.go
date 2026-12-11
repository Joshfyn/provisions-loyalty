package service

import (
	"provisions-loyalty/loyalty/middleware"

	"github.com/gin-gonic/gin"
)

func NewLoyaltyRouter(svc *LoyaltyService) *gin.Engine {
	r := gin.Default()

	r.GET("/health", svc.Health)
	r.POST("/api/v1/customers/lookup-or-create", middleware.ValidateLookupOrCreateCustomerRequest, svc.LookupOrCreateCustomer)
	r.GET("/api/v1/customers/:phone/summary", middleware.ValidateCustomerSummaryRequest, svc.GetCustomerSummary)
	r.POST("/api/v1/transactions/sync", middleware.ValidateSyncTransactionsRequest, svc.SyncTransactions)

	return r
}
