package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestGuestTrackingScopeAndExpiration(t *testing.T) {
	s := OrderService{trackingKey: []byte(strings.Repeat("x", 32))}
	a := interfaces.Order{ID: uuid.New()}
	tok := s.GuestToken(&a)
	require.True(t, s.ValidGuestToken(a.ID.String(), tok))
	require.False(t, s.ValidGuestToken(uuid.NewString(), tok))
	expiry := strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)
	require.False(t, s.ValidGuestToken(a.ID.String(), expiry+"."+s.trackingMAC(a.ID.String(), expiry)))
	owner := uuid.New()
	a.UserID = &owner
	require.Empty(t, s.GuestToken(&a))
}

func TestCheckoutKeyCannotBeReusedForDifferentRequest(t *testing.T) {
	orders := new(MockOrderStore)
	key := uuid.NewString()
	orders.On("FindCheckout", mock.Anything, key).Return(&interfaces.Order{CheckoutFingerprint: "different"}, nil)
	svc := OrderService{orderStore: orders}
	_, err := svc.Create(context.Background(), &api.CreateOrderRequest{CheckoutKey: key, Items: []api.CreateOrderItemRequest{{Quantity: 1}}}, "")
	require.ErrorContains(t, err, "different request")
	orders.AssertNotCalled(t, "Create")
}

func TestCannotReopenCancelledOrder(t *testing.T) {
	orders := new(MockOrderStore)
	id := uuid.NewString()
	orders.On("GetByID", mock.Anything, id).Return(&interfaces.Order{Status: "cancelled"}, nil)
	svc := OrderService{orderStore: orders}
	shipped := "shipped"
	_, err := svc.UpdateStatus(context.Background(), id, &api.UpdateOrderStatusRequest{Status: &shipped})
	require.ErrorContains(t, err, "cancelled")
	orders.AssertNotCalled(t, "UpdateStatus")
}

func TestCheckoutReplayReturnsCommittedOrder(t *testing.T) {
	orders := new(MockOrderStore)
	key := uuid.NewString()
	req := api.CreateOrderRequest{CheckoutKey: key, Items: []api.CreateOrderItemRequest{{Quantity: 1}}}
	encoded, err := json.Marshal(req)
	require.NoError(t, err)
	previous := &interfaces.Order{ID: uuid.New(), CheckoutFingerprint: fmt.Sprintf("%x", sha256.Sum256(append([]byte("|"), encoded...)))}
	orders.On("FindCheckout", mock.Anything, key).Return(previous, nil)
	svc := OrderService{orderStore: orders}
	got, err := svc.Create(context.Background(), &req, "")
	require.NoError(t, err)
	require.Equal(t, previous.ID, got.ID)
	orders.AssertNotCalled(t, "Create")
}

func TestGuestStockReservedOnlyOnFirstConfirmation(t *testing.T) {
	orders := new(MockOrderStore)
	products := new(MockProductStore)
	svc := OrderService{orderStore: orders, productStore: products}
	id, pid := uuid.NewString(), uuid.New()
	o := &interfaces.Order{Status: "pending", Items: []interfaces.OrderItem{{ProductID: &pid, Size: "S", Color: "blue", Quantity: 2}}}
	orders.On("GetByID", mock.Anything, id).Return(o, nil)
	products.On("DecrementVariantStock", mock.Anything, pid.String(), "S", "blue", 2).Return(nil).Once()
	orders.On("UpdateStatus", mock.Anything, id, mock.Anything).Return(o, nil)
	status := "confirmed"
	_, err := svc.UpdateStatus(context.Background(), id, &api.UpdateOrderStatusRequest{Status: &status})
	require.NoError(t, err)
	o.Metadata = interfaces.JSONMap{orderMetaStockReserved: true}
	o.Status = status
	_, err = svc.UpdateStatus(context.Background(), id, &api.UpdateOrderStatusRequest{Status: &status})
	require.NoError(t, err)
	products.AssertExpectations(t)
}
