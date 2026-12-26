package dto

// StockListRequest searches and filters the owner's stock list. By is the expiring-by date, a week ahead by default.
type StockListRequest struct {
	Query  string `form:"q" binding:"max=60"`
	Filter string `form:"filter" binding:"omitempty,oneof=all low out expiring check"`
	By     string `form:"by" binding:"omitempty,datetime=2006-01-02"`
}

// Error codes for stock corrections.
const (
	CodeNothingToChange  = "nothing_to_change"
	CodeNoUnbatchedStock = "no_unbatched_stock"
	CodeWasteMustReduce  = "waste_must_reduce"
)

// CorrectBatchRequest corrects one batch: a new count with its reason, a new expiry date, or both.
// Counts are grams for weighed products and items for the rest.
type CorrectBatchRequest struct {
	SKU             string  `json:"-"`
	BatchID         int64   `json:"-"`
	CountedQuantity *int64  `json:"counted_quantity" binding:"omitempty,gte=0,lte=1000000000"`
	Reason          string  `json:"reason" binding:"omitempty,oneof=recount thawed expired damaged"`
	ExpiryDate      *string `json:"expiry_date" binding:"omitempty,datetime=2006-01-02"`
	ClearExpiry     bool    `json:"clear_expiry"`
}

// AddBatchRequest gives stock with no batch an expiry date.
type AddBatchRequest struct {
	SKU         string  `json:"-"`
	Quantity    int64   `json:"quantity" binding:"required,gt=0,lte=1000000000"`
	ExpiryDate  string  `json:"expiry_date" binding:"required,datetime=2006-01-02"`
	BatchNumber *string `json:"batch_number" binding:"omitempty,max=60"`
}

// Error codes for stock notes.
const CodeNoteNotOpen = "note_not_open"

// CountStockRequest is what was counted on the shelf: items, or grams for weighed products.
type CountStockRequest struct {
	SKU             string `json:"-"`
	CountedQuantity *int64 `json:"counted_quantity" binding:"required,gte=0,lte=100000000"`
	Note            string `json:"note" binding:"max=200"`
}

// ResolveNoteRequest fixes a stock note without a count: received_later or dismissed.
type ResolveNoteRequest struct {
	SKU        string `json:"-"`
	NoteID     int64  `json:"-"`
	Resolution string `json:"resolution" binding:"required,oneof=received_later dismissed"`
}
