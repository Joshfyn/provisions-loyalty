package service

import (
	"provisions-loyalty/loyalty/middleware"

	"github.com/gin-gonic/gin"
)

func NewLoyaltyRouter(svc *LoyaltyService) *gin.Engine {
	r := gin.Default()

	r.GET("/health", svc.Health)

	till := r.Group("/api/v1", svc.RequireDevice)
	till.POST("/transactions/sync", middleware.ValidateSyncTransactionsRequest, svc.SyncTransactions)

	read := r.Group("/api/v1", svc.RequireDeviceOrOwner)
	read.POST("/customers/lookup-or-create", middleware.ValidateLookupOrCreateCustomerRequest, svc.LookupOrCreateCustomer)
	read.GET("/customers/:phone/summary", middleware.ValidateCustomerSummaryRequest, svc.GetCustomerSummary)
	read.GET("/products", middleware.ValidateProductFeedRequest, svc.ListProducts)
	read.GET("/products/:sku", svc.GetProduct)
	read.GET("/lookup", middleware.ValidateLookupRequest, svc.LookupProduct)
	read.GET("/categories", svc.GetCategories)
	read.GET("/inventory", middleware.ValidateListStockRequest, svc.ListStock)
	read.GET("/inventory/:sku", svc.GetStock)

	owner := r.Group("/api/v1", middleware.RequireOwnerKey)
	owner.POST("/products", middleware.ValidateCreateProductRequest, svc.CreateProduct)
	owner.PATCH("/products/:sku", middleware.ValidateUpdateProductRequest, svc.UpdateProduct)
	owner.POST("/categories", middleware.ValidateCreateCategoryRequest, svc.CreateCategory)

	return r
}
