package middleware

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/engagement/dto"
	"provisions-loyalty/lib/webhook"
)

// readSigned reads the raw body and checks it with verify. It answers 401 when the signature is wrong.
func readSigned(c *gin.Context, verify func(body []byte) bool) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxWebhookBody))
	if err != nil || !verify(body) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, dto.ErrorResponse{Error: dto.CodeInvalidSignature, Message: "signature does not match"})
		return nil, false
	}
	return body, true
}

func abortInvalid(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusBadRequest, dto.ErrorResponse{Error: dto.CodeValidation, Message: "body is not valid JSON"})
}

// ValidateMetaWebhook checks X-Hub-Signature-256 with the app secret, then reads the body.
func ValidateMetaWebhook(appSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader(webhook.MetaSignatureHeader)
		body, ok := readSigned(c, func(body []byte) bool { return webhook.VerifyMeta(body, header, appSecret) })
		if !ok {
			return
		}
		req := dto.MetaWebhook{}
		if err := json.Unmarshal(body, &req); err != nil {
			abortInvalid(c)
			return
		}

		c.Set(ReqBodyMetaWebhook, req)
		c.Next()
	}
}

// ValidateTermiiReport checks X-Termii-Signature with the webhook secret, then reads the report.
func ValidateTermiiReport(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader(webhook.TermiiSignatureHeader)
		body, ok := readSigned(c, func(body []byte) bool { return webhook.VerifyTermii(body, header, secret) })
		if !ok {
			return
		}
		req := dto.TermiiReport{}
		if err := json.Unmarshal(body, &req); err != nil {
			abortInvalid(c)
			return
		}

		c.Set(ReqBodyTermiiReport, req)
		c.Next()
	}
}

// ValidateMetaVerifyRequest reads Meta's setup handshake.
func ValidateMetaVerifyRequest(c *gin.Context) {
	req := dto.MetaVerifyRequest{}
	if err := c.ShouldBindQuery(&req); err != nil || req.Mode != "subscribe" {
		c.AbortWithStatusJSON(http.StatusBadRequest, dto.ErrorResponse{Error: dto.CodeValidation, Message: "hub.mode must be subscribe"})
		return
	}

	c.Set(ReqBodyMetaVerify, req)
	c.Next()
}

// ValidateSimulatorReply binds a reply typed on the simulator page.
func ValidateSimulatorReply(c *gin.Context) {
	req := dto.SimulatorReplyRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, dto.ErrorResponse{Error: dto.CodeValidation, Message: "channel, phone and text are required"})
		return
	}

	c.Set(ReqBodySimReply, req)
	c.Next()
}
