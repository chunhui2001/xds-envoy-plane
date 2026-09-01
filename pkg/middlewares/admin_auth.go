package middlewares

import (
	"crypto/subtle"

	"github.com/gin-gonic/gin"
)

func BasicAuth(user, password string, skipPaths ...string) gin.HandlerFunc {
	skip := make(map[string]struct{}, len(skipPaths))
	for _, p := range skipPaths {
		skip[p] = struct{}{}
	}

	wantUser := []byte(user)
	wantPass := []byte(password)

	return func(c *gin.Context) {
		if _, ok := skip[c.Request.URL.Path]; ok {
			c.Next()
			return
		}

		gotUser, gotPass, ok := c.Request.BasicAuth()
		if !ok ||
			subtle.ConstantTimeCompare([]byte(gotUser), wantUser) != 1 ||
			subtle.ConstantTimeCompare([]byte(gotPass), wantPass) != 1 {
			c.Header("WWW-Authenticate", `Basic realm="xds-plane"`)
			c.AbortWithStatus(401)
			return
		}

		c.Next()
	}
}
