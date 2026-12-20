package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/malekradhouane/magic/middleware"
	"github.com/malekradhouane/magic/service"
	"github.com/malekradhouane/magic/utils/httpresp"
)

// StatsHandler exposes the admin dashboard statistics endpoints.
type StatsHandler struct {
	service *service.StatsService
	auth    gin.HandlerFunc
}

// NewStatsHandler constructs a StatsHandler
func NewStatsHandler(s *service.StatsService, auth gin.HandlerFunc) *StatsHandler {
	return &StatsHandler{service: s, auth: auth}
}

// SetupRoutes registers stats routes
// Admin (auth):
//
//	GET /admin/stats/overview?from=2026-11-13&to=2026-12-12
func (h *StatsHandler) SetupRoutes(g *gin.RouterGroup) {
	admin := g.Group("/admin/stats")
	admin.Use(h.auth)
	admin.Use(middleware.RequireAdmin())
	admin.GET("/overview", h.Overview)
}

// Overview returns the full dashboard payload.
// @Summary Dashboard overview (admin)
// @Tags stats
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Param from query string false "Inclusive start date (YYYY-MM-DD, Africa/Tunis)"
// @Param to query string false "Inclusive end date (YYYY-MM-DD, Africa/Tunis)"
// @Param days query int false "Fallback lookback in civil days when from/to are omitted (default 30, max 366)"
// @Success 200 {object} api.StatsOverview
// @Router /admin/stats/overview [get]
func (h *StatsHandler) Overview(c *gin.Context) {
	start, until, err := resolveStatsWindow(time.Now(), c.Query("from"), c.Query("to"), c.Query("days"))
	if err != nil {
		httpresp.NewErrorMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	overview, err := h.service.Overview(c.Request.Context(), start, until)
	if err != nil {
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	httpresp.NewResult(c, http.StatusOK, overview)
}
