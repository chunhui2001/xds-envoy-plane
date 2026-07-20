package middlewares

import "github.com/gin-gonic/gin"

func CSP() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Content-Security-Policy", "script-src 'self' 'unsafe-eval' 'unsafe-inline'")
		c.Next()
	}
}
