package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/phone"
	"provisions-loyalty/loyalty/dto"
)

func abortValidation(c *gin.Context, message string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, dto.ErrorResponse{Error: dto.CodeValidation, Message: message})
}

func orderIDParam(c *gin.Context) (string, bool) {
	id := c.Param("id")
	if _, err := uuid.FromString(id); err != nil {
		c.AbortWithStatusJSON(http.StatusNotFound, dto.ErrorResponse{Error: dto.CodeNotFound, Message: "purchase order not found"})
		return "", false
	}
	return id, true
}

// ValidateCreateSupplierRequest binds the new-supplier body and normalises its phone number.
func ValidateCreateSupplierRequest(c *gin.Context) {
	req := dto.CreateSupplierRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "name is required; lead_time_days must be 0 to 365")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.PhoneNumber != nil {
		normalized, err := phone.Normalize(*req.PhoneNumber)
		if err != nil {
			abortValidation(c, "phone_number is not a valid Nigerian mobile number")
			return
		}
		req.PhoneNumber = &normalized
	}

	c.Set(ReqBodyCreateSupplier, req)
	c.Next()
}

// ValidateCreatePurchaseOrderRequest binds the new-order body.
func ValidateCreatePurchaseOrderRequest(c *gin.Context) {
	req := dto.CreatePurchaseOrderRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "supplier_id and at least one line with sku and quantity_ordered are required")
		return
	}

	c.Set(ReqBodyCreatePurchaseOrder, req)
	c.Next()
}

// ValidateReplaceOrderLinesRequest binds new lines for a draft order.
func ValidateReplaceOrderLinesRequest(c *gin.Context) {
	req := dto.ReplaceOrderLinesRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "at least one line with sku and quantity_ordered is required")
		return
	}
	id, ok := orderIDParam(c)
	if !ok {
		return
	}
	req.OrderID = id

	c.Set(ReqBodyReplaceOrderLines, req)
	c.Next()
}

// ValidateStockEventRequest binds a receipt or return against an order.
func ValidateStockEventRequest(c *gin.Context) {
	req := dto.StockEventRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "idempotency_key and at least one line with line_id and quantity are required")
		return
	}
	id, ok := orderIDParam(c)
	if !ok {
		return
	}
	req.OrderID = id

	c.Set(ReqBodyStockEvent, req)
	c.Next()
}

// ValidateOrderIDParam checks the order ID in the path.
func ValidateOrderIDParam(c *gin.Context) {
	id, ok := orderIDParam(c)
	if !ok {
		return
	}

	c.Set(ReqBodyOrderID, id)
	c.Next()
}

// ValidateListOrdersRequest binds which orders to list, open by default.
func ValidateListOrdersRequest(c *gin.Context) {
	req := dto.ListOrdersRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		abortValidation(c, "status must be draft, open, done or cancelled")
		return
	}
	if req.Status == "" {
		req.Status = "open"
	}

	c.Set(ReqBodyListOrders, req)
	c.Next()
}
