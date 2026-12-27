package dto

// Error codes for supplier and purchase-order endpoints.
const (
	CodeSupplierExists      = "supplier_exists"
	CodeUnknownProduct      = "unknown_product"
	CodeUnknownLine         = "unknown_line"
	CodeOrderNotEditable    = "order_not_editable"
	CodeOrderNotReceivable  = "order_not_receivable"
	CodeOverReceipt         = "over_receipt"
	CodeOverReturn          = "over_return"
	CodeOrderNotCancellable = "order_not_cancellable"
	CodeNoVendor            = "no_vendor"
	CodeFeedbackTooEarly    = "feedback_too_early"
)

// CreateSupplierRequest is the body for adding a supplier.
type CreateSupplierRequest struct {
	Name         string  `json:"name" binding:"required,max=120"`
	PhoneNumber  *string `json:"phone_number" binding:"omitempty,max=32"`
	Email        *string `json:"email" binding:"omitempty,email,max=120"`
	LeadTimeDays *int    `json:"lead_time_days" binding:"omitempty,min=0,max=365"`
}

// UpdateSupplierRequest changes a supplier's name or contact. Leave a field out to keep it; send "" to clear it.
type UpdateSupplierRequest struct {
	ID          int64   `json:"-"`
	Name        *string `json:"name" binding:"omitempty,min=1,max=120"`
	PhoneNumber *string `json:"phone_number" binding:"omitempty,max=32"`
	Email       *string `json:"email" binding:"omitempty,max=120"`
}

// OrderNotesRequest sets an inbound's notes; "" clears them.
type OrderNotesRequest struct {
	OrderID string `json:"-"`
	Notes   string `json:"notes" binding:"max=1000"`
}

// FeedbackRequest is the owner's rating of the vendor for one inbound.
type FeedbackRequest struct {
	OrderID string  `json:"-"`
	Rating  int     `json:"rating" binding:"required,min=1,max=5"`
	Comment *string `json:"comment" binding:"omitempty,max=500"`
}

// OrderLineRequest is one product on a purchase order.
type OrderLineRequest struct {
	SKU             string  `json:"sku" binding:"required,max=64"`
	PackName        *string `json:"pack_name" binding:"omitempty,max=60"`
	QuantityOrdered int64   `json:"quantity_ordered" binding:"required,gt=0,lte=1000000"`
	UnitCostKobo    int64   `json:"unit_cost_kobo" binding:"gte=0,lte=10000000000"`
}

// CreatePurchaseOrderRequest is the body for a new draft order.
type CreatePurchaseOrderRequest struct {
	SupplierID int64              `json:"supplier_id" binding:"required,gt=0"`
	Reference  *string            `json:"reference" binding:"omitempty,max=60"`
	Notes      *string            `json:"notes" binding:"omitempty,max=1000"`
	Lines      []OrderLineRequest `json:"lines" binding:"required,min=1,max=200,dive"`
}

// ReplaceOrderLinesRequest is the body for changing the lines of a draft order.
type ReplaceOrderLinesRequest struct {
	OrderID string             `json:"-"`
	Lines   []OrderLineRequest `json:"lines" binding:"required,min=1,max=200,dive"`
}

// LineQuantityRequest is a quantity against one order line, in the line's own units.
type LineQuantityRequest struct {
	LineID      int64   `json:"line_id" binding:"required,gt=0"`
	Quantity    int64   `json:"quantity" binding:"required,gt=0,lte=1000000"`
	Reason      *string `json:"reason" binding:"omitempty,max=200"`
	BatchNumber *string `json:"batch_number" binding:"omitempty,max=60"`
	ExpiryDate  *string `json:"expiry_date" binding:"omitempty,datetime=2006-01-02"`
}

// StockEventRequest is the body for receiving a delivery or returning stock.
type StockEventRequest struct {
	OrderID        string                `json:"-"`
	IdempotencyKey string                `json:"idempotency_key" binding:"required,uuid"`
	Lines          []LineQuantityRequest `json:"lines" binding:"required,min=1,max=200,dive"`
}

// ListOrdersRequest picks which orders to list: draft, open, done or cancelled.
type ListOrdersRequest struct {
	Status string `form:"status" binding:"omitempty,oneof=draft open done cancelled"`
}
