package middleware

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
)

// ValidateStockListRequest binds the stock list's search and filter.
func ValidateStockListRequest(c *gin.Context) {
	req := dto.StockListRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		abortValidation(c, "filter must be all, low, out, expiring or check; by looks like 2026-12-31; q is at most 60 characters")
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Filter == "" {
		req.Filter = "all"
	}

	c.Set(ReqBodyStockList, req)
	c.Next()
}

func skuAndBatch(c *gin.Context) (string, int64, bool) {
	id, err := strconv.ParseInt(c.Param("batch_id"), 10, 64)
	if err != nil || id <= 0 {
		abortNotFound(c, "batch not found")
		return "", 0, false
	}
	return c.Param("sku"), id, true
}

// ValidateCorrectBatchRequest binds a batch correction. A new count needs its reason.
func ValidateCorrectBatchRequest(c *gin.Context) {
	sku, batchID, ok := skuAndBatch(c)
	if !ok {
		return
	}
	req := dto.CorrectBatchRequest{SKU: sku, BatchID: batchID}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "counted_quantity is 0 or more; reason is recount, thawed, expired or damaged; expiry_date looks like 2026-12-31")
		return
	}
	if req.CountedQuantity != nil && req.Reason == "" {
		abortValidation(c, "say why the count changed: recount, thawed, expired or damaged")
		return
	}

	c.Set(ReqBodyCorrectBatch, req)
	c.Next()
}

// ValidateAddBatchRequest binds an expiry date for stock with no batch.
func ValidateAddBatchRequest(c *gin.Context) {
	req := dto.AddBatchRequest{SKU: c.Param("sku")}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "quantity above 0 and expiry_date like 2026-12-31 are required")
		return
	}

	c.Set(ReqBodyAddBatch, req)
	c.Next()
}

// ValidateCountStockRequest binds a shelf count for one product.
func ValidateCountStockRequest(c *gin.Context) {
	req := dto.CountStockRequest{SKU: c.Param("sku")}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "counted_quantity is 0 or more; note is at most 200 characters")
		return
	}
	req.Note = strings.TrimSpace(req.Note)

	c.Set(ReqBodyCountStock, req)
	c.Next()
}

// ValidateResolveNoteRequest binds a fix for one stock note.
func ValidateResolveNoteRequest(c *gin.Context) {
	req := dto.ResolveNoteRequest{SKU: c.Param("sku")}
	id, err := strconv.ParseInt(c.Param("note_id"), 10, 64)
	if err != nil || id <= 0 {
		abortValidation(c, "note id must be a number")
		return
	}
	req.NoteID = id
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "resolution is received_later or dismissed")
		return
	}

	c.Set(ReqBodyResolveNote, req)
	c.Next()
}
