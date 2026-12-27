package middleware

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/phone"
	"provisions-loyalty/loyalty/dto"
)

// emailPattern matches the suppliers.email check in the database.
var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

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

// ValidateCreateSupplierRequest binds the new-supplier body, normalises its phone number and requires a way to reach them.
func ValidateCreateSupplierRequest(c *gin.Context) {
	req := dto.CreateSupplierRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "name is required; email must be an email address; lead_time_days must be 0 to 365")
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
	if req.PhoneNumber == nil && req.Email == nil {
		abortValidation(c, "give a phone_number or an email to reach the vendor")
		return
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
	if !req.IsTrip && req.SupplierID == 0 {
		abortValidation(c, "supplier_id is required, unless is_trip is true")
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

// ValidateUpdateSupplierRequest binds a supplier change and normalises its contact details.
func ValidateUpdateSupplierRequest(c *gin.Context) {
	req := dto.UpdateSupplierRequest{}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		abortValidation(c, "supplier id must be a number")
		return
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "name is 1 to 120 characters")
		return
	}
	req.ID = id
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		req.Name = &name
	}
	if req.PhoneNumber != nil && strings.TrimSpace(*req.PhoneNumber) != "" {
		normalized, err := phone.Normalize(*req.PhoneNumber)
		if err != nil {
			abortValidation(c, "phone_number is not a valid Nigerian mobile number")
			return
		}
		req.PhoneNumber = &normalized
	}
	if req.Email != nil {
		email := strings.TrimSpace(*req.Email)
		if email != "" && !emailPattern.MatchString(email) {
			abortValidation(c, "email must be an email address")
			return
		}
		req.Email = &email
	}

	c.Set(ReqBodyUpdateSupplier, req)
	c.Next()
}

// ValidateOrderNotesRequest binds an inbound's notes.
func ValidateOrderNotesRequest(c *gin.Context) {
	req := dto.OrderNotesRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "notes is at most 1000 characters")
		return
	}
	id, ok := orderIDParam(c)
	if !ok {
		return
	}
	req.OrderID = id
	req.Notes = strings.TrimSpace(req.Notes)

	c.Set(ReqBodyOrderNotes, req)
	c.Next()
}

// ValidateFeedbackRequest binds the owner's rating of a vendor for one inbound.
func ValidateFeedbackRequest(c *gin.Context) {
	req := dto.FeedbackRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "rating is 1 to 5; comment is at most 500 characters")
		return
	}
	id, ok := orderIDParam(c)
	if !ok {
		return
	}
	req.OrderID = id
	if req.Comment != nil {
		comment := strings.TrimSpace(*req.Comment)
		req.Comment = &comment
		if comment == "" {
			req.Comment = nil
		}
	}

	c.Set(ReqBodyFeedback, req)
	c.Next()
}

// tripLineParam reads the order and line IDs of a shopping list line from the path.
func tripLineParam(c *gin.Context) (dto.TripLineParams, bool) {
	id, ok := orderIDParam(c)
	if !ok {
		return dto.TripLineParams{}, false
	}
	lineID, err := strconv.ParseInt(c.Param("line_id"), 10, 64)
	if err != nil || lineID <= 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, dto.ErrorResponse{Error: dto.CodeNotFound, Message: "line not found"})
		return dto.TripLineParams{}, false
	}
	return dto.TripLineParams{OrderID: id, LineID: lineID}, true
}

// ValidateAddTripLineRequest binds an item added to a shopping list, planned or bought.
func ValidateAddTripLineRequest(c *gin.Context) {
	req := dto.AddTripLineRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "client_key and sku are required; bought needs quantity above 0 and paid_kobo")
		return
	}
	if (req.PlannedQuantity == nil) == (req.Bought == nil) {
		abortValidation(c, "give planned_quantity for an item to buy, or bought for one already bought")
		return
	}
	id, ok := orderIDParam(c)
	if !ok {
		return
	}
	req.OrderID = id

	c.Set(ReqBodyAddTripLine, req)
	c.Next()
}

// ValidateSetTripLineRequest binds a shopping list tick: bought needs what was bought.
func ValidateSetTripLineRequest(c *gin.Context) {
	req := dto.SetTripLineRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "state is bought, not_found or to_buy; bought needs quantity above 0 and paid_kobo")
		return
	}
	if req.State == "bought" && req.Bought == nil {
		abortValidation(c, "bought needs quantity and paid_kobo")
		return
	}
	params, ok := tripLineParam(c)
	if !ok {
		return
	}
	req.OrderID, req.LineID = params.OrderID, params.LineID

	c.Set(ReqBodySetTripLine, req)
	c.Next()
}

// ValidateTripLineParam binds a shopping list line named in the path.
func ValidateTripLineParam(c *gin.Context) {
	params, ok := tripLineParam(c)
	if !ok {
		return
	}

	c.Set(ReqBodyTripLine, params)
	c.Next()
}
