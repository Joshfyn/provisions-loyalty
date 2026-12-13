package dto

import (
	"time"

	"provisions-loyalty/lib/pricing"
	"provisions-loyalty/loyalty/model"
)

type PackSizeRequest struct {
	Name            string `json:"name" binding:"required,max=60"`
	QuantityOrGrams int64  `json:"quantity_or_grams" binding:"required,gt=0,lte=1000000000"`
}

type BarcodeRequest struct {
	Code     string  `json:"code" binding:"required,max=20"`
	PackName *string `json:"pack_name" binding:"omitempty,max=60"`
}

type CreateProductRequest struct {
	SKU           string            `json:"sku" binding:"required,max=64"`
	Name          string            `json:"name" binding:"required,max=120"`
	Category      string            `json:"category" binding:"required,max=60"`
	UnitType      pricing.UnitType  `json:"unit_type" binding:"required,oneof=unit weight_grams"`
	UnitPriceKobo int64             `json:"unit_price_kobo" binding:"gte=0,lte=1000000000"`
	PLU           *string           `json:"plu"`
	IsActive      *bool             `json:"is_active"`
	PackSizes     []PackSizeRequest `json:"pack_sizes" binding:"omitempty,dive"`
	Barcodes      []BarcodeRequest  `json:"barcodes" binding:"omitempty,dive"`
}

type UpdateProductRequest struct {
	SKU           string             `json:"-"`
	Name          *string            `json:"name" binding:"omitempty,min=1,max=120"`
	Category      *string            `json:"category" binding:"omitempty,min=1,max=60"`
	UnitPriceKobo *int64             `json:"unit_price_kobo" binding:"omitempty,gte=0,lte=1000000000"`
	PLU           *string            `json:"plu"`
	ClearPLU      bool               `json:"clear_plu"`
	IsActive      *bool              `json:"is_active"`
	PackSizes     *[]PackSizeRequest `json:"pack_sizes" binding:"omitempty,dive"`
	Barcodes      *[]BarcodeRequest  `json:"barcodes" binding:"omitempty,dive"`
}

type LookupRequest struct {
	GTIN string
	PLU  string
}

type LookupResponse struct {
	Product  model.Product   `json:"product"`
	PackSize *model.PackSize `json:"pack_size"`
}

type CreateCategoryRequest struct {
	Name     string `json:"name" binding:"required,max=60"`
	ParentID *int64 `json:"parent_id"`
}

type ProductFeedRequest struct {
	UpdatedSince *time.Time `form:"updated_since" time_format:"2006-01-02T15:04:05Z07:00"`
	AfterID      int64      `form:"after_id" binding:"omitempty,min=0"`
	Limit        int        `form:"limit" binding:"omitempty,min=1,max=500"`
}

type ProductFeedCursor struct {
	UpdatedSince time.Time `json:"updated_since"`
	AfterID      int64     `json:"after_id"`
}

type ProductFeedResponse struct {
	Products []model.Product    `json:"products"`
	Next     *ProductFeedCursor `json:"next"`
}
