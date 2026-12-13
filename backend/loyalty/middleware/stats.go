package middleware

import (
	"time"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
)

// ValidateSetSegmentRequest binds a segment choice and normalises the phone in the path.
func ValidateSetSegmentRequest(c *gin.Context) {
	req := dto.SetSegmentRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "segment must be household, commercial or auto")
		return
	}
	phoneNumber, ok := phoneParam(c)
	if !ok {
		return
	}
	req.PhoneNumber = phoneNumber

	c.Set(ReqBodySetSegment, req)
	c.Next()
}

// ValidateAtRiskRequest reads paging, 100 by default.
func ValidateAtRiskRequest(c *gin.Context) {
	req := dto.AtRiskRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		abortValidation(c, "limit must be 1 to 500 and offset 0 or more")
		return
	}
	if req.Limit == 0 {
		req.Limit = 100
	}

	c.Set(ReqBodyAtRisk, req)
	c.Next()
}

// ValidateProductPairsRequest reads the pair report settings. Pairs seen fewer than 20 times are never shown.
func ValidateProductPairsRequest(c *gin.Context) {
	req := dto.ProductPairsRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		abortValidation(c, "min_baskets must be 20 or more and limit 1 to 500")
		return
	}
	if req.MinBaskets == 0 {
		req.MinBaskets = 20
	}
	if req.Limit == 0 {
		req.Limit = 50
	}

	c.Set(ReqBodyProductPairs, req)
	c.Next()
}

// lagos is West Africa Time, which has no daylight saving.
var lagos = time.FixedZone("WAT", 3600)

// ValidateReportRequest reads the month, this month by default, and the format, json by default.
func ValidateReportRequest(c *gin.Context) {
	req := dto.ReportRequest{}
	if err := c.ShouldBindQuery(&req); err != nil {
		abortValidation(c, "month must look like 2026-12 and format must be json or csv")
		return
	}
	if req.Format == "" {
		req.Format = dto.FormatJSON
	}
	if req.Month == "" {
		req.Month = time.Now().In(lagos).Format("2006-01")
	}
	start, _ := time.ParseInLocation("2006-01", req.Month, lagos)
	req.From, req.To = start, start.AddDate(0, 1, 0)

	c.Set(ReqBodyReport, req)
	c.Next()
}
