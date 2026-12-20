package handler

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/malekradhouane/magic/internal/analyst"
	"github.com/stretchr/testify/require"
)

type stubBrief struct{ calls int }

func (s *stubBrief) SalesBrief(_ context.Context, _, _, _ time.Time) (analyst.SalesBrief, error) {
	s.calls++
	return analyst.SalesBrief{}, nil
}
func TestSalesBriefAccessAndRange(t *testing.T) {
	for _, tc := range []struct {
		role, days string
		status     int
	}{{"", "7", 401}, {"user", "7", 403}, {"admin", "365", 400}, {"admin", "invalide", 400}, {"admin", "90", 200}} {
		store := new(stubBrief)
		r := gin.New()
		SetupSalesBrief(r.Group("/api"), func(c *gin.Context) {
			if tc.role == "" {
				c.AbortWithStatus(401)
				return
			}
			c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": tc.role})
		}, store)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/admin/stats/sales-brief?days="+tc.days, nil))
		require.Equal(t, tc.status, w.Code)
		if tc.status != 200 {
			require.Zero(t, store.calls)
		} else {
			require.Equal(t, 1, store.calls)
		}
	}
}
func TestSalesBriefCustomRange(t *testing.T) {
	store := &captureBrief{}
	r := gin.New()
	SetupSalesBrief(r.Group("/api"), func(c *gin.Context) {
		c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": "admin"})
	}, store)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/admin/stats/sales-brief?from=2024-03-01&to=2024-03-07", nil))
	require.Equal(t, 200, w.Code)
	require.Equal(t, "2024-03-01", store.start.Format(time.DateOnly))
	require.Equal(t, "2024-03-08", store.end.Format(time.DateOnly))
	require.Equal(t, "2024-02-23", store.prior.Format(time.DateOnly))

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/admin/stats/sales-brief?from=2099-01-01&to=2099-01-02", nil))
	require.Equal(t, 400, w.Code)
}

type captureBrief struct {
	prior, start, end time.Time
}

func (s *captureBrief) SalesBrief(_ context.Context, prior, start, end time.Time) (analyst.SalesBrief, error) {
	s.prior, s.start, s.end = prior, start, end
	return analyst.SalesBrief{}, nil
}

func TestSalesBriefDatesAtTunisMidnight(t *testing.T) {
	now := time.Date(2026, 1, 1, 23, 1, 0, 0, time.UTC)
	prior, start, end := briefDates(now, 7)
	require.Equal(t, "2026-01-02", end.Format(time.DateOnly))
	require.Equal(t, "2025-12-26", start.Format(time.DateOnly))
	require.Equal(t, "2025-12-19", prior.Format(time.DateOnly))
}
