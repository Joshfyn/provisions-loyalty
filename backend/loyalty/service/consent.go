package service

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/lib/phone"
	"provisions-loyalty/loyalty/dto"
	"provisions-loyalty/loyalty/middleware"
	"provisions-loyalty/loyalty/model"
)

// SetConsent records a customer's choice for one channel. A till records it as till, the owner key as owner.
func (svc *LoyaltyService) SetConsent(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodySetConsent).(dto.SetConsentRequest)
	ctx := c.Request.Context()

	customer := model.Customer{PhoneNumber: req.PhoneNumber}
	err := customer.GetCustomerByPhone(ctx, svc.DB)
	if errors.Is(err, pgx.ErrNoRows) {
		respondWithError(c, http.StatusNotFound, dto.CodeNotFound, "customer not found")
		return
	}
	if err != nil {
		svc.Logger.Errorf(c.Request, "SetConsent failed to load the customer: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}

	source := model.ConsentFromOwner
	if _, ok := c.Get(middleware.CtxDevice); ok {
		source = model.ConsentFromTill
	}
	change := model.ConsentChange{
		CustomerID: customer.ID,
		Channel:    req.Channel,
		Granted:    *req.Granted,
		Source:     source,
		Note:       req.Note,
	}
	var consents map[string]model.Consent
	err = pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		if _, err := change.SetConsent(ctx, tx); err != nil {
			return err
		}
		consents, err = model.GetConsents(ctx, tx, customer.ID)
		return err
	})
	if err != nil {
		svc.Logger.WithField("customerID", customer.ID).Errorf(c.Request, "SetConsent failed to commit: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"consent": consents})
}

// ReceiveInboundMessage applies a customer's STOP or START reply at once. Each provider message counts once.
func (svc *LoyaltyService) ReceiveInboundMessage(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyInboundMessage).(dto.InboundMessageRequest)
	ctx := c.Request.Context()

	msg := model.InboundMessage{ProviderMessageID: req.ProviderMessageID, Channel: req.Channel, Text: req.Text}
	if phoneNumber, err := phone.Normalize(req.From); err == nil {
		customer := model.Customer{PhoneNumber: phoneNumber}
		err := customer.GetCustomerByPhone(ctx, svc.DB)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			svc.Logger.Errorf(c.Request, "ReceiveInboundMessage failed to load the customer: %v", err)
			respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
			return
		}
		if err == nil {
			msg.CustomerID = &customer.ID
		}
	}

	var action string
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		var err error
		action, err = msg.ProcessInboundMessage(ctx, tx)
		return err
	})
	if err != nil {
		svc.Logger.Errorf(c.Request, "ReceiveInboundMessage failed to commit: %v", err)
		respondWithError(c, http.StatusInternalServerError, dto.CodeInternal, "internal server error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"action": action})
}
