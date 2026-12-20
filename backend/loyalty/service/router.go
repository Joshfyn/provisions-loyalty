package service

import (
	"provisions-loyalty/loyalty/middleware"

	"github.com/gin-gonic/gin"
)

func NewLoyaltyRouter(svc *LoyaltyService) *gin.Engine {
	r := gin.New()
	r.Use(middleware.RequestID, svc.AccessLog, svc.Recovery())

	r.GET("/health", svc.Health)

	till := r.Group("/api/v1", svc.RequireDevice)
	till.POST("/transactions/sync", middleware.ValidateSyncTransactionsRequest, svc.SyncTransactions)

	read := r.Group("/api/v1", svc.RequireDeviceOrOwner)
	read.POST("/customers/lookup-or-create", middleware.ValidateLookupOrCreateCustomerRequest, svc.LookupOrCreateCustomer)
	read.GET("/customers/:phone/summary", middleware.ValidateCustomerSummaryRequest, svc.GetCustomerSummary)
	read.POST("/customers/:phone/redemptions", middleware.ValidateRedeemPointsRequest, svc.RedeemPoints)
	read.PUT("/customers/:phone/consent", middleware.ValidateSetConsentRequest, svc.SetConsent)
	read.GET("/products", middleware.ValidateProductFeedRequest, svc.ListProducts)
	read.GET("/products/:sku", svc.GetProduct)
	read.GET("/lookup", middleware.ValidateLookupRequest, svc.LookupProduct)
	read.GET("/categories", svc.GetCategories)
	read.GET("/inventory", middleware.ValidateListStockRequest, svc.ListStock)
	read.GET("/inventory/:sku", svc.GetStock)

	r.POST("/api/v1/owner/login", middleware.ValidateOwnerLoginRequest, svc.OwnerLogin)
	r.POST("/api/v1/owner/logout", svc.OwnerLogout)

	owner := r.Group("/api/v1", svc.RequireOwner)
	owner.GET("/dashboard", svc.GetDashboard)
	owner.GET("/exports/customers.csv", svc.ExportCustomers)
	owner.GET("/exports/sales.csv", middleware.ValidateReportRequest, svc.ExportSales)
	owner.GET("/campaigns/templates", svc.GetCampaignTemplates)
	owner.POST("/campaigns", middleware.ValidateCreateCampaignRequest, svc.CreateCampaign)
	owner.POST("/products", middleware.ValidateCreateProductRequest, svc.CreateProduct)
	owner.PATCH("/products/:sku", middleware.ValidateUpdateProductRequest, svc.UpdateProduct)
	owner.POST("/categories", middleware.ValidateCreateCategoryRequest, svc.CreateCategory)
	owner.POST("/customers/:phone/adjustments", middleware.ValidateAdjustPointsRequest, svc.AdjustPoints)
	owner.POST("/messages/inbound", middleware.ValidateInboundMessageRequest, svc.ReceiveInboundMessage)
	owner.PUT("/customers/:phone/segment", middleware.ValidateSetSegmentRequest, svc.SetSegment)
	owner.GET("/analytics/at-risk", middleware.ValidateAtRiskRequest, svc.GetAtRiskCustomers)
	owner.POST("/analytics/refresh", svc.RefreshCustomerStats)
	owner.GET("/analytics/product-pairs", middleware.ValidateProductPairsRequest, svc.GetProductPairs)
	owner.GET("/reports/stock-value", middleware.ValidateReportRequest, svc.GetStockValueReport)
	owner.GET("/reports/margin", middleware.ValidateReportRequest, svc.GetMarginReport)
	owner.GET("/reports/losses", middleware.ValidateReportRequest, svc.GetLossesReport)
	owner.PUT("/products/:sku/reorder", middleware.ValidateSetReorderSettingsRequest, svc.SetReorderSettings)
	owner.GET("/reorder-suggestions", svc.GetReorderSuggestions)
	owner.POST("/reorder-suggestions/build", svc.BuildReorderSuggestions)
	owner.POST("/reorder-suggestions/:id/accept", middleware.ValidateSuggestionIDParam, svc.AcceptReorderSuggestion)
	owner.GET("/inventory/expiring", middleware.ValidateExpiringStockRequest, svc.GetExpiringStock)
	owner.POST("/inventory/waste", middleware.ValidateRecordWasteRequest, svc.RecordWaste)
	owner.POST("/stock-counts", middleware.ValidateStartStockCountRequest, svc.StartStockCount)
	owner.GET("/stock-counts/:id", middleware.ValidateCountIDParam, svc.GetStockCount)
	owner.PUT("/stock-counts/:id/lines", middleware.ValidateRecordCountsRequest, svc.RecordCounts)
	owner.POST("/stock-counts/:id/close", middleware.ValidateCountIDParam, svc.CloseStockCount)
	owner.POST("/stock-counts/:id/approve", middleware.ValidateCountIDParam, svc.ApproveStockCount)

	owner.GET("/suppliers", svc.GetSuppliers)
	owner.POST("/suppliers", middleware.ValidateCreateSupplierRequest, svc.CreateSupplier)
	owner.POST("/purchase-orders", middleware.ValidateCreatePurchaseOrderRequest, svc.CreatePurchaseOrder)
	owner.GET("/purchase-orders/:id", middleware.ValidateOrderIDParam, svc.GetPurchaseOrder)
	owner.PUT("/purchase-orders/:id/lines", middleware.ValidateReplaceOrderLinesRequest, svc.ReplaceOrderLines)
	owner.POST("/purchase-orders/:id/order", middleware.ValidateOrderIDParam, svc.MarkOrdered)
	owner.POST("/purchase-orders/:id/receive", middleware.ValidateStockEventRequest, svc.ReceivePurchaseOrder)
	owner.POST("/purchase-orders/:id/returns", middleware.ValidateStockEventRequest, svc.ReturnToSupplier)

	return r
}
