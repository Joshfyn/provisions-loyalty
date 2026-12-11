package middleware

import (
	"fmt"
	"net/http"

	"provisions-loyalty/lib"
	"provisions-loyalty/loyalty/dto"

	"github.com/gin-gonic/gin"
)

func ValidateSyncTransactionsRequest(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxSyncBodyBytes)

	req := dto.SyncTransactionsRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": `body must be {"transactions": [...]}`})
		return
	}

	maxBatchSize := lib.GetEnvInt("SYNC_MAX_BATCH_SIZE", 500)
	if len(req.Transactions) > maxBatchSize {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("at most %d transactions per sync request", maxBatchSize)})
		return
	}

	c.Set(ReqBodySyncTransactions, req)
	c.Next()
}
