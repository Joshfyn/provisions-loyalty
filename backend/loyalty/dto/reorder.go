package dto

// Error codes for reorder endpoints.
const CodeSuggestionNotOpen = "suggestion_not_open"

// SetReorderSettingsRequest is when to alert for an item and how to reorder it. Quantities are grams for weighed items.
type SetReorderSettingsRequest struct {
	SKU          string  `json:"-"`
	ReorderPoint int64   `json:"reorder_point" binding:"gte=0,lte=1000000000"`
	SafetyStock  int64   `json:"safety_stock" binding:"gte=0,lte=1000000000"`
	SupplierID   *int64  `json:"supplier_id" binding:"omitempty,gt=0"`
	PackName     *string `json:"pack_name" binding:"omitempty,max=60"`
}
