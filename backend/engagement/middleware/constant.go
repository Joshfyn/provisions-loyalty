package middleware

// Request keys set by middleware and read by handlers.
const (
	ReqBodyMetaWebhook  = "meta_webhook"
	ReqBodyTermiiReport = "termii_report"
	ReqBodyMetaVerify   = "meta_verify"
	ReqBodySimReply     = "simulator_reply"
)

// maxWebhookBody keeps a webhook body small enough to read whole for its signature.
const maxWebhookBody = 1 << 20
