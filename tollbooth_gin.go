// Package tollbooth_gin provides rate-limiting middleware for Gin.
package tollbooth_gin

import (
	"github.com/didip/tollbooth/v9"
	"github.com/didip/tollbooth/v9/limiter"
	"github.com/gin-gonic/gin"
)

// LimitHandler returns Gin middleware that rate-limits requests with lmt.
func LimitHandler(lmt *limiter.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		httpError := tollbooth.LimitByRequest(lmt, c.Writer, c.Request)
		if httpError == nil {
			c.Next()
			return
		}

		c.Abort()
		lmt.ExecOnLimitReached(c.Writer, c.Request)
		if lmt.GetOverrideDefaultResponseWriter() {
			return
		}
		c.Data(httpError.StatusCode, lmt.GetMessageContentType(), []byte(httpError.Message))
	}
}
