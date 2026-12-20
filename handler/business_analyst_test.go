package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/malekradhouane/magic/internal/analyst"
	"github.com/malekradhouane/magic/service"
	"github.com/stretchr/testify/require"
)

type stubAnalyst struct {
	err   error
	calls int
}

func (s *stubAnalyst) Analyze(_ context.Context, in analyst.Input) (analyst.Report, error) {
	s.calls++
	return analyst.Report{Period: in.Month}, s.err
}
func TestBusinessAnalystEndpoint(t *testing.T) {
	const valid = `{"question":"ventes","month":"2024-03"}`
	for _, tc := range []struct {
		role, body    string
		err           error
		status, calls int
	}{
		{"", valid, nil, 401, 0}, {"user", valid, nil, 403, 0}, {"admin", valid, nil, 200, 1}, {"root", valid, nil, 200, 1},
		{"admin", `{"question":"ventes","sql":"select 1"}`, nil, 400, 0}, {"admin", valid + valid, nil, 400, 0},
		{"admin", valid, service.ErrAIQuota, 429, 1}, {"admin", valid, service.ErrAIControl, 503, 1}, {"admin", valid, context.DeadlineExceeded, 504, 1},
	} {
		s := &stubAnalyst{err: tc.err}
		r := gin.New()
		SetupBusinessAnalyst(r.Group("/api"), func(c *gin.Context) {
			if tc.role == "" {
				c.AbortWithStatus(401)
				return
			}
			c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": tc.role, "id": "actor"})
		}, s)
		req := httptest.NewRequest("POST", "/api/admin/ai/business-analyst", strings.NewReader(tc.body))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code)
		require.Equal(t, tc.calls, s.calls)
		if tc.status == 200 {
			require.Contains(t, w.Body.String(), `"period":"2024-03"`)
		}
	}
}
