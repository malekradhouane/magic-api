package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/malekradhouane/magic/internal/analyst"
	"github.com/malekradhouane/magic/middleware"
	"github.com/malekradhouane/magic/service"
	"github.com/malekradhouane/magic/utils/httpresp"
)

type analystService interface {
	Analyze(context.Context, analyst.Input) (analyst.Report, error)
}

func SetupBusinessAnalyst(g *gin.RouterGroup, auth gin.HandlerFunc, analystService analystService) {
	limit := middleware.NewRateLimiter(60, time.Minute)
	g.POST("/admin/ai/business-analyst", auth, middleware.RequireAdmin(), limit.Middleware(), func(c *gin.Context) {
		var in analyst.Input
		d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			httpresp.NewErrorMessage(c, 400, "Demande invalide")
			return
		}
		r, err := analystService.Analyze(aiRequestContext(c), in)
		switch {
		case aiControlError(c, err):
			return
		case errors.Is(err, service.ErrAnalystInput):
			httpresp.NewErrorMessage(c, 400, "Question ou mois invalide")
		case errors.Is(err, context.DeadlineExceeded):
			httpresp.NewErrorMessage(c, 504, "Délai d’analyse dépassé")
		case err != nil:
			httpresp.NewErrorMessage(c, 502, "Rapport indisponible")
		default:
			httpresp.NewResult(c, 200, r)
		}
	})
}
