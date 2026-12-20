package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/middleware"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/service"
	"github.com/malekradhouane/magic/utils/httpresp"
)

// SettingsHandler exposes admin settings endpoints.
type SettingsHandler struct {
	service *service.SettingsService
	auth    gin.HandlerFunc
}

// NewSettingsHandler constructs a SettingsHandler
func NewSettingsHandler(s *service.SettingsService, auth gin.HandlerFunc) *SettingsHandler {
	return &SettingsHandler{service: s, auth: auth}
}

// SetupRoutes registers settings routes
// Admin (auth):
//
//	GET /admin/settings          — list all settings groups
//	GET /admin/settings/:key     — get one settings group
//	PUT /admin/settings/:key     — update one settings group
func (h *SettingsHandler) SetupRoutes(g *gin.RouterGroup) {
	g.GET("/shipping", h.PublicShipping)
	g.GET("/payments", h.PublicPayments)
	admin := g.Group("/admin/settings")
	admin.Use(h.auth)
	admin.Use(middleware.RequireAdmin())
	admin.GET("", h.GetAll)
	admin.GET("/:key", h.GetByKey)
	admin.PUT("/:key", h.Update)
}

// PublicShipping returns the values the storefront must display before checkout.
func (h *SettingsHandler) PublicShipping(c *gin.Context) {
	var value interfaces.SettingsValue
	setting, err := h.service.GetByKey(c.Request.Context(), "shipping")
	if err != nil && !errors.Is(err, errs.ErrNoSuchEntity) {
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, "shipping settings unavailable")
		return
	}
	if setting != nil {
		value = setting.Value
	}
	cost, threshold := service.ShippingQuoteFrom(value)
	httpresp.NewResult(c, http.StatusOK, gin.H{
		"default_shipping_cost":   cost,
		"free_shipping_threshold": threshold,
	})
}

// PublicPayments returns the checkout payment options the storefront may offer.
func (h *SettingsHandler) PublicPayments(c *gin.Context) {
	var value interfaces.SettingsValue
	setting, err := h.service.GetByKey(c.Request.Context(), "payments")
	if err != nil && !errors.Is(err, errs.ErrNoSuchEntity) {
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, "payment settings unavailable")
		return
	}
	if setting != nil {
		value = setting.Value
	}
	httpresp.NewResult(c, http.StatusOK, service.PaymentOptionsFrom(value))
}

// GetAll returns every settings group.
// @Summary List all settings (admin)
// @Tags settings
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Success 200 {array} interfaces.Setting
// @Router /admin/settings [get]
func (h *SettingsHandler) GetAll(c *gin.Context) {
	settings, err := h.service.GetAll(c.Request.Context())
	if err != nil {
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	httpresp.NewResult(c, http.StatusOK, settings)
}

// GetByKey returns a single settings group.
// @Summary Get a settings group (admin)
// @Tags settings
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Param key path string true "Settings key (general, shipping, notifications, seo)"
// @Success 200 {object} interfaces.Setting
// @Failure 404 {object} httpresp.HTTPError
// @Router /admin/settings/{key} [get]
func (h *SettingsHandler) GetByKey(c *gin.Context) {
	key := c.Param("key")
	setting, err := h.service.GetByKey(c.Request.Context(), key)
	if err != nil {
		if errors.Is(err, errs.ErrNoSuchEntity) {
			httpresp.NewErrorMessage(c, http.StatusNotFound, "setting not found")
			return
		}
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	httpresp.NewResult(c, http.StatusOK, setting)
}

// Update upserts a settings group.
// @Summary Update a settings group (admin)
// @Tags settings
// @Accept json
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Param key path string true "Settings key"
// @Param setting body api.UpdateSettingRequest true "Setting value"
// @Success 200 {object} interfaces.Setting
// @Router /admin/settings/{key} [put]
func (h *SettingsHandler) Update(c *gin.Context) {
	key := c.Param("key")
	var req api.UpdateSettingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpresp.NewErrorMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	setting, err := h.service.Update(c.Request.Context(), key, interfaces.SettingsValue(req.Value))
	if err != nil {
		if errors.Is(err, service.ErrInvalidSetting) {
			httpresp.NewErrorMessage(c, http.StatusBadRequest, err.Error())
			return
		}
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	httpresp.NewResult(c, http.StatusOK, setting)
}
