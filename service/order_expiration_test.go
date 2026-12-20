package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/store/types"
)

type expirationSettings struct {
	types.SettingsStore
	value interfaces.SettingsValue
}

func (s expirationSettings) GetByKey(context.Context, string) (*interfaces.Setting, error) {
	return &interfaces.Setting{Value: s.value}, nil
}

func TestPendingExpirationSettings(t *testing.T) {
	days, err := pendingExpirationDays(nil)
	require.NoError(t, err)
	require.Equal(t, 30, days)
	days, err = pendingExpirationDays(interfaces.SettingsValue{"pending_expiration_days": 7.0})
	require.NoError(t, err)
	require.Equal(t, 7, days)
	for _, invalid := range []any{0, -1, 1.5, "15", 3651, nil} {
		_, err := pendingExpirationDays(interfaces.SettingsValue{"pending_expiration_days": invalid})
		require.ErrorIs(t, err, ErrInvalidSetting)
	}
}

func TestExpirePendingOrdersUsesSettingsAndReleasesStockOnce(t *testing.T) {
	orders, products, promos := new(MockOrderStore), new(MockProductStore), new(MockPromoStore)
	settings := NewSettingsService(expirationSettings{value: interfaces.SettingsValue{"pending_expiration_days": 7}}, nil)
	svc := NewOrderService(orders, products, NewPromoService(promos, nil), nil, nil, settings, nil, "", "", "", nil)
	now := time.Now().UTC()
	cutoff := now.AddDate(0, 0, -7)
	id, confirmedID, recentID, pid := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	code := "TEST"
	order := &interfaces.Order{
		ID: id, CreatedAt: cutoff, Status: "pending", PromoCode: &code,
		Metadata: interfaces.JSONMap{orderMetaStockReserved: true},
		Items:    []interfaces.OrderItem{{ProductID: &pid, Size: "M", Color: "Noir", Quantity: 2}},
	}
	orders.On("ExpiredPendingIDs", mock.Anything, cutoff, "", 100).Return([]string{id.String(), confirmedID.String(), recentID.String()}, nil)
	orders.On("GetByID", mock.Anything, id.String()).Return(order, nil)
	orders.On("GetByID", mock.Anything, confirmedID.String()).Return(&interfaces.Order{Status: "confirmed", CreatedAt: cutoff}, nil)
	orders.On("GetByID", mock.Anything, recentID.String()).Return(&interfaces.Order{Status: "pending", CreatedAt: cutoff.Add(time.Second)}, nil)
	products.On("IncrementVariantStock", mock.Anything, pid.String(), "M", "Noir", 2).Return(nil).Once()
	promos.On("ReleaseByOrder", mock.Anything, id.String()).Return(nil).Once()
	orders.On("UpdateStatus", mock.Anything, id.String(), mock.MatchedBy(func(fields map[string]interface{}) bool {
		return fields["status"] == "cancelled" && fields["metadata"].(interfaces.JSONMap).Bool(orderMetaStockReleased)
	})).Return(order, nil).Once()
	require.NoError(t, svc.ExpirePendingOrders(context.Background(), now))
	order.Status = "cancelled"
	require.NoError(t, svc.ExpirePendingOrders(context.Background(), now))
	products.AssertExpectations(t)
	promos.AssertExpectations(t)
	orders.AssertExpectations(t)
}

func TestPriceChangeDoesNotReserveStock(t *testing.T) {
	orders, products := new(MockOrderStore), new(MockProductStore)
	svc := NewOrderService(orders, products, nil, nil, nil, nil, nil, "", "", "", nil)
	pid := uuid.New()
	products.On("GetByID", mock.Anything, pid.String()).Return(&interfaces.Product{
		ID: pid, IsActive: true, Price: 50, Variants: []interfaces.ProductVariant{{Size: "M", Color: "Noir", Stock: 4}},
	}, nil)
	expected := 50.0
	_, err := svc.Create(context.Background(), &api.CreateOrderRequest{ExpectedTotal: &expected, Items: []api.CreateOrderItemRequest{{ProductID: pid.String(), Size: "M", Color: "Noir", Quantity: 1}}, ShippingInfo: interfaces.ShippingInfo{Gouvernorat: "Tunis", Address: "Rue"}}, "")
	var changed *OrderPriceChanged
	require.True(t, errors.As(err, &changed))
	require.Equal(t, 58.0, changed.Total)
	orders.AssertNotCalled(t, "Create")
	products.AssertNotCalled(t, "DecrementVariantStock")
}
