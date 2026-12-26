package dto

// StockListRequest searches and filters the owner's stock list.
type StockListRequest struct {
	Query  string `form:"q" binding:"max=60"`
	Filter string `form:"filter" binding:"omitempty,oneof=all low out expiring"`
}
