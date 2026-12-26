## tollbooth_gin

[Gin](https://github.com/gin-gonic/gin) middleware for rate limiting HTTP requests.

Requires [tollbooth](https://github.com/didip/tollbooth) v9 and Go 1.25 or newer.

## Five Minutes Tutorial

```go
package main

import (
	"github.com/didip/tollbooth/v9"
	"github.com/didip/tollbooth/v9/limiter"
	"github.com/didip/tollbooth_gin"
	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.New()

	// Create a limiter that allows 1 request per second.
	lmt := tollbooth.NewLimiter(1, nil)

	// Pick how to find the client IP address. Defaults to RemoteAddr.
	lmt.SetIPLookup(limiter.IPLookup{
		Name:           "X-Real-IP",
		IndexFromRight: 0,
	})

	r.GET("/", tollbooth_gin.LimitHandler(lmt), func(c *gin.Context) {
		c.String(200, "Hello, world!")
	})

	r.Run(":12345")
}
```
