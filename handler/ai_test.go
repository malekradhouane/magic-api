package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/malekradhouane/magic/service"
	"github.com/stretchr/testify/require"
)

func TestAIRoutesAccess(t *testing.T) {
	r := gin.New()
	SetupAIRoutes(r.Group("/api"), func(c *gin.Context) {
		role := c.GetHeader("X-Test-Role")
		if role == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": role})
	}, service.NewAIService(service.ProviderConfig{}))
	for _, tc := range []struct {
		method, route, role string
		status              int
	}{
		{"GET", "/status", "", 401},
		{"GET", "/status", "user", 403},
		{"GET", "/status", "admin", 200},
		{"GET", "/status", "root", 200},
		{"GET", "/status", "superadmin", 200},
		{"GET", "/usage", "", 401},
		{"GET", "/usage", "user", 403},
		{"GET", "/usage", "admin", 503},
		{"POST", "/product-draft", "", 401},
		{"POST", "/product-draft", "user", 403},
		{"POST", "/product-draft", "admin", 503},
	} {
		req := httptest.NewRequest(tc.method, "/api/admin/ai"+tc.route, nil)
		req.Header.Set("X-Test-Role", tc.role)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("%s %s role=%q: got %d, want %d", tc.method, tc.route, tc.role, w.Code, tc.status)
		}
	}
}

type fakeAIDraftService struct {
	enabled bool
	calls   int
	draft   func(context.Context, service.ProductDraftInput) (service.ProductDraft, error)
}

func (s *fakeAIDraftService) Enabled() bool { return s.enabled }
func (s *fakeAIDraftService) Draft(ctx context.Context, input service.ProductDraftInput) (service.ProductDraft, error) {
	s.calls++
	return s.draft(ctx, input)
}

func aiTestRouter(s aiDraftService) *gin.Engine {
	r := gin.New()
	SetupAIRoutes(r.Group("/api"), func(c *gin.Context) {
		c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": "admin"})
	}, s)
	return r
}

func aiDraftRequest(r *gin.Engine, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/admin/ai/product-draft", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestAIDraftSuccess(t *testing.T) {
	s := &fakeAIDraftService{enabled: true, draft: func(ctx context.Context, input service.ProductDraftInput) (service.ProductDraft, error) {
		require.Equal(t, "Chemise", input.Name)
		require.Equal(t, "Lin", input.Details)
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.Positive(t, time.Until(deadline))
		require.LessOrEqual(t, time.Until(deadline), 22*time.Second)
		return service.ProductDraft{Text: "Brouillon"}, nil
	}}
	r := aiTestRouter(s)
	status := httptest.NewRecorder()
	r.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/admin/ai/status", nil))
	require.Equal(t, http.StatusOK, status.Code)
	require.JSONEq(t, `{"success":true,"code":200,"result":{"enabled":true,"photo":false}}`, status.Body.String())
	w := aiDraftRequest(r, `{"name":"Chemise","details":"Lin"}`)
	require.Equal(t, http.StatusOK, w.Code)
	var response struct {
		Success bool                 `json:"success"`
		Result  service.ProductDraft `json:"result"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
	require.True(t, response.Success)
	require.Equal(t, "Brouillon", response.Result.Text)
	require.Equal(t, 1, s.calls)
}

func TestAIDraftInputValidation(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"missing", `{}`},
		{"empty", `{"name":""}`},
		{"whitespace", `{"name":"   "}`},
		{"malformed", `{"name":`},
		{"wrong type", `{"name":42}`},
		{"name too long", `{"name":"` + strings.Repeat("é", 201) + `"}`},
		{"details too long", `{"name":"Chemise","details":"` + strings.Repeat("a", 2001) + `"}`},
		{"body too large", `{"name":"Chemise","details":"` + strings.Repeat("a", 17000) + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &fakeAIDraftService{enabled: true}
			w := aiDraftRequest(aiTestRouter(s), tc.body)
			require.Equal(t, http.StatusBadRequest, w.Code)
			require.Zero(t, s.calls)
		})
	}
}

func TestAIDraftProviderFailure(t *testing.T) {
	s := &fakeAIDraftService{enabled: true, draft: func(context.Context, service.ProductDraftInput) (service.ProductDraft, error) {
		return service.ProductDraft{}, errors.New("private provider diagnostic")
	}}
	w := aiDraftRequest(aiTestRouter(s), `{"name":"Chemise"}`)
	require.Equal(t, http.StatusBadGateway, w.Code)
	require.NotContains(t, w.Body.String(), "private provider diagnostic")
	require.Equal(t, 1, s.calls)
}

func TestAIDraftRateLimit(t *testing.T) {
	s := &fakeAIDraftService{enabled: true, draft: func(context.Context, service.ProductDraftInput) (service.ProductDraft, error) {
		return service.ProductDraft{Text: "Brouillon"}, nil
	}}
	r := aiTestRouter(s)
	for i := 0; i < 5; i++ {
		require.Equal(t, http.StatusOK, aiDraftRequest(r, `{"name":"Chemise"}`).Code)
	}
	require.Equal(t, http.StatusTooManyRequests, aiDraftRequest(r, `{"name":"Chemise"}`).Code)
	require.Equal(t, 5, s.calls)
}
