package service

import (
	"errors"
	"net/http"
	"strconv"

	"provisions-loyalty/lib/devicekey"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (svc *LoyaltyService) RequireDevice(c *gin.Context) {
	key := c.GetHeader("X-DEVICE-KEY")
	if key == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing device key"})
		return
	}

	var device model.Device
	err := device.GetActiveDeviceByKeyHash(c.Request.Context(), svc.DB, devicekey.Hash(key))
	if errors.Is(err, pgx.ErrNoRows) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid device key"})
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "Error checking device key: %v", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	if svc.Limiter != nil {
		allowed, retryAfter, err := svc.Limiter.Allow(c.Request.Context(), device.ID.String())
		if err != nil {
			svc.Logger.Errorf(c.Request, "Rate limiter unavailable, allowing request: %v", err)
		}
		if !allowed {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests from this till"})
			return
		}
	}

	if err := device.TouchDevice(c.Request.Context(), svc.DB); err != nil {
		svc.Logger.Errorf(c.Request, "Error updating device last seen: %v", err)
	}
	c.Set(middleware.CtxDevice, device)
	c.Next()
}

// RequireDeviceOrOwner lets the owner read what the tills read.
func (svc *LoyaltyService) RequireDeviceOrOwner(c *gin.Context) {
	if c.GetHeader("X-OWNER-KEY") != "" {
		middleware.RequireOwnerKey(c)
		return
	}
	svc.RequireDevice(c)
}
