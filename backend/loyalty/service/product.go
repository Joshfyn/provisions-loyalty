package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func toPacks(reqs []dto.PackSizeRequest) []model.PackSize {
	packs := make([]model.PackSize, len(reqs))
	for i, r := range reqs {
		packs[i] = model.PackSize{Name: r.Name, QuantityOrGrams: r.QuantityOrGrams}
	}
	return packs
}

func toBarcodes(reqs []dto.BarcodeRequest) []model.Barcode {
	barcodes := make([]model.Barcode, len(reqs))
	for i, r := range reqs {
		barcodes[i] = model.Barcode{GTIN: r.Code, PackName: r.PackName}
	}
	return barcodes
}

// conflictMessage turns a unique or foreign-key violation into a client message.
func conflictMessage(err error) (int, string, bool) {
	if errors.Is(err, model.ErrBarcodeTaken) {
		return http.StatusConflict, "a barcode already belongs to another product", true
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return 0, "", false
	}
	switch pgErr.Code {
	case "23505":
		switch pgErr.ConstraintName {
		case "products_sku_key":
			return http.StatusConflict, "sku already exists", true
		case "products_plu_key":
			return http.StatusConflict, "PLU already belongs to another product", true
		case "categories_name_key":
			return http.StatusConflict, "category already exists", true
		}
	case "23503":
		if strings.Contains(pgErr.ConstraintName, "pack_size_id") {
			return http.StatusConflict, "that pack is used by an order or a reorder setting, so it can't be removed", true
		}
		return http.StatusBadRequest, "parent category does not exist", true
	}
	return 0, "", false
}

func (svc *LoyaltyService) respondProduct(c *gin.Context, status int, sku string) {
	product := model.Product{SKU: sku}
	if err := product.GetProductBySKU(c.Request.Context(), svc.DB); err != nil {
		svc.Logger.Errorf(c.Request, "Error getting product: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(status, product)
}

func (svc *LoyaltyService) CreateProduct(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCreateProduct).(dto.CreateProductRequest)
	ctx := c.Request.Context()

	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		category := model.Category{Name: req.Category}
		if err := category.FindOrCreateCategory(ctx, tx); err != nil {
			return err
		}
		product := model.Product{
			SKU:           req.SKU,
			Name:          req.Name,
			CategoryID:    category.ID,
			UnitType:      req.UnitType,
			UnitPriceKobo: req.UnitPriceKobo,
			PLU:           req.PLU,
			IsActive:      req.IsActive == nil || *req.IsActive,
		}
		if err := product.CreateProduct(ctx, tx); err != nil {
			return err
		}
		if err := product.ReplacePackSizes(ctx, tx, toPacks(req.PackSizes)); err != nil {
			return err
		}
		return product.ReplaceBarcodes(ctx, tx, toBarcodes(req.Barcodes))
	})
	if status, msg, ok := conflictMessage(err); ok {
		c.JSON(status, gin.H{"error": msg})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error creating product: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	svc.respondProduct(c, http.StatusCreated, req.SKU)
}

func (svc *LoyaltyService) UpdateProduct(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyUpdateProduct).(dto.UpdateProductRequest)
	ctx := c.Request.Context()

	product := model.Product{SKU: req.SKU}
	err := product.GetProductBySKU(ctx, svc.DB)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting product: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	err = pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		return applyProductUpdate(ctx, tx, &product, req)
	})
	if status, msg, ok := conflictMessage(err); ok {
		c.JSON(status, gin.H{"error": msg})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error updating product: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	svc.respondProduct(c, http.StatusOK, req.SKU)
}

func applyProductUpdate(ctx context.Context, tx pgx.Tx, product *model.Product, req dto.UpdateProductRequest) error {
	if req.Name != nil {
		product.Name = *req.Name
	}
	if req.Category != nil {
		category := model.Category{Name: *req.Category}
		if err := category.FindOrCreateCategory(ctx, tx); err != nil {
			return err
		}
		product.CategoryID = category.ID
	}
	if req.UnitPriceKobo != nil {
		product.UnitPriceKobo = *req.UnitPriceKobo
	}
	if req.PLU != nil {
		product.PLU = req.PLU
	}
	if req.ClearPLU {
		product.PLU = nil
	}
	if req.IsActive != nil {
		product.IsActive = *req.IsActive
	}
	if err := product.UpdateProduct(ctx, tx); err != nil {
		return err
	}
	if req.PackSizes != nil {
		if err := product.ReplacePackSizes(ctx, tx, toPacks(*req.PackSizes)); err != nil {
			return err
		}
	}
	if req.Barcodes != nil {
		return product.ReplaceBarcodes(ctx, tx, toBarcodes(*req.Barcodes))
	}
	return nil
}

func (svc *LoyaltyService) GetProduct(c *gin.Context) {
	product := model.Product{SKU: c.Param("sku")}
	err := product.GetProductBySKU(c.Request.Context(), svc.DB)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting product: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, product)
}

func (svc *LoyaltyService) LookupProduct(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyLookup).(dto.LookupRequest)
	ctx := c.Request.Context()

	var product model.Product
	var pack *model.PackSize
	var err error
	if req.GTIN != "" {
		pack, err = product.GetProductByBarcode(ctx, svc.DB, req.GTIN)
	} else {
		err = product.GetProductByPLU(ctx, svc.DB, req.PLU)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "no product for that code"})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error looking up product: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, dto.LookupResponse{Product: product, PackSize: pack})
}

func (svc *LoyaltyService) GetCategories(c *gin.Context) {
	var category model.Category
	categories, err := category.GetCategories(c.Request.Context(), svc.DB)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error getting categories: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"categories": categories})
}

func (svc *LoyaltyService) CreateCategory(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCreateCategory).(dto.CreateCategoryRequest)

	category := model.Category{Name: req.Name, ParentID: req.ParentID}
	err := category.CreateCategory(c.Request.Context(), svc.DB)
	if status, msg, ok := conflictMessage(err); ok {
		c.JSON(status, gin.H{"error": msg})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error creating category: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusCreated, category)
}

func (svc *LoyaltyService) ListProducts(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyProductFeed).(dto.ProductFeedRequest)

	since := time.Time{}
	if req.UpdatedSince != nil {
		since = *req.UpdatedSince
	}
	var product model.Product
	products, err := product.GetProductsUpdatedSince(c.Request.Context(), svc.DB, since, req.AfterID, req.Limit)
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error listing products: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	response := dto.ProductFeedResponse{Products: products}
	if len(products) == req.Limit {
		last := products[len(products)-1]
		response.Next = &dto.ProductFeedCursor{UpdatedSince: last.UpdatedAt, AfterID: last.ID}
	}
	c.JSON(http.StatusOK, response)
}
