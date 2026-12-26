package service

import (
	"crypto/subtle"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/lib"
	"provisions-loyalty/lib/ownerauth"
	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

const (
	// OwnerCookie holds the owner's session token.
	OwnerCookie     = "owner_session"
	ownerSessionAge = 12 * time.Hour
	loginLimitKey   = "owner-login"
)

// setOwnerCookie writes the session cookie. HttpOnly keeps it from scripts; SameSite Strict stops other sites using it.
func setOwnerCookie(c *gin.Context, token string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     OwnerCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   lib.IsProduction(),
		SameSite: http.SameSiteStrictMode,
	})
}

// OwnerLogin checks the owner's password and starts a 12-hour session.
func (svc *LoyaltyService) OwnerLogin(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyOwnerLogin).(dto.OwnerLoginRequest)
	ctx := c.Request.Context()

	if svc.OwnerPasswordHash == "" {
		respondWithError(c, http.StatusServiceUnavailable, dto.CodeOwnerRoutesOff, "owner login is off; set OWNER_PASSWORD_HASH")
		return
	}
	if svc.Limiter != nil {
		if allowed, retryAfter, err := svc.Limiter.Allow(ctx, loginLimitKey); err == nil && !allowed {
			c.Header("Retry-After", time.Duration(retryAfter*int(time.Second)).String())
			respondWithError(c, http.StatusTooManyRequests, dto.CodeTooManyAttempts, "too many login attempts; wait a minute")
			return
		}
	}

	ok, err := ownerauth.VerifyPassword(req.Password, svc.OwnerPasswordHash)
	if err != nil {
		svc.Logger.Errorf(c.Request, "OwnerLogin failed to read the password hash: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	if !ok {
		respondWithError(c, http.StatusUnauthorized, dto.CodeUnauthorized, "wrong password")
		return
	}

	token, hash, err := ownerauth.NewSessionToken()
	if err == nil {
		err = model.CreateOwnerSession(ctx, svc.DB, hash, time.Now().Add(ownerSessionAge))
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "OwnerLogin failed to start a session: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	setOwnerCookie(c, token, int(ownerSessionAge.Seconds()))
	c.Status(http.StatusNoContent)
}

// OwnerLogout ends the session.
func (svc *LoyaltyService) OwnerLogout(c *gin.Context) {
	if token, err := c.Cookie(OwnerCookie); err == nil && token != "" {
		if err := model.DeleteOwnerSession(c.Request.Context(), svc.DB, ownerauth.HashToken(token)); err != nil {
			svc.Logger.Errorf(c.Request, "OwnerLogout failed to end the session: %v", err)
		}
	}
	setOwnerCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

// isOwner reports whether the request carries the owner key or a live owner session.
func (svc *LoyaltyService) isOwner(c *gin.Context) (bool, error) {
	key := os.Getenv("OWNER_API_KEY")
	if got := c.GetHeader("X-OWNER-KEY"); got != "" && key != "" && subtle.ConstantTimeCompare([]byte(got), []byte(key)) == 1 {
		return true, nil
	}
	if token, err := c.Cookie(OwnerCookie); err == nil && token != "" {
		return model.OwnerSessionValid(c.Request.Context(), svc.DB, ownerauth.HashToken(token))
	}
	return false, nil
}

// RequireOwner lets in the owner by session cookie or by X-OWNER-KEY, and refuses everyone else with 401.
func (svc *LoyaltyService) RequireOwner(c *gin.Context) {
	ok, err := svc.isOwner(c)
	if err != nil {
		svc.Logger.Errorf(c.Request, "RequireOwner failed to check the session: %v", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, dto.ErrorResponse{Error: dto.CodeInternal, Message: "internal server error"})
		return
	}
	if ok {
		c.Next()
		return
	}
	if os.Getenv("OWNER_API_KEY") == "" && svc.OwnerPasswordHash == "" {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "owner routes are off; set OWNER_API_KEY or OWNER_PASSWORD_HASH"})
		return
	}
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid owner key", "message": "log in as the owner"})
}
