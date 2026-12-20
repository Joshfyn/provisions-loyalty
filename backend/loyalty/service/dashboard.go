package service

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/campaign"
	"provisions-loyalty/lib/ownerauth"
	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// GetDashboard returns the owner's figures in one response.
func (svc *LoyaltyService) GetDashboard(c *gin.Context) {
	d, err := model.GetDashboard(c.Request.Context(), svc.DB, time.Now())
	if err != nil {
		svc.Logger.Errorf(c.Request, "GetDashboard failed to build: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, d)
}

func timeOrEmpty(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ExportCustomers downloads every customer as CSV, with phone numbers masked.
func (svc *LoyaltyService) ExportCustomers(c *gin.Context) {
	rows, err := model.GetCustomerExport(c.Request.Context(), svc.DB)
	if err != nil {
		svc.reportFailed(c, "ExportCustomers", err)
		return
	}
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, []string{
			r.ID, ownerauth.MaskPhone(r.PhoneNumber), strOrEmpty(r.Name), r.Segment, strOrEmpty(r.BulkTier),
			i64(r.Visits90d), i64(r.Spend90dKobo), timeOrEmpty(r.LastVisitAt), i64(r.PointsBalance),
			strconv.FormatBool(r.WhatsApp), strconv.FormatBool(r.SMS),
		})
	}
	writeCSV(c, "customers", []string{"customer_id", "phone", "name", "segment", "bulk_tier", "visits_90d", "spend_90d_kobo", "last_visit_at", "points_balance", "whatsapp_consent", "sms_consent"}, out)
}

// ExportSales downloads a month of sales as CSV, with customers' phone numbers masked.
func (svc *LoyaltyService) ExportSales(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyReport).(dto.ReportRequest)

	rows, err := model.GetSalesExport(c.Request.Context(), svc.DB, req.From, req.To)
	if err != nil {
		svc.reportFailed(c, "ExportSales", err)
		return
	}
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		phone := ""
		if r.PhoneNumber != nil {
			phone = ownerauth.MaskPhone(*r.PhoneNumber)
		}
		out = append(out, []string{r.ID, r.OccurredAt.UTC().Format(time.RFC3339), i64(r.TotalKobo), r.PaymentMethod, phone, strOrEmpty(r.Till), i64(r.PointsAwarded)})
	}
	writeCSV(c, "sales-"+req.Month, []string{"transaction_id", "occurred_at", "total_kobo", "payment_method", "customer_phone", "till", "points_awarded"}, out)
}

// GetCampaignTemplates lists the approved messages the owner can send to a segment.
func (svc *LoyaltyService) GetCampaignTemplates(c *gin.Context) {
	list := make([]dto.TemplateOption, 0, len(campaign.Templates))
	for name, t := range campaign.Templates {
		list = append(list, dto.TemplateOption{Name: name, Template: t})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	c.JSON(http.StatusOK, gin.H{"templates": list})
}

// CreateCampaign sends an approved message to a segment, once per customer per day, only to those who agreed.
func (svc *LoyaltyService) CreateCampaign(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCreateCampaign).(dto.CreateCampaignRequest)
	ctx := c.Request.Context()

	cp := model.Campaign{Segment: req.Segment, Template: req.Template}
	cp.IdempotencyKey.UnmarshalText([]byte(req.IdempotencyKey)) //nolint:errcheck // checked by the binding tag
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		return cp.CreateCampaign(ctx, tx)
	})
	if err != nil {
		svc.Logger.Errorf(c.Request, "CreateCampaign failed to queue: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusCreated, cp)
}
