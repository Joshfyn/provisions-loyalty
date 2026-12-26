package service

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"provisions-loyalty/lib"
	"provisions-loyalty/lib/ownerauth"
	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// dummyPINHash is checked when a username is unknown, so the answer takes as long as a wrong PIN.
var dummyPINHash = func() string {
	hash, err := ownerauth.HashPassword("not-a-real-pin")
	if err != nil {
		panic(err)
	}
	return hash
}()

const (
	// StaffCookie holds a staff member's session token.
	StaffCookie        = "staff_session"
	staffSessionAge    = 12 * time.Hour
	staffLoginLimitKey = "staff-login"
)

func setStaffCookie(c *gin.Context, token string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     StaffCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   lib.IsProduction(),
		SameSite: http.SameSiteStrictMode,
	})
}

// StaffLogin checks a username and PIN and starts a 12-hour session. Five wrong PINs in a row lock the login.
func (svc *LoyaltyService) StaffLogin(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyStaffLogin).(dto.StaffLoginRequest)
	ctx := c.Request.Context()

	if svc.Limiter != nil {
		if allowed, _, err := svc.Limiter.Allow(ctx, staffLoginLimitKey); err == nil && !allowed {
			respondWithError(c, http.StatusTooManyRequests, dto.CodeTooManyAttempts, "too many login attempts; wait a minute")
			return
		}
	}

	staff := model.Staff{Username: req.Username}
	ok := false
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		if err := staff.GetStaffForLogin(ctx, tx); err != nil {
			return err
		}
		var err error
		if ok, err = ownerauth.VerifyPassword(req.PIN, staff.PINHash); err != nil {
			return err
		}
		return staff.RecordLogin(ctx, tx, ok)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// check against a dummy hash so an unknown username takes as long as a wrong PIN
		_, _ = ownerauth.VerifyPassword(req.PIN, dummyPINHash)
		respondWithError(c, http.StatusUnauthorized, dto.CodeUnauthorized, "wrong username or PIN")
		return
	case errors.Is(err, model.ErrStaffLocked):
		respondWithError(c, http.StatusTooManyRequests, dto.CodeStaffLocked, err.Error())
		return
	case err != nil:
		svc.Logger.Errorf(c.Request, "StaffLogin failed to check the PIN: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	case !ok:
		respondWithError(c, http.StatusUnauthorized, dto.CodeUnauthorized, "wrong username or PIN")
		return
	}

	token, hash, err := ownerauth.NewSessionToken()
	if err == nil {
		err = model.CreateStaffSession(ctx, svc.DB, staff.ID, hash, time.Now().Add(staffSessionAge))
	}
	if err != nil {
		svc.Logger.WithField("staffID", staff.ID).Errorf(c.Request, "StaffLogin failed to start a session: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	setStaffCookie(c, token, int(staffSessionAge.Seconds()))
	c.JSON(http.StatusOK, gin.H{"name": staff.Name, "role": staff.Role, "is_owner": false})
}

// StaffLogout ends the staff session.
func (svc *LoyaltyService) StaffLogout(c *gin.Context) {
	if token, err := c.Cookie(StaffCookie); err == nil && token != "" {
		if err := model.DeleteStaffSession(c.Request.Context(), svc.DB, ownerauth.HashToken(token)); err != nil {
			svc.Logger.Errorf(c.Request, "StaffLogout failed to end the session: %v", err)
		}
	}
	setStaffCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

// RequireStaffOrOwner lets in a signed-in staff member or the owner. The owner can do everything staff can.
// A staff login comes first, so a staff member on a device the owner also used works as themselves.
func (svc *LoyaltyService) RequireStaffOrOwner(c *gin.Context) {
	var err error
	if token, cookieErr := c.Cookie(StaffCookie); cookieErr == nil && token != "" {
		var staff model.Staff
		staff, err = model.GetStaffBySession(c.Request.Context(), svc.DB, ownerauth.HashToken(token))
		if err == nil {
			c.Set(middleware.CtxStaff, staff)
			c.Next()
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
	}
	owner := false
	if err == nil {
		owner, err = svc.isOwner(c)
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "RequireStaffOrOwner failed to check the session: %v", err)
		c.AbortWithStatusJSON(http.StatusInternalServerError, dto.ErrorResponse{Error: dto.CodeInternal, Message: "internal server error"})
		return
	}
	if owner {
		c.Next()
		return
	}
	c.AbortWithStatusJSON(http.StatusUnauthorized, dto.ErrorResponse{Error: dto.CodeUnauthorized, Message: "log in to receive deliveries"})
}

// staffID returns the signed-in staff member's ID, or nil for the owner.
func staffID(c *gin.Context) *uuid.UUID {
	if v, ok := c.Get(middleware.CtxStaff); ok {
		id := v.(model.Staff).ID
		return &id
	}
	return nil
}

// GetReceivingMe says who is signed in to the receiving screen.
func (svc *LoyaltyService) GetReceivingMe(c *gin.Context) {
	if v, ok := c.Get(middleware.CtxStaff); ok {
		staff := v.(model.Staff)
		c.JSON(http.StatusOK, gin.H{"name": staff.Name, "role": staff.Role, "is_owner": false})
		return
	}
	c.JSON(http.StatusOK, gin.H{"name": "Owner", "role": "owner", "is_owner": true})
}

// ListStaff lists staff for the owner.
func (svc *LoyaltyService) ListStaff(c *gin.Context) {
	people, err := model.ListStaff(c.Request.Context(), svc.DB)
	if err != nil {
		svc.Logger.Errorf(c.Request, "ListStaff failed to list: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"staff": people})
}

// CreateStaff adds a staff member who can receive deliveries.
func (svc *LoyaltyService) CreateStaff(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyCreateStaff).(dto.CreateStaffRequest)

	pinHash, err := ownerauth.HashPassword(req.PIN)
	if err != nil {
		svc.Logger.Errorf(c.Request, "CreateStaff failed to hash the PIN: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	staff := model.Staff{Name: req.Name, Username: req.Username, PINHash: pinHash, Role: model.RoleReceiver}
	err = staff.CreateStaff(c.Request.Context(), svc.DB)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		respondWithError(c, http.StatusConflict, dto.CodeUsernameTaken, "that username is taken")
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "CreateStaff failed to save: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusCreated, staff)
}

// UpdateStaff switches a staff member on or off, or sets a new PIN. Either ends their sessions.
func (svc *LoyaltyService) UpdateStaff(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyUpdateStaff).(dto.UpdateStaffRequest)

	var pinHash *string
	if req.PIN != nil {
		hash, err := ownerauth.HashPassword(*req.PIN)
		if err != nil {
			svc.Logger.Errorf(c.Request, "UpdateStaff failed to hash the PIN: %v", err)
			respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
			return
		}
		pinHash = &hash
	}
	staff := model.Staff{ID: uuid.FromStringOrNil(req.StaffID)}
	err := pgx.BeginFunc(c.Request.Context(), svc.DB, func(tx pgx.Tx) error {
		return staff.UpdateStaff(c.Request.Context(), tx, req.IsActive, pinHash)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "staff member not found")
		return
	}
	if err != nil {
		svc.Logger.WithField("staffID", staff.ID).Errorf(c.Request, "UpdateStaff failed to save: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, staff)
}
