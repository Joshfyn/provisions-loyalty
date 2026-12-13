package service

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Health reports whether the database answers.
func (svc *EngagementService) Health(c *gin.Context) {
	if err := svc.DB.Ping(c.Request.Context()); err != nil {
		svc.Logger.Errorf(c.Request, "Health failed to ping the database: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "db": "down"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "db": "up"})
}
