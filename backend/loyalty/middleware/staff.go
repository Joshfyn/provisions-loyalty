package middleware

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"

	"provisions-loyalty/lib/barcode"
	"provisions-loyalty/loyalty/dto"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,32}$`)

func abortNotFound(c *gin.Context, message string) {
	c.AbortWithStatusJSON(http.StatusNotFound, dto.ErrorResponse{Error: dto.CodeNotFound, Message: message})
}

// ValidateStaffLoginRequest binds the staff login body.
func ValidateStaffLoginRequest(c *gin.Context) {
	req := dto.StaffLoginRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "username and a PIN of 4 to 8 digits are required")
		return
	}
	req.Username = strings.ToLower(strings.TrimSpace(req.Username))

	c.Set(ReqBodyStaffLogin, req)
	c.Next()
}

// ValidateCreateStaffRequest binds a new staff member.
func ValidateCreateStaffRequest(c *gin.Context) {
	req := dto.CreateStaffRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "name, username and a PIN of 4 to 8 digits are required")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	if req.Name == "" || !usernamePattern.MatchString(req.Username) {
		abortValidation(c, "username must be 3 to 32 letters, digits, dots, dashes or underscores")
		return
	}

	c.Set(ReqBodyCreateStaff, req)
	c.Next()
}

// ValidateUpdateStaffRequest binds a change to a staff member.
func ValidateUpdateStaffRequest(c *gin.Context) {
	req := dto.UpdateStaffRequest{StaffID: c.Param("id")}
	if _, err := uuid.FromString(req.StaffID); err != nil {
		abortNotFound(c, "staff member not found")
		return
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.IsActive == nil && req.PIN == nil) {
		abortValidation(c, "send is_active or a new PIN of 4 to 8 digits")
		return
	}

	c.Set(ReqBodyUpdateStaff, req)
	c.Next()
}

// ValidateStaffReceiveRequest binds a delivery received against an order.
func ValidateStaffReceiveRequest(c *gin.Context) {
	id, ok := orderIDParam(c)
	if !ok {
		return
	}
	req := dto.StaffReceiveRequest{OrderID: id}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "idempotency_key is required; each line needs line_id and a quantity; dates look like 2026-12-20")
		return
	}
	if len(req.Lines) == 0 && len(req.UnknownItems) == 0 {
		abortValidation(c, "count at least one item")
		return
	}
	if !trimUnknownItems(c, req.UnknownItems) {
		return
	}

	c.Set(ReqBodyStaffReceive, req)
	c.Next()
}

// ValidateUnplannedDeliveryRequest binds a delivery that came with no order.
func ValidateUnplannedDeliveryRequest(c *gin.Context) {
	req := dto.UnplannedDeliveryRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "idempotency_key and supplier_id are required; each line needs sku and a quantity; dates look like 2026-12-20")
		return
	}
	if len(req.Lines) == 0 && len(req.UnknownItems) == 0 {
		abortValidation(c, "count at least one item")
		return
	}
	if !trimUnknownItems(c, req.UnknownItems) {
		return
	}

	c.Set(ReqBodyUnplannedDelivery, req)
	c.Next()
}

// trimUnknownItems tidies names and keeps only barcodes with a valid check digit.
func trimUnknownItems(c *gin.Context, items []dto.UnknownItemRequest) bool {
	for i := range items {
		items[i].Name = strings.TrimSpace(items[i].Name)
		if items[i].Name == "" {
			abortValidation(c, "each unknown item needs a name")
			return false
		}
		if items[i].Barcode != nil {
			gtin, err := barcode.Normalize(*items[i].Barcode)
			if err != nil {
				abortValidation(c, "barcode "+*items[i].Barcode+" is not valid; check the digits or leave it out")
				return false
			}
			items[i].Barcode = &gtin
		}
	}
	return true
}

// ValidateProductSearchRequest binds a product search. All digits searches by barcode.
func ValidateProductSearchRequest(c *gin.Context) {
	req := dto.ProductSearchRequest{}
	if err := c.ShouldBindQuery(&req); err != nil || strings.TrimSpace(req.Query) == "" {
		abortValidation(c, "q is required")
		return
	}
	req.Query = strings.TrimSpace(req.Query)

	c.Set(ReqBodyProductSearch, req)
	c.Next()
}

// ValidateSetLineCostsRequest binds costs for a delivery's lines.
func ValidateSetLineCostsRequest(c *gin.Context) {
	id, ok := orderIDParam(c)
	if !ok {
		return
	}
	req := dto.SetLineCostsRequest{OrderID: id}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "lines need line_id and unit_cost_kobo of 0 or more")
		return
	}

	c.Set(ReqBodySetLineCosts, req)
	c.Next()
}

// ValidateResolveUnknownItemRequest binds a link to a product, or a dismissal.
func ValidateResolveUnknownItemRequest(c *gin.Context) {
	id, ok := orderIDParam(c)
	if !ok {
		return
	}
	itemID, err := strconv.ParseInt(c.Param("item_id"), 10, 64)
	if err != nil || itemID <= 0 {
		abortNotFound(c, "item not found")
		return
	}
	req := dto.ResolveUnknownItemRequest{OrderID: id, ItemID: itemID}
	if err := c.ShouldBindJSON(&req); err != nil || (req.SKU == nil) == !req.Dismiss {
		abortValidation(c, "send the sku of the product it is, or dismiss: true")
		return
	}

	c.Set(ReqBodyResolveUnknownItem, req)
	c.Next()
}
