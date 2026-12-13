package middleware

import (
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"

	clog "provisions-loyalty/logger"
)

// RequestIDHeader carries the request ID in and out.
const RequestIDHeader = "X-Request-ID"

// requestIDPattern keeps caller IDs short and safe to log.
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// RequestID keeps the caller's X-Request-ID when it is safe, or makes one, and returns it on the response.
func RequestID(c *gin.Context) {
	id := c.GetHeader(RequestIDHeader)
	if !requestIDPattern.MatchString(id) {
		id = uuid.Must(uuid.NewV4()).String()
	}

	c.Header(RequestIDHeader, id)
	c.Set(CtxRequestID, id)
	c.Request = c.Request.WithContext(clog.WithRequestID(c.Request.Context(), id))
	c.Next()
}
