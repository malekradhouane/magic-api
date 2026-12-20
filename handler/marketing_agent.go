package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/malekradhouane/magic/middleware"
	"github.com/malekradhouane/magic/service"
	"github.com/malekradhouane/magic/utils/httpresp"
)

type marketingDraftService interface {
	Draft(context.Context, service.MarketingInput) (service.MarketingDraft, error)
}

func SetupMarketingAgent(g *gin.RouterGroup, auth gin.HandlerFunc, s marketingDraftService) {
	limit := middleware.NewRateLimiter(60, time.Minute)
	g.POST("/admin/ai/marketing-draft", auth, middleware.RequireAdmin(), limit.Middleware(), func(c *gin.Context) {
		var in service.MarketingInput
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&in) != nil || decoder.Decode(new(any)) != io.EOF {
			httpresp.NewErrorMessage(c, 400, "Demande invalide")
			return
		}
		draft, err := s.Draft(aiRequestContext(c), in)
		switch {
		case aiControlError(c, err):
			return
		case errors.Is(err, service.ErrMarketingInput):
			httpresp.NewErrorMessage(c, 400, "Canal, produit ou angle invalide")
		case errors.Is(err, service.ErrMarketingProduct):
			httpresp.NewErrorMessage(c, 422, "Vérifiez que la fiche est active, tarifée en TND et possède une variante disponible.")
		case errors.Is(err, service.ErrMarketingAngle):
			httpresp.NewErrorMessage(c, 422, "Ce brief dépasse les angles disponibles. Choisissez un angle proposé.")
		case err != nil:
			httpresp.NewErrorMessage(c, 502, "Préparation du brouillon indisponible")
		default:
			c.Header("Cache-Control", "private, no-store")
			httpresp.NewResult(c, 200, draft)
		}
	})
}
