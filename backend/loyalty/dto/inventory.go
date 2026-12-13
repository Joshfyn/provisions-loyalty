package dto

type ListStockRequest struct {
	OnlyNegative bool `form:"negative"`
	Limit        int  `form:"limit" binding:"omitempty,min=1,max=500"`
	Offset       int  `form:"offset" binding:"omitempty,min=0"`
}
