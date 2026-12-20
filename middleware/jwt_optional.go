package middleware

import (
	"net/http"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
)

// OptionalJWTMiddleware attaches a valid session when the caller sends one.
// An expired or malformed credential is ignored so a guest can still check out
// or open a tracking link. A signed token that fails the account checks is rejected.
func OptionalJWTMiddleware(mw *jwt.GinJWTMiddleware) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			c.Next()
			return
		}
		token, err := mw.ParseToken(c)
		if err != nil || token == nil || !token.Valid {
			c.Request.Header.Del("Authorization")
			c.Next()
			return
		}
		claims := jwt.ExtractClaimsFromToken(token)
		c.Set("JWT_PAYLOAD", claims)
		identity := mw.IdentityHandler(c)
		if identity == nil || !mw.Authorizator(identity, c) {
			mw.Unauthorized(c, http.StatusForbidden, "invalid session")
			c.Abort()
			return
		}
		c.Set(mw.IdentityKey, identity)
		c.Next()
	}
}
