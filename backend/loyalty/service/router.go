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

	r.GET("/api/v1/products/:sku", svc.GetProduct)
	r.GET("/api/v1/lookup", middleware.ValidateLookupRequest, svc.LookupProduct)
	r.GET("/api/v1/categories", svc.GetCategories)
	r.GET("/api/v1/inventory", middleware.ValidateListStockRequest, svc.ListStock)
	r.GET("/api/v1/inventory/:sku", svc.GetStock)

	owner := r.Group("/api/v1", middleware.RequireOwnerKey)
	owner.POST("/products", middleware.ValidateCreateProductRequest, svc.CreateProduct)
	owner.PATCH("/products/:sku", middleware.ValidateUpdateProductRequest, svc.UpdateProduct)
	owner.POST("/categories", middleware.ValidateCreateCategoryRequest, svc.CreateCategory)

	return r
}
