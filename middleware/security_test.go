package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/malekradhouane/magic/magic/configmanager"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/store/types"
	"github.com/stretchr/testify/require"
)

type liveAccount struct {
	types.UserStore
	user *interfaces.User
}

func (s *liveAccount) Get(context.Context, string) (*interfaces.User, error) { return s.user, nil }

func TestSessionStateOnProtectedAndOptionalRoutes(t *testing.T) {
	account := &interfaces.User{ID: uuid.New(), Username: "alice", Role: "admin", IsActive: true, SessionVersion: uuid.NewString()}
	store := &liveAccount{user: account}
	cfg, err := configmanager.DefaultManagerWithKonf().WithMagicConfig(&configmanager.Magic{Customer: map[string]any{"secret": strings.Repeat("x", 40)}}).Build()
	require.NoError(t, err)
	j, err := NewGinJwt(cfg, store)
	require.NoError(t, err)
	mw, err := j.MiddlewareHandler()
	require.NoError(t, err)
	require.NoError(t, mw.MiddlewareInit())
	token, _, err := mw.TokenGenerator(IdentityForUser(account))
	require.NoError(t, err)
	router := gin.New()
	endpoint := func(c *gin.Context) { claims := jwt.ExtractClaims(c); c.String(200, "%v", claims["id"]) }
	router.GET("/refresh", RefreshSession(mw))
	router.GET("/private", mw.MiddlewareFunc(), endpoint)
	router.GET("/optional", OptionalJWTMiddleware(mw), endpoint)
	call := func(path string, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	for _, path := range []string{"/private", "/optional"} {
		response := call(path, token)
		require.Equal(t, 200, response.Code)
		require.Equal(t, account.ID.String(), response.Body.String())
		account.IsActive = false
		require.Equal(t, 403, call(path, token).Code)
		account.IsActive = true
		old := account.SessionVersion
		account.SessionVersion = uuid.NewString()
		require.Equal(t, 403, call(path, token).Code)
		account.SessionVersion = old
	}
	// The access token expired an hour ago, within the original refresh window.
	mw.TimeFunc = func() time.Time { return time.Now().Add(-2 * time.Hour) }
	identity := IdentityForUser(account)
	identity.SessionStart = mw.TimeFunc().Unix()
	expired, _, err := mw.TokenGenerator(identity)
	require.NoError(t, err)
	mw.TimeFunc = time.Now
	require.Equal(t, 401, call("/private", expired).Code)
	require.Equal(t, 200, call("/refresh", expired).Code)
	account.SessionVersion = uuid.NewString()
	require.Equal(t, 401, call("/refresh", expired).Code)
	identity = IdentityForUser(account)
	identity.SessionStart = time.Now().Add(-8 * 24 * time.Hour).Unix()
	oldSession, _, err := mw.TokenGenerator(identity)
	require.NoError(t, err)
	require.Equal(t, 401, call("/refresh", oldSession).Code)
	require.Equal(t, 200, call("/optional", "").Code)
	require.Equal(t, 200, call("/optional", "invalid").Code)
	require.Equal(t, 200, call("/optional", expired).Code)
}

func TestLoginQuotaUsesSubmittedUsername(t *testing.T) {
	quota := NewRateLimiter(1, time.Hour)
	defer close(quota.done)
	r := gin.New()
	r.POST("/login", LoginRateLimit(nil, quota), func(c *gin.Context) { c.Status(200) })
	for i, body := range []string{`{"username":"A@example.test"}`, `{"username":"a@example.test","email":"unused@example.test"}`} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/login", strings.NewReader(body)))
		require.Equal(t, []int{200, 429}[i], w.Code)
	}
}
