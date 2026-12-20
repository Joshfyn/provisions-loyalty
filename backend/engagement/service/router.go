package service

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"provisions-loyalty/engagement/dto"
	"provisions-loyalty/engagement/middleware"
	loyaltymiddleware "provisions-loyalty/loyalty/middleware"
)

// NewEngagementRouter builds the routes: health and the provider webhooks.
func NewEngagementRouter(svc *EngagementService) *gin.Engine {
	r := gin.New()
	r.Use(loyaltymiddleware.RequestID, svc.accessLog, svc.recovery())

	r.GET("/health", svc.Health)

	hooks := r.Group("/webhooks")
	hooks.GET("/whatsapp", middleware.ValidateMetaVerifyRequest, svc.VerifyMetaWebhook)
	hooks.POST("/whatsapp", middleware.ValidateMetaWebhook(svc.MetaAppSecret), svc.ReceiveMetaWebhook)
	hooks.POST("/sms", middleware.ValidateTermiiReport(svc.TermiiSecret), svc.ReceiveTermiiReport)

	// the simulator only exists when a simulator provider is set, which production refuses
	if len(svc.simulators()) > 0 {
		svc.wireSimulators()
		sim := r.Group("/dev/simulator")
		sim.GET("", svc.SimulatorPage)
		sim.GET("/messages", svc.SimulatorMessages)
		sim.POST("/reply", middleware.ValidateSimulatorReply, svc.SimulatorReply)
	}

	return r
}

// accessLog writes one line per request with the route pattern.
func (svc *EngagementService) accessLog(c *gin.Context) {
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
	}).Infof(c.Request, "accessLog request handled")
}

// recovery turns a panic into a 500 without gin's request dump.
func (svc *EngagementService) recovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, err any) {
		svc.Logger.Errorf(c.Request, "recovery panic in handler: %v", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, dto.ErrorResponse{Error: dto.CodeInternal, Message: "internal server error"})
	})
}
