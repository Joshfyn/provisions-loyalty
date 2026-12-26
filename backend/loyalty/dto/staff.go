package dto

// Error codes for staff and receiving endpoints.
const (
	CodeStaffLocked      = "staff_locked"
	CodeUsernameTaken    = "username_taken"
	CodeCostAlreadySet   = "cost_already_set"
	CodeItemResolved     = "item_resolved"
	CodeUnitMismatch     = "unit_mismatch"
	CodeReviewIncomplete = "review_incomplete"
)

// StaffLoginRequest is a staff member's username and PIN.
type StaffLoginRequest struct {
	Username string `json:"username" binding:"required,max=32"`
	PIN      string `json:"pin" binding:"required,numeric,min=4,max=8"`
}

// CreateStaffRequest is the body for adding a staff member.
type CreateStaffRequest struct {
	Name     string `json:"name" binding:"required,max=80"`
	Username string `json:"username" binding:"required,min=3,max=32"`
	PIN      string `json:"pin" binding:"required,numeric,min=4,max=8"`
}

// UpdateStaffRequest switches a staff member on or off, or sets a new PIN.
type UpdateStaffRequest struct {
	StaffID  string  `json:"-"`
	IsActive *bool   `json:"is_active"`
	PIN      *string `json:"pin" binding:"omitempty,numeric,min=4,max=8"`
}

// UnknownItemRequest is something delivered that is not in the system. Quantity is items, or grams when weighed.
type UnknownItemRequest struct {
	Name       string  `json:"name" binding:"required,max=120"`
	Barcode    *string `json:"barcode" binding:"omitempty,numeric,min=6,max=14"`
	UnitType   string  `json:"unit_type" binding:"required,oneof=unit weight_grams"`
	Quantity   int64   `json:"quantity" binding:"required,gt=0,lte=10000000"`
	ExpiryDate *string `json:"expiry_date" binding:"omitempty,datetime=2006-01-02"`
	Note       *string `json:"note" binding:"omitempty,max=300"`
}

// StaffReceiveRequest is a delivery received against an order. More than ordered is accepted and flagged.
type StaffReceiveRequest struct {
	OrderID        string                `json:"-"`
	IdempotencyKey string                `json:"idempotency_key" binding:"required,uuid"`
	Lines          []LineQuantityRequest `json:"lines" binding:"max=200,dive"`
	UnknownItems   []UnknownItemRequest  `json:"unknown_items" binding:"max=50,dive"`
}

// UnplannedLineRequest is a product in a delivery with no order: packs when pack_name is set,
// otherwise items, or grams for weighed products.
type UnplannedLineRequest struct {
	SKU         string  `json:"sku" binding:"required,max=64"`
	PackName    *string `json:"pack_name" binding:"omitempty,max=60"`
	Quantity    int64   `json:"quantity" binding:"required,gt=0,lte=10000000"`
	BatchNumber *string `json:"batch_number" binding:"omitempty,max=60"`
	ExpiryDate  *string `json:"expiry_date" binding:"omitempty,datetime=2006-01-02"`
}

// UnplannedDeliveryRequest is a delivery that came with no order. The idempotency key becomes its ID.
// The supplier is optional, for stock the owner bought themselves.
type UnplannedDeliveryRequest struct {
	IdempotencyKey string                 `json:"idempotency_key" binding:"required,uuid"`
	SupplierID     *int64                 `json:"supplier_id" binding:"omitempty,gt=0"`
	Reference      *string                `json:"reference" binding:"omitempty,max=60"`
	Lines          []UnplannedLineRequest `json:"lines" binding:"max=200,dive"`
	UnknownItems   []UnknownItemRequest   `json:"unknown_items" binding:"max=50,dive"`
}

// ProductSearchRequest finds products by barcode or by words in the name or SKU.
type ProductSearchRequest struct {
	Query string `form:"q" binding:"required,max=60"`
}

// LineCostRequest is the cost of one ordered pack, or of one item or kilogram when loose.
type LineCostRequest struct {
	LineID       int64 `json:"line_id" binding:"required,gt=0"`
	UnitCostKobo int64 `json:"unit_cost_kobo" binding:"gte=0,lte=10000000000"`
}

// SetLineCostsRequest enters costs for lines that have none.
type SetLineCostsRequest struct {
	OrderID string            `json:"-"`
	Lines   []LineCostRequest `json:"lines" binding:"required,min=1,max=200,dive"`
}

// ResolveUnknownItemRequest links an unknown item to a product by SKU, or dismisses it.
type ResolveUnknownItemRequest struct {
	OrderID string  `json:"-"`
	ItemID  int64   `json:"-"`
	SKU     *string `json:"sku" binding:"omitempty,max=64"`
	Dismiss bool    `json:"dismiss"`
}
