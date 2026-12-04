package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	"github.com/malekradhouane/magic/middleware"
	"github.com/malekradhouane/magic/service"
	"github.com/malekradhouane/magic/utils/httpresp"
)

type aiDraftService interface {
	Enabled() bool
	Draft(context.Context, service.ProductDraftInput) (service.ProductDraft, error)
}

type photoDraftService interface {
	PhotoEnabled() bool
	SuggestProduct(context.Context, service.ProductPhotoInput, []byte, string) (service.ProductSuggestions, error)
}

type productImageReader interface {
	ReadProductImage(context.Context, string) ([]byte, string, error)
}

func SetupAIRoutes(g *gin.RouterGroup, auth gin.HandlerFunc, s aiDraftService, images ...productImageReader) {
	admin := g.Group("/admin/ai", auth, middleware.RequireAdmin())
	admin.GET("/status", func(c *gin.Context) {
		photo, ok := s.(photoDraftService)
		photoReady := ok && photo.PhotoEnabled() && len(images) > 0 && images[0] != nil
		httpresp.NewResult(c, http.StatusOK, gin.H{"enabled": s.Enabled(), "photo": photoReady})
	})
	// Separate budgets so a text draft cannot exhaust photo analysis, and the reverse.
	// Each limiter is in-memory and per process: every API replica has its own window.
	photoLimiter := middleware.NewRateLimiter(5, time.Minute)
	draftLimiter := middleware.NewRateLimiter(5, time.Minute)
	admin.POST("/product-photo", photoLimiter.Middleware(), func(c *gin.Context) {
		photo, ok := s.(photoDraftService)
		if !ok || !photo.PhotoEnabled() || len(images) == 0 || images[0] == nil {
			httpresp.NewErrorMessage(c, http.StatusServiceUnavailable, "AI photo analysis unavailable")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
		var input service.ProductPhotoInput
		if c.ShouldBindJSON(&input) != nil || input.Validate() != nil {
			httpresp.NewErrorMessage(c, http.StatusBadRequest, "invalid product photo request")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
		defer cancel()
		data, mime, err := images[0].ReadProductImage(ctx, input.ImageKey)
		if err != nil {
			logrus.WithError(err).WithField("image_key", input.ImageKey).Error("product image read failed")
			httpresp.NewErrorMessage(c, http.StatusUnprocessableEntity, "product image unavailable or unsupported")
			return
		}
		result, err := photo.SuggestProduct(ctx, input, data, mime)
		if errors.Is(err, service.ErrEmptyProductSuggestions) {
			httpresp.NewErrorMessage(c, http.StatusUnprocessableEntity, "no usable suggestions")
			return
		}
		if err != nil {
			logrus.WithError(err).WithField("image_key", input.ImageKey).Error("AI photo generation failed")
			httpresp.NewErrorMessage(c, http.StatusBadGateway, "AI photo generation failed")
			return
		}
		httpresp.NewResult(c, http.StatusOK, result)
	})
	admin.POST("/product-draft", draftLimiter.Middleware(), func(c *gin.Context) {
		if !s.Enabled() {
			httpresp.NewErrorMessage(c, http.StatusServiceUnavailable, "AI unavailable")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var input service.ProductDraftInput
		if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Name) == "" {
			httpresp.NewErrorMessage(c, http.StatusBadRequest, "invalid product details")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 22*time.Second)
		defer cancel()
		result, err := s.Draft(ctx, input)
		if err != nil {
			logrus.WithError(err).Error("AI product draft failed")
			httpresp.NewErrorMessage(c, http.StatusBadGateway, "AI generation failed")
			return
		}
		httpresp.NewResult(c, http.StatusOK, result)
	})
}
