package middleware

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"provisions-loyalty/lib/barcode"
	"provisions-loyalty/loyalty/dto"

	"github.com/gin-gonic/gin"
)

func RequireOwnerKey(c *gin.Context) {
	want := os.Getenv("OWNER_API_KEY")
	if want == "" {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "owner routes are off; set OWNER_API_KEY"})
		return
	}
	got := c.GetHeader("X-OWNER-KEY")
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid owner key"})
		return
	}
	c.Next()
}

func normalizeBarcodes(c *gin.Context, codes []dto.BarcodeRequest) bool {
	for i := range codes {
		gtin, err := barcode.Normalize(codes[i].Code)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error() + ": " + codes[i].Code})
			return false
		}
		codes[i].Code = gtin
	}
	return true
}

func normalizePLU(c *gin.Context, plu *string) bool {
	if plu == nil {
		return true
	}
	normalized, err := barcode.NormalizePLU(*plu)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	*plu = normalized
	return true
}

func ValidateCreateProductRequest(c *gin.Context) {
	req := dto.CreateProductRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	req.SKU = strings.TrimSpace(req.SKU)
	req.Category = strings.TrimSpace(req.Category)
	if !normalizePLU(c, req.PLU) || !normalizeBarcodes(c, req.Barcodes) {
		return
	}

	c.Set(ReqBodyCreateProduct, req)
	c.Next()
}

func ValidateUpdateProductRequest(c *gin.Context) {
	req := dto.UpdateProductRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	req.SKU = c.Param("sku")
	if !normalizePLU(c, req.PLU) {
		return
	}
	if req.Barcodes != nil && !normalizeBarcodes(c, *req.Barcodes) {
		return
	}

	c.Set(ReqBodyUpdateProduct, req)
	c.Next()
}

func ValidateLookupRequest(c *gin.Context) {
	req := dto.LookupRequest{}
	switch {
	case c.Query("barcode") != "":
		gtin, err := barcode.Normalize(c.Query("barcode"))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		req.GTIN = gtin
	case c.Query("plu") != "":
		plu, err := barcode.NormalizePLU(c.Query("plu"))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		req.PLU = plu
	default:
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "give barcode or plu"})
		return
	}

	c.Set(ReqBodyLookup, req)
	c.Next()
}

func ValidateCreateCategoryRequest(c *gin.Context) {
	req := dto.CreateCategoryRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	req.Name = strings.TrimSpace(req.Name)

	c.Set(ReqBodyCreateCategory, req)
	c.Next()
}

func ValidateProductFeedRequest(c *gin.Context) {
	req := dto.ProductFeedRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "updated_since must be an RFC 3339 time, limit 1 to 500"})
		return
	}
	if req.Limit == 0 {
		req.Limit = 200
	}

	c.Set(ReqBodyProductFeed, req)
	c.Next()
}
