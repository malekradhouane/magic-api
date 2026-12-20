package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/service"
	"github.com/malekradhouane/magic/store/types"
)

func TestAdminCreationRouteRequiresSuperAdmin(t *testing.T) {
	for role, expected := range map[string]int{"user": 403, "admin": 403, "superadmin": 400, "root": 400} {
		t.Run(role, func(t *testing.T) {
			router := gin.New()
			auth := func(c *gin.Context) { c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": role}) }
			NewUserHandler(nil, nil, auth, nil, nil).SetupUsersRoutes(router.Group("/api"))
			// A caller with permission reaches request validation.
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("POST", "/api/users/admins", nil))
			require.Equal(t, expected, w.Code)
		})
	}
}

type storedOrder struct {
	types.OrderStore
	order *interfaces.Order
}

func (s storedOrder) GetByID(context.Context, string) (*interfaces.Order, error) { return s.order, nil }

func TestOrderDetailsRequireOwnerOrScopedGuestToken(t *testing.T) {
	order := &interfaces.Order{
		ID:           uuid.New(),
		Status:       "pending",
		ShippingInfo: interfaces.ShippingInfo{Email: "private@example.test", Address: "12 rue de la Kasbah"},
		Metadata:     interfaces.JSONMap{"staff_note": "internal"},
	}
	svc := service.NewOrderService(storedOrder{order: order}, nil, nil, nil, nil, nil, nil, "", "", "", nil)
	svc.SetTrackingKey([]byte(strings.Repeat("x", 32)))
	h := &OrderHandler{service: svc}
	token := svc.GuestToken(order)
	var caller string
	router := gin.New()
	router.GET("/orders/:id", func(c *gin.Context) { c.Set("JWT_PAYLOAD", jwt.MapClaims{"id": caller}) }, h.Get)
	request := func(token string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/orders/"+order.ID.String(), nil)
		req.Header.Set("X-Order-Token", token)
		router.ServeHTTP(w, req)
		return w
	}
	require.Equal(t, 401, request("").Code)
	w := request(token)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), order.ShippingInfo.Address)
	require.NotContains(t, w.Body.String(), "staff_note")
	owner := uuid.New()
	order.UserID = &owner
	require.Equal(t, 403, request(token).Code)
	caller = uuid.NewString()
	require.Equal(t, 403, request("").Code)
	caller = owner.String()
	w = request("")
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), order.ShippingInfo.Email)
}
