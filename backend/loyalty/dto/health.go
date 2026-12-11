package dto

type HealthResponse struct {
	Status      string `json:"status"`
	DB          string `json:"db"`
	DBLatencyMs int64  `json:"db_latency_ms,omitempty"`
}
