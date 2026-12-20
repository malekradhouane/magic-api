package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	jwt "github.com/appleboy/gin-jwt/v2"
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
	SuggestProductFromImage(context.Context, service.ProductPhotoInput, service.ProductImageLoader) (service.ProductSuggestions, error)
}

type productImageReader interface {
	ReadProductImage(context.Context, string) ([]byte, string, error)
}

func aiRequestContext(c *gin.Context) context.Context {
	actor, _ := jwt.ExtractClaims(c)["id"].(string)
	return service.WithAIActor(c.Request.Context(), actor)
}

func aiControlError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		httpresp.NewErrorMessage(c, http.StatusGatewayTimeout, "AI workflow timed out")
	case errors.Is(err, service.ErrAIQuota):
		httpresp.NewErrorMessage(c, http.StatusTooManyRequests, "AI quota exceeded")
	case errors.Is(err, service.ErrAIDisabled), errors.Is(err, service.ErrAIControl):
		httpresp.NewErrorMessage(c, http.StatusServiceUnavailable, "AI unavailable")
	default:
		return false
	}
	return true
}

func SetupAIRoutes(g *gin.RouterGroup, auth gin.HandlerFunc, s aiDraftService, images ...productImageReader) {
	admin := g.Group("/admin/ai", auth, middleware.RequireAdmin())
	var control *service.AIControl
	if controlled, ok := s.(interface{ Control() *service.AIControl }); ok {
		control = controlled.Control()
	}
	admin.GET("/usage", func(c *gin.Context) {
		if control == nil {
			httpresp.NewErrorMessage(c, http.StatusServiceUnavailable, "AI usage unavailable")
			return
		}
		result, err := control.Summary(c.Request.Context())
		if err != nil {
			httpresp.NewErrorMessage(c, http.StatusServiceUnavailable, "AI usage unavailable")
			return
		}
		httpresp.NewResult(c, http.StatusOK, result)
	})
	admin.GET("/status", func(c *gin.Context) {
		photo, ok := s.(photoDraftService)
		photoReady := ok && photo.PhotoEnabled() && len(images) > 0 && images[0] != nil
		enabled := s.Enabled()
		if _, requiresControl := s.(interface{ Control() *service.AIControl }); requiresControl && control == nil {
			enabled = false
		}
		if control != nil {
			config, err := control.Config(c.Request.Context())
			enabled = enabled && err == nil && config.Enabled
		}
		httpresp.NewResult(c, http.StatusOK, gin.H{"enabled": enabled, "photo": enabled && photoReady})
	})
	// The transport cap protects request parsing and storage reads; the actual
	// shared generation quota is reserved transactionally in AIControl.
	transportLimit := 5
	if control != nil {
		transportLimit = 60
	}
	photoLimiter := middleware.NewRateLimiter(transportLimit, time.Minute)
	draftLimiter := middleware.NewRateLimiter(transportLimit, time.Minute)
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
		ctx, cancel := context.WithTimeout(aiRequestContext(c), 25*time.Second)
		defer cancel()
		result, err := photo.SuggestProductFromImage(ctx, input, images[0].ReadProductImage)
		if errors.Is(err, service.ErrProductImageUnavailable) || errors.Is(err, service.ErrInvalidProductPhoto) {
			httpresp.NewErrorMessage(c, http.StatusUnprocessableEntity, "product image unavailable or unsupported")
			return
		}
		if aiControlError(c, err) {
			return
		}
		if errors.Is(err, service.ErrEmptyProductSuggestions) {
			httpresp.NewErrorMessage(c, http.StatusUnprocessableEntity, "no usable suggestions")
			return
		}
		if err != nil {
			logrus.WithField("error_type", fmt.Sprintf("%T", err)).Error("AI photo generation failed")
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
		ctx, cancel := context.WithTimeout(aiRequestContext(c), 22*time.Second)
		defer cancel()
		result, err := s.Draft(ctx, input)
		if aiControlError(c, err) {
			return
		}
		if err != nil {
			logrus.WithField("error_type", fmt.Sprintf("%T", err)).Error("AI product draft failed")
			httpresp.NewErrorMessage(c, http.StatusBadGateway, "AI generation failed")
			return
		}
		httpresp.NewResult(c, http.StatusOK, result)
	})
}
