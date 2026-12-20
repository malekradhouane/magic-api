package handler

import (
	"errors"
	"net/http"

	"github.com/asaskevich/govalidator"
	"github.com/gin-gonic/gin"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/middleware"
	"github.com/malekradhouane/magic/service"
	"github.com/malekradhouane/magic/utils/httpresp"
)

type BoutiqueHandler struct {
	service *service.BoutiqueService
	auth    gin.HandlerFunc
}

func NewBoutiqueHandler(s *service.BoutiqueService, auth gin.HandlerFunc) *BoutiqueHandler {
	return &BoutiqueHandler{service: s, auth: auth}
}

func (h *BoutiqueHandler) SetupRoutes(g *gin.RouterGroup) {
	g.GET("/stores", h.ListPublic)
	g.GET("/stores/:id", h.GetPublic)

	admin := g.Group("/admin/stores")
	admin.Use(h.auth)
	admin.Use(middleware.RequireAdmin())
	admin.GET("", h.ListAdmin)
	admin.POST("", h.Create)
	admin.PATCH("/:id", h.Update)
	admin.DELETE("/:id", h.Delete)
}

func (h *BoutiqueHandler) ListPublic(c *gin.Context) {
	stores, err := h.service.ListPublic(c.Request.Context())
	if err != nil {
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	httpresp.NewResult(c, http.StatusOK, stores)
}

func (h *BoutiqueHandler) GetPublic(c *gin.Context) {
	store, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, errs.ErrNoSuchEntity) {
			httpresp.NewErrorMessage(c, http.StatusNotFound, "store not found")
			return
		}
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	if !store.IsActive {
		httpresp.NewErrorMessage(c, http.StatusNotFound, "store not found")
		return
	}
	httpresp.NewResult(c, http.StatusOK, store)
}

func (h *BoutiqueHandler) ListAdmin(c *gin.Context) {
	stores, err := h.service.ListAdmin(c.Request.Context())
	if err != nil {
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	httpresp.NewResult(c, http.StatusOK, stores)
}

func (h *BoutiqueHandler) Create(c *gin.Context) {
	var req api.CreateBoutiqueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpresp.NewErrorMessage(c, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := govalidator.ValidateStruct(&req); err != nil {
		httpresp.NewErrorMessage(c, http.StatusBadRequest, err.Error())
		return
	}
	store, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		httpresp.NewErrorMessage(c, http.StatusBadRequest, err.Error())
		return
	}
	httpresp.NewResult(c, http.StatusCreated, store)
}

func (h *BoutiqueHandler) Update(c *gin.Context) {
	var req api.UpdateBoutiqueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpresp.NewErrorMessage(c, http.StatusBadRequest, err.Error())
		return
	}
	store, err := h.service.Update(c.Request.Context(), c.Param("id"), &req)
	if err != nil {
		if errors.Is(err, errs.ErrNoSuchEntity) {
			httpresp.NewErrorMessage(c, http.StatusNotFound, "store not found")
			return
		}
		httpresp.NewErrorMessage(c, http.StatusBadRequest, err.Error())
		return
	}
	httpresp.NewResult(c, http.StatusOK, store)
}

func (h *BoutiqueHandler) Delete(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id")); err != nil {
		if errors.Is(err, errs.ErrNoSuchEntity) {
			httpresp.NewErrorMessage(c, http.StatusNotFound, "store not found")
			return
		}
		httpresp.NewErrorMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
