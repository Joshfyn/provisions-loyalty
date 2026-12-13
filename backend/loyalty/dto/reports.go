package dto

import "time"

// Report formats.
const (
	FormatJSON = "json"
	FormatCSV  = "csv"
)

// ReportRequest picks the month, as YYYY-MM in Lagos time, and json or csv.
type ReportRequest struct {
	Month  string `form:"month" binding:"omitempty,datetime=2006-01"`
	Format string `form:"format" binding:"omitempty,oneof=json csv"`
	From   time.Time
	To     time.Time
}
