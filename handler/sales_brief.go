package handler

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/malekradhouane/magic/internal/analyst"
	"github.com/malekradhouane/magic/middleware"
	"github.com/malekradhouane/magic/utils/httpresp"
)

type salesBriefReader interface {
	SalesBrief(context.Context, time.Time, time.Time, time.Time) (analyst.SalesBrief, error)
}

func briefDates(now time.Time, days int) (time.Time, time.Time, time.Time) {
	loc, _ := time.LoadLocation("Africa/Tunis")
	local := now.In(loc)
	end := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return end.AddDate(0, 0, -2*days), end.AddDate(0, 0, -days), end
}

func SetupSalesBrief(g *gin.RouterGroup, auth gin.HandlerFunc, store salesBriefReader) {
	limit := middleware.NewRateLimiter(60, time.Minute)
	g.GET("/admin/stats/sales-brief", auth, middleware.RequireAdmin(), limit.Middleware(), func(c *gin.Context) {
		days, err := strconv.Atoi(c.DefaultQuery("days", "7"))
		if err != nil || (days != 7 && days != 30 && days != 90) {
			httpresp.NewErrorMessage(c, 400, "Période invalide")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		prior, start, end := briefDates(time.Now(), days)
		brief, err := store.SalesBrief(ctx, prior, start, end)
		if err != nil {
			httpresp.NewErrorMessage(c, 503, "Synthèse indisponible")
			return
		}
		c.Header("Cache-Control", "private, no-store")
		httpresp.NewResult(c, 200, brief)
	})
}
