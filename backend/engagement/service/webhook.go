package service

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"provisions-loyalty/engagement/dto"
	"provisions-loyalty/engagement/middleware"
	"provisions-loyalty/engagement/model"
	"provisions-loyalty/lib/phone"
	"provisions-loyalty/lib/sender"
	loyaltymodel "provisions-loyalty/loyalty/model"
)

// VerifyMetaWebhook answers Meta's setup handshake with the challenge when the verify token matches.
func (svc *EngagementService) VerifyMetaWebhook(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyMetaVerify).(dto.MetaVerifyRequest)

	if svc.MetaVerifyToken == "" || subtle.ConstantTimeCompare([]byte(req.VerifyToken), []byte(svc.MetaVerifyToken)) != 1 {
		c.JSON(http.StatusForbidden, dto.ErrorResponse{Error: dto.CodeForbidden, Message: "verify token does not match"})
		return
	}
	c.String(http.StatusOK, req.Challenge)
}

// ReceiveMetaWebhook applies WhatsApp delivery statuses and customer replies such as STOP.
func (svc *EngagementService) ReceiveMetaWebhook(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyMetaWebhook).(dto.MetaWebhook)

	for _, entry := range req.Entry {
		for _, change := range entry.Changes {
			for _, st := range change.Value.Statuses {
				if err := svc.applyStatus(c, sender.ProviderMeta, st.ID, metaStatus(st.Status)); err != nil {
					return
				}
			}
			for _, in := range change.Value.Messages {
				if in.Type != "text" {
					continue
				}
				if _, ok := svc.processReply(c, model.ChannelWhatsApp, in.ID, in.From, in.Text.Body); !ok {
					return
				}
			}
		}
	}
	c.Status(http.StatusOK)
}

// processReply applies a customer's reply (STOP, START or a name) once per provider message ID.
// It answers 500 and reports false when it fails, so the provider sends the webhook again.
func (svc *EngagementService) processReply(c *gin.Context, channel, providerMessageID, from, text string) (string, bool) {
	ctx := c.Request.Context()
	msg := loyaltymodel.InboundMessage{
		ProviderMessageID: providerMessageID,
		Channel:           channel,
		Text:              text,
		NameBonusPoints:   svc.nameBonus(),
	}
	if err := svc.findCustomer(c, from, &msg); err != nil {
		return "", false
	}
	var action string
	err := pgx.BeginFunc(ctx, svc.DB, func(tx pgx.Tx) error {
		var err error
		action, err = msg.ProcessInboundMessage(ctx, tx)
		return err
	})
	if err != nil {
		svc.fail(c, "processReply failed to process a reply", err)
		return "", false
	}
	return action, true
}

// ReceiveTermiiReport applies an SMS delivery report.
func (svc *EngagementService) ReceiveTermiiReport(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodyTermiiReport).(dto.TermiiReport)

	if err := svc.applyStatus(c, sender.ProviderTermii, req.MessageID, termiiStatus(req.Status)); err != nil {
		return
	}
	c.Status(http.StatusOK)
}

// metaStatus maps Meta's sent, delivered, read and failed to ours. Sent needs no change.
func metaStatus(status string) string {
	switch status {
	case "delivered", "read":
		return model.DeliveryDelivered
	case "failed":
		return model.DeliveryFailed
	}
	return ""
}

// termiiStatus maps a Termii report status to ours.
func termiiStatus(status string) string {
	switch strings.ToLower(status) {
	case "delivered", "delivered to handset":
		return model.DeliveryDelivered
	case "failed", "rejected", "expired", "dnd active on phone number":
		return model.DeliveryFailed
	}
	return ""
}

func (svc *EngagementService) applyStatus(c *gin.Context, provider, providerMessageID, status string) error {
	if status == "" || providerMessageID == "" {
		return nil
	}
	_, err := model.ApplyDeliveryStatus(c.Request.Context(), svc.DB, provider, providerMessageID, status)
	if err != nil {
		svc.fail(c, "applyStatus failed to save a delivery status", err)
	}
	return err
}

// findCustomer sets the customer for a reply. Numbers that aren't customers are left without one.
func (svc *EngagementService) findCustomer(c *gin.Context, from string, msg *loyaltymodel.InboundMessage) error {
	phoneNumber, err := phone.Normalize(from)
	if err != nil {
		return nil
	}
	customer := loyaltymodel.Customer{PhoneNumber: phoneNumber}
	err = customer.GetCustomerByPhone(c.Request.Context(), svc.DB)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		svc.fail(c, "findCustomer failed to load the customer", err)
		return err
	}
	msg.CustomerID = &customer.ID
	return nil
}

// fail logs the error and answers 500 so the provider sends the webhook again.
func (svc *EngagementService) fail(c *gin.Context, message string, err error) {
	svc.Logger.Errorf(c.Request, "%s: %v", message, err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, dto.ErrorResponse{Error: dto.CodeInternal, Message: "internal server error"})
}
