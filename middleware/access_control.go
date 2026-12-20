package middleware

import (
	"net/http"
	"strings"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"

	"github.com/malekradhouane/magic/pkg/gatekeeper"
	"github.com/malekradhouane/magic/utils/httpresp"
)

// DualTokenMiddleware validates Authorization bearer tokens issued either by gin-jwt or an OIDC provider.
// Local bearer tokens pass through the same account and revocation checks as API routes.
func DualTokenMiddleware(ginAuth *jwt.GinJWTMiddleware, verifier *gatekeeper.Verifier, sessionStore gatekeeper.IdentityStore, ginJWT *GinJWT) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cookie, err := c.Request.Cookie("magic_session"); err == nil {
			if sess, err := sessionStore.Get(c.Request.Context(), cookie.Value); err == nil {

				claims := jwt.MapClaims{
					ginJWT.IdentityKey: sess.UserInfo.Username,
					"role":             sess.UserInfo.Role,
				}

				c.Set("JWT_PAYLOAD", claims)
				c.Next()
				return
			}
		}
		authHeader := c.GetHeader("Authorization")
		if authHeader != "" && strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			// 1) Try OIDC verification first to avoid HS256 signature errors on RS256 tokens
			if verifier != nil {
				if vt, err := verifier.VerifyToken(c.Request.Context(), authHeader); err == nil && vt != nil {
					claims := jwt.MapClaims{
						ginJWT.IdentityKey: vt.Claims.Username,
						"role":             vt.Claims.Role,
					}
					// Normalize into gin context as if it was a gin-jwt claim set
					c.Set("JWT_PAYLOAD", claims)
					c.Next()
					return
				}
			}

		}

		// Validate the local token, including the current account state.
		ginAuth.MiddlewareFunc()(c)
	}
}

// RequireRole returns a middleware that checks the JWT "role" claim against
// the supplied allowed roles. Must be chained AFTER the auth middleware so
// that JWT_PAYLOAD is already populated.
func RequireRole(allowed ...string) gin.HandlerFunc {
	set := make(map[string]struct{}, len(allowed))
	for _, r := range allowed {
		set[strings.ToLower(r)] = struct{}{}
	}
	return func(c *gin.Context) {
		claims := jwt.ExtractClaims(c)
		role, _ := claims["role"].(string)
		if _, ok := set[strings.ToLower(role)]; !ok {
			httpresp.NewErrorMessage(c, http.StatusForbidden, "insufficient permissions")
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireAdmin is a convenience wrapper that only lets admin / root / superadmin through.
func RequireAdmin() gin.HandlerFunc {
	return RequireRole("admin", "root", "superadmin")
}

// RequireSuperAdmin is a stricter middleware that only allows root and superadmin roles.
// Use this for sensitive operations like creating other admins.
func RequireSuperAdmin() gin.HandlerFunc {
	return RequireRole("root", "superadmin")
}
