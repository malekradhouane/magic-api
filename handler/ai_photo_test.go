package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/malekradhouane/magic/service"
	"github.com/stretchr/testify/require"
)

type fakePhotoService struct {
	fakeAIDraftService
	callsPhoto int
	err        error
}

func (s *fakePhotoService) PhotoEnabled() bool { return s.enabled }
func (s *fakePhotoService) SuggestProductFromImage(ctx context.Context, input service.ProductPhotoInput, load service.ProductImageLoader) (service.ProductSuggestions, error) {
	data, mime, err := load(ctx, input.ImageKey)
	if err != nil {
		return service.ProductSuggestions{}, service.ErrProductImageUnavailable
	}
	s.callsPhoto++
	if input.ImageKey != "products/shirt.png" || string(data) != "fake-image" || mime != "image/png" {
		return service.ProductSuggestions{}, errors.New("test input mismatch")
	}
	return service.ProductSuggestions{Description: "Rayures"}, s.err
}

type fakePhotoReader struct {
	calls int
	err   error
}

func (r *fakePhotoReader) ReadProductImage(_ context.Context, _ string) ([]byte, string, error) {
	r.calls++
	return []byte("fake-image"), "image/png", r.err
}

func TestAIPhotoRoute(t *testing.T) {
	for _, tc := range []struct {
		name, role, body   string
		enabled            bool
		imageErr, modelErr error
		code, reads, calls int
	}{
		{"success", "admin", `{"image_key":"products/shirt.png"}`, true, nil, nil, 200, 1, 1},
		{"unauthenticated", "", `{}`, true, nil, nil, 401, 0, 0},
		{"forbidden", "user", `{}`, true, nil, nil, 403, 0, 0},
		{"disabled", "admin", `{}`, false, nil, nil, 503, 0, 0},
		{"invalid key", "admin", `{"image_key":"categories/photo.png"}`, true, nil, nil, 400, 0, 0},
		{"image failure", "admin", `{"image_key":"products/shirt.png"}`, true, errors.New("storage error"), nil, 422, 1, 0},
		{"empty output", "admin", `{"image_key":"products/shirt.png"}`, true, nil, service.ErrEmptyProductSuggestions, 422, 1, 1},
		{"model failure", "admin", `{"image_key":"products/shirt.png"}`, true, nil, errors.New("provider diagnostic"), 502, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &fakePhotoService{fakeAIDraftService: fakeAIDraftService{enabled: tc.enabled}, err: tc.modelErr}
			reader := &fakePhotoReader{err: tc.imageErr}
			r := gin.New()
			SetupAIRoutes(r.Group("/api"), func(c *gin.Context) {
				if tc.role == "" {
					c.AbortWithStatus(401)
					return
				}
				c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": tc.role})
			}, s, reader)
			req := httptest.NewRequest(http.MethodPost, "/api/admin/ai/product-photo", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, tc.code, w.Code)
			require.Equal(t, tc.reads, reader.calls)
			require.Equal(t, tc.calls, s.callsPhoto)
			if tc.code == 200 {
				require.Contains(t, w.Body.String(), "Rayures")
				status := httptest.NewRecorder()
				r.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/admin/ai/status", nil))
				require.Contains(t, status.Body.String(), `"photo":true`)
			}
			require.NotContains(t, w.Body.String(), "provider diagnostic")
		})
	}
}
