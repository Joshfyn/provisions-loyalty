package service

import (
	"net/http"
	"time"

	"provisions-loyalty/loyalty/dto"

	"github.com/gin-gonic/gin"
)

func (svc *LoyaltyService) Health(c *gin.Context) {
	start := time.Now()
	if err := svc.DB.Ping(c.Request.Context()); err != nil {
		svc.Logger.Errorf(c.Request, "Error pinging database: %v", err)
		c.JSON(http.StatusServiceUnavailable, dto.HealthResponse{Status: "degraded", DB: "down"})
		return
	}

	c.JSON(http.StatusOK, dto.HealthResponse{Status: "ok", DB: "up", DBLatencyMs: time.Since(start).Milliseconds()})
}
