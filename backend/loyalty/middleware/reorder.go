package middleware

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"provisions-loyalty/loyalty/dto"
)

// ValidateSetReorderSettingsRequest binds an item's reorder settings.
func ValidateSetReorderSettingsRequest(c *gin.Context) {
	req := dto.SetReorderSettingsRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		abortValidation(c, "supplier_id is required; reorder_point and safety_stock must be 0 or more")
		return
	}
	req.SKU = c.Param("sku")

	c.Set(ReqBodySetReorderSettings, req)
	c.Next()
}

// ValidateSuggestionIDParam checks the suggestion ID in the path.
func ValidateSuggestionIDParam(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.AbortWithStatusJSON(http.StatusNotFound, dto.ErrorResponse{Error: dto.CodeNotFound, Message: "suggestion not found"})
		return
	}

	c.Set(ReqBodySuggestionID, id)
	c.Next()
}
