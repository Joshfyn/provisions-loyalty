package service

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// writeCSV sends rows as a CSV download named after the report and month.
func writeCSV(c *gin.Context, name string, header []string, rows [][]string) {
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, name))
	c.Status(http.StatusOK)
	w := csv.NewWriter(c.Writer)
	_ = w.Write(header)
	_ = w.WriteAll(rows)
}

func i64(v int64) string {
	return strconv.FormatInt(v, 10)
}

func optional(v *int64) string {
	if v == nil {
		return ""
	}
	return i64(*v)
}

func (svc *LoyaltyService) reportFailed(c *gin.Context, name string, err error) {
	svc.Logger.Errorf(c.Request, "%s failed to build: %v", name, err)
	respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
}

// GetStockValueReport lists current stock at average cost, with the total.
func (svc *LoyaltyService) GetStockValueReport(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyReport).(dto.ReportRequest)

	rows, err := model.GetStockValueReport(c.Request.Context(), svc.DB)
	if err != nil {
		svc.reportFailed(c, "GetStockValueReport", err)
		return
	}
	var total int64
	for _, r := range rows {
		total += r.ValueKobo
	}

	if req.Format == dto.FormatCSV {
		out := make([][]string, 0, len(rows)+1)
		for _, r := range rows {
			out = append(out, []string{r.Category, r.SKU, r.Name, string(r.UnitType), i64(r.QuantityOnHand), optional(r.AverageCostKobo), i64(r.ValueKobo)})
		}
		out = append(out, []string{"TOTAL", "", "", "", "", "", i64(total)})
		writeCSV(c, "stock-value", []string{"category", "sku", "name", "unit_type", "quantity_on_hand", "average_cost_kobo", "value_kobo"}, out)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total_value_kobo": total})
}

// GetMarginReport lists the month's sales, cost of goods and gross margin per item and category.
func (svc *LoyaltyService) GetMarginReport(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyReport).(dto.ReportRequest)

	items, categories, err := model.GetMarginReport(c.Request.Context(), svc.DB, req.From, req.To)
	if err != nil {
		svc.reportFailed(c, "GetMarginReport", err)
		return
	}

	if req.Format == dto.FormatCSV {
		out := make([][]string, 0, len(items)+len(categories))
		add := func(level string, r model.MarginRow) {
			out = append(out, []string{level, r.Category, r.SKU, r.Name, i64(r.SalesKobo), i64(r.CostKobo), i64(r.MarginKobo), optional(r.MarginBP), i64(r.CostMissingLines)})
		}
		for _, r := range items {
			add("item", r)
		}
		for _, r := range categories {
			add("category", r)
		}
		writeCSV(c, "margin-"+req.Month, []string{"level", "category", "sku", "name", "sales_kobo", "cost_kobo", "margin_kobo", "margin_bp", "cost_missing_lines"}, out)
		return
	}
	c.JSON(http.StatusOK, gin.H{"month": req.Month, "items": items, "categories": categories})
}

// GetLossesReport lists the month's waste and count differences by reason, with cost value.
func (svc *LoyaltyService) GetLossesReport(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyReport).(dto.ReportRequest)

	rows, err := model.GetLossesReport(c.Request.Context(), svc.DB, req.From, req.To)
	if err != nil {
		svc.reportFailed(c, "GetLossesReport", err)
		return
	}
	byReason := map[string]int64{}
	for _, r := range rows {
		byReason[r.Reason] += r.ValueKobo
	}

	if req.Format == dto.FormatCSV {
		out := make([][]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, []string{r.Reason, r.SKU, r.Name, string(r.UnitType), i64(r.QuantityLost), i64(r.ValueKobo)})
		}
		writeCSV(c, "losses-"+req.Month, []string{"reason", "sku", "name", "unit_type", "quantity_lost", "value_kobo"}, out)
		return
	}
	c.JSON(http.StatusOK, gin.H{"month": req.Month, "items": rows, "by_reason_kobo": byReason})
}
