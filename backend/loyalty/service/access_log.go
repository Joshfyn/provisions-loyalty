package service

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"provisions-loyalty/loyalty/dto"
)

// AccessLog writes one line per request with the route pattern, never the real path, which can hold a phone number.
func (svc *LoyaltyService) AccessLog(c *gin.Context) {
	start := time.Now()
	c.Next()

	route := c.FullPath()
	if route == "" {
		route = "unmatched"
	}
	svc.Logger.WithFields(logrus.Fields{
		"route":     route,
		"status":    c.Writer.Status(),
		"latencyMS": time.Since(start).Milliseconds(),
	}).Infof(c.Request, "AccessLog request handled")
}

// Recovery turns a panic into a 500 and logs it with the request ID, without gin's request dump of headers and keys.
func (svc *LoyaltyService) Recovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, err any) {
		svc.Logger.Errorf(c.Request, "Recovery panic in handler: %v", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, dto.ErrorResponse{Error: dto.CodeInternal, Message: "internal server error"})
	})
}
