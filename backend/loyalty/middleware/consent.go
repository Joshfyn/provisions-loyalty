package middleware

import (
	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
)

// ValidateSetConsentRequest binds a consent choice and normalises the phone in the path.
func ValidateSetConsentRequest(c *gin.Context) {
	req := dto.SetConsentRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "channel (whatsapp or sms) and granted (true or false) are required")
		return
	}
	phoneNumber, ok := phoneParam(c)
	if !ok {
		return
	}
	req.PhoneNumber = phoneNumber

	c.Set(ReqBodySetConsent, req)
	c.Next()
}

// ValidateInboundMessageRequest binds a reply. The sender's number is normalised by the handler,
// which ignores numbers it can't read instead of refusing them.
func ValidateInboundMessageRequest(c *gin.Context) {
	req := dto.InboundMessageRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "provider_message_id, channel and from are required")
		return
	}

	c.Set(ReqBodyInboundMessage, req)
	c.Next()
}
