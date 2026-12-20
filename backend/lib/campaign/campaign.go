package campaign

// Segments a message can be sent to.
const (
	SegmentAtRisk     = "at_risk"
	SegmentHousehold  = "household"
	SegmentCommercial = "commercial"
	SegmentAll        = "all"
)

// Template is an approved marketing message: the WhatsApp template name and the plain SMS text.
// Register each WhatsApp template with Meta exactly as written in docs/API.md.
type Template struct {
	Label string `json:"label"`
	SMS   string `json:"sms"`
}

// Templates are the only messages the owner can send to a group.
var Templates = map[string]Template{
	"come_back_v1": {
		Label: "We miss you",
		SMS:   "We miss you! Fresh chicken, fish and turkey are in. Come back this week and earn points on every visit. Reply STOP to stop.",
	},
	"new_stock_v1": {
		Label: "New stock arrived",
		SMS:   "New stock is in today: frozen chicken, turkey, fish and provisions. See you soon! Reply STOP to stop.",
	},
	"bulk_offer_v1": {
		Label: "Bulk buyers",
		SMS:   "Buying in bulk for an event or business? Ask at the till about our bulk prices by the carton. Reply STOP to stop.",
	},
}
