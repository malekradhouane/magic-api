package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/malekradhouane/magic/service"
	"github.com/stretchr/testify/require"
)

type marketingStub struct {
	err   error
	calls int
}

func (s *marketingStub) Draft(context.Context, service.MarketingInput) (service.MarketingDraft, error) {
	s.calls++
	return service.MarketingDraft{Body: "Brouillon"}, s.err
}
func TestMarketingRoute(t *testing.T) {
	const body = `{"product_id":"product","channel":"email","angle":"discovery"}`
	for _, tc := range []struct {
		role, body    string
		err           error
		status, calls int
	}{
		{"", body, nil, 401, 0}, {"user", body, nil, 403, 0}, {"admin", body, nil, 200, 1}, {"root", body, nil, 200, 1}, {"admin", `{"price":0,"publish":true}`, nil, 400, 0},
		{"admin", body, service.ErrMarketingInput, 400, 1}, {"admin", body, service.ErrMarketingProduct, 422, 1}, {"admin", body, service.ErrMarketingAngle, 422, 1}, {"admin", body, service.ErrAIQuota, 429, 1}, {"admin", body, context.DeadlineExceeded, 504, 1},
	} {
		s := &marketingStub{err: tc.err}
		r := gin.New()
		SetupMarketingAgent(r.Group("/api"), func(c *gin.Context) {
			if tc.role == "" {
				c.AbortWithStatus(401)
				return
			}
			c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": tc.role, "id": "actor"})
		}, s)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/api/admin/ai/marketing-draft", strings.NewReader(tc.body)))
		require.Equal(t, tc.status, w.Code)
		require.Equal(t, tc.calls, s.calls)
		if tc.status == 200 {
			require.Contains(t, w.Body.String(), "Brouillon")
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		}
	}
}
