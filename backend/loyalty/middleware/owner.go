package middleware

import (
	"github.com/gin-gonic/gin"

	"provisions-loyalty/lib/campaign"
	"provisions-loyalty/loyalty/dto"
)

// ValidateOwnerLoginRequest binds the login body.
func ValidateOwnerLoginRequest(c *gin.Context) {
	req := dto.OwnerLoginRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "password is required")
		return
	}

	c.Set(ReqBodyOwnerLogin, req)
	c.Next()
}

// ValidateCreateCampaignRequest binds a campaign and checks the template is an approved one.
func ValidateCreateCampaignRequest(c *gin.Context) {
	req := dto.CreateCampaignRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "idempotency_key, segment (at_risk, household, commercial or all) and template are required")
		return
	}
	if _, ok := campaign.Templates[req.Template]; !ok {
		abortValidation(c, "template must be one of the approved messages")
		return
	}

	c.Set(ReqBodyCreateCampaign, req)
	c.Next()
}
