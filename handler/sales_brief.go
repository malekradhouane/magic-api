package handler

import (
	"context"
	"fmt"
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

func resolveBriefWindow(now time.Time, from, to, daysQuery string) (time.Time, time.Time, time.Time, error) {
	if from != "" || to != "" {
		start, end, err := inclusiveCalendarRange(now, from, to)
		if err != nil {
			return time.Time{}, time.Time{}, time.Time{}, err
		}
		days := int(end.Sub(start) / (24 * time.Hour))
		return start.AddDate(0, 0, -days), start, end, nil
	}
	if daysQuery == "" {
		daysQuery = "7"
	}
	days, err := strconv.Atoi(daysQuery)
	if err != nil || (days != 7 && days != 30 && days != 90) {
		return time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("période invalide")
	}
	prior, start, end := briefDates(now, days)
	return prior, start, end, nil
}

func briefDates(now time.Time, days int) (time.Time, time.Time, time.Time) {
	loc := tunisLocation()
	local := now.In(loc)
	end := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return end.AddDate(0, 0, -2*days), end.AddDate(0, 0, -days), end
}

func SetupSalesBrief(g *gin.RouterGroup, auth gin.HandlerFunc, store salesBriefReader) {
	limit := middleware.NewRateLimiter(60, time.Minute)
	g.GET("/admin/stats/sales-brief", auth, middleware.RequireAdmin(), limit.Middleware(), func(c *gin.Context) {
		prior, start, end, err := resolveBriefWindow(time.Now(), c.Query("from"), c.Query("to"), c.Query("days"))
		if err != nil {
			httpresp.NewErrorMessage(c, 400, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		brief, err := store.SalesBrief(ctx, prior, start, end)
		if err != nil {
			httpresp.NewErrorMessage(c, 503, "Synthèse indisponible")
			return
		}
		c.Header("Cache-Control", "private, no-store")
		httpresp.NewResult(c, 200, brief)
	})
}
