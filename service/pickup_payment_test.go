package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/pkg/interfaces"
)

func TestOrderService_Create_PickupHasNoShippingFee(t *testing.T) {
	t.Parallel()
	prodStore := new(MockProductStore)
	orderStore := new(MockOrderStore)
	boutiqueStore := new(MockBoutiqueStore)
	svc := newTestOrderService(orderStore, prodStore, new(MockPromoStore), new(MockUserStore), new(MockAddressStore))
	svc.SetBoutiqueStore(boutiqueStore)

	prodID := uuid.New()
	storeID := uuid.New()
	prodStore.On("GetByID", mock.Anything, prodID.String()).
		Return(&interfaces.Product{
			ID: prodID, Name: "Chemise", IsActive: true, Price: 50,
			Variants: []interfaces.ProductVariant{{Size: "M", Color: "Noir", Stock: 4}},
		}, nil)
	prodStore.On("DecrementVariantStock", mock.Anything, prodID.String(), "M", "Noir", 1).Return(nil)
	boutiqueStore.On("GetByID", mock.Anything, storeID.String()).
		Return(&interfaces.Boutique{
			ID: storeID, Code: "01", Name: "MAGIC Nabeul", City: "Nabeul",
			Address: "Rue Habib Bourguiba", Gouvernorat: "Nabeul", IsActive: true,
			Latitude: 36.45, Longitude: 10.73,
		}, nil)

	orderStore.On("Create", mock.Anything, mock.MatchedBy(func(o *interfaces.Order) bool {
		return o.FulfillmentType == interfaces.FulfillmentPickup &&
			o.ShippingFee == 0 &&
			o.TotalPrice == 50 &&
			o.StoreID != nil && *o.StoreID == storeID &&
			o.PaymentMethod == interfaces.PaymentMethodCash
	}), mock.Anything).Return(&interfaces.Order{
		ID: uuid.New(), OrderNumber: "AFR-PICKUP", ShippingFee: 0, TotalPrice: 50,
		FulfillmentType: interfaces.FulfillmentPickup,
	}, nil)

	got, err := svc.Create(context.Background(), &api.CreateOrderRequest{
		Items:           []api.CreateOrderItemRequest{{ProductID: prodID.String(), Quantity: 1, Size: "M", Color: "Noir"}},
		FulfillmentType: interfaces.FulfillmentPickup,
		StoreID:         storeID.String(),
		ShippingInfo:    interfaces.ShippingInfo{FirstName: "Amina", LastName: "Ben", Phone: "+21622334455"},
	}, "")
	require.NoError(t, err)
	assert.Equal(t, float64(0), got.ShippingFee)
}

func TestOrderService_Create_PickupRequiresStore(t *testing.T) {
	t.Parallel()
	prodStore := new(MockProductStore)
	svc := newTestOrderService(new(MockOrderStore), prodStore, new(MockPromoStore), new(MockUserStore), new(MockAddressStore))
	svc.SetBoutiqueStore(new(MockBoutiqueStore))

	prodID := uuid.New()
	prodStore.On("GetByID", mock.Anything, prodID.String()).
		Return(&interfaces.Product{
			ID: prodID, Name: "Chemise", IsActive: true, Price: 50,
			Variants: []interfaces.ProductVariant{{Size: "M", Color: "Noir", Stock: 4}},
		}, nil)

	_, err := svc.Create(context.Background(), &api.CreateOrderRequest{
		Items:           []api.CreateOrderItemRequest{{ProductID: prodID.String(), Quantity: 1, Size: "M", Color: "Noir"}},
		FulfillmentType: interfaces.FulfillmentPickup,
		ShippingInfo:    interfaces.ShippingInfo{Phone: "+21622334455"},
	}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boutique obligatoire")
}

func TestOrderService_Create_PickupInactiveStore(t *testing.T) {
	t.Parallel()
	prodStore := new(MockProductStore)
	boutiqueStore := new(MockBoutiqueStore)
	svc := newTestOrderService(new(MockOrderStore), prodStore, new(MockPromoStore), new(MockUserStore), new(MockAddressStore))
	svc.SetBoutiqueStore(boutiqueStore)

	prodID := uuid.New()
	storeID := uuid.New()
	prodStore.On("GetByID", mock.Anything, prodID.String()).
		Return(&interfaces.Product{
			ID: prodID, Name: "Chemise", IsActive: true, Price: 50,
			Variants: []interfaces.ProductVariant{{Size: "M", Color: "Noir", Stock: 4}},
		}, nil)
	boutiqueStore.On("GetByID", mock.Anything, storeID.String()).
		Return(&interfaces.Boutique{ID: storeID, IsActive: false}, nil)

	_, err := svc.Create(context.Background(), &api.CreateOrderRequest{
		Items:           []api.CreateOrderItemRequest{{ProductID: prodID.String(), Quantity: 1, Size: "M", Color: "Noir"}},
		FulfillmentType: interfaces.FulfillmentPickup,
		StoreID:         storeID.String(),
		ShippingInfo:    interfaces.ShippingInfo{Phone: "+21622334455"},
	}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "n'accepte pas")
}

func TestOrderService_Create_OnlinePaymentDisabled(t *testing.T) {
	t.Parallel()
	prodStore := new(MockProductStore)
	svc := newTestOrderService(new(MockOrderStore), prodStore, new(MockPromoStore), new(MockUserStore), new(MockAddressStore))

	prodID := uuid.New()
	prodStore.On("GetByID", mock.Anything, prodID.String()).
		Return(&interfaces.Product{
			ID: prodID, Name: "Chemise", IsActive: true, Price: 50,
			Variants: []interfaces.ProductVariant{{Size: "M", Color: "Noir", Stock: 4}},
		}, nil)

	_, err := svc.Create(context.Background(), &api.CreateOrderRequest{
		Items:         []api.CreateOrderItemRequest{{ProductID: prodID.String(), Quantity: 1, Size: "M", Color: "Noir"}},
		PaymentMethod: interfaces.PaymentMethodKonnect,
		ShippingInfo:  interfaces.ShippingInfo{Phone: "+21622334455", Gouvernorat: "Tunis", Address: "Rue"},
	}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "paiement en ligne est désactivé")
}

func TestPaymentOptionsFrom_OnlineHiddenUntilGatewayReady(t *testing.T) {
	t.Setenv("MAGIC_KONNECT_API_KEY", "test-key")
	t.Setenv("MAGIC_KONNECT_WALLET_ID", "test-wallet")
	opts := PaymentOptionsFrom(interfaces.SettingsValue{
		"online_enabled": true, "online_provider": "konnect",
		"cash_on_delivery_enabled": true, "pay_in_store_enabled": true,
	})
	assert.True(t, opts.OnlineRequested)
	assert.False(t, opts.GatewayReady)
	assert.False(t, opts.OnlineEnabled)
	assert.Empty(t, opts.OnlineProvider)
}

func TestNormalizePaymentSettings_ClearsUnreadyProvider(t *testing.T) {
	got, err := NormalizePaymentSettings(interfaces.SettingsValue{
		"online_enabled": false, "online_provider": "konnect",
		"cash_on_delivery_enabled": true, "pay_in_store_enabled": true,
	})
	require.NoError(t, err)
	assert.Equal(t, "", got["online_provider"])
	assert.Equal(t, true, got["cash_on_delivery_enabled"])
	assert.Equal(t, true, got["pay_in_store_enabled"])
}

func TestParsePaymentSettings_AllowsEmptyProvider(t *testing.T) {
	cfg, err := parsePaymentSettings(interfaces.SettingsValue{
		"online_enabled": false, "cash_on_delivery_enabled": true, "pay_in_store_enabled": true,
	})
	require.NoError(t, err)
	assert.Empty(t, cfg.OnlineProvider)
}

func TestParsePaymentSettings_RequiresCashOnDelivery(t *testing.T) {
	_, err := parsePaymentSettings(interfaces.SettingsValue{
		"online_enabled": false, "cash_on_delivery_enabled": false, "pay_in_store_enabled": true,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidSetting)
}

func TestParsePaymentSettings_RequiresOneMethod(t *testing.T) {
	_, err := parsePaymentSettings(interfaces.SettingsValue{
		"online_enabled": false, "cash_on_delivery_enabled": false, "pay_in_store_enabled": false,
		"online_provider": "konnect",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidSetting)
}

func TestParsePaymentSettings_RequiresCashUntilOnlineIsLive(t *testing.T) {
	_, err := parsePaymentSettings(interfaces.SettingsValue{
		"online_enabled": true, "cash_on_delivery_enabled": false, "pay_in_store_enabled": false,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidSetting)
	assert.Contains(t, err.Error(), "cash on delivery")
}

func TestBuildOrderConfirmationData_PickupLabels(t *testing.T) {
	svc := newTestOrderService(new(MockOrderStore), new(MockProductStore), new(MockPromoStore), new(MockUserStore), new(MockAddressStore))
	order := &interfaces.Order{
		OrderNumber:     "AFR-PICKUP",
		FulfillmentType: interfaces.FulfillmentPickup,
		PaymentMethod:   interfaces.PaymentMethodCash,
		ShippingFee:     0,
		TotalPrice:      50,
		Currency:        "TND",
		ShippingInfo:    interfaces.ShippingInfo{FirstName: "Amina", LastName: "Ben", Phone: "+21622334455", Address: "Rue Habib Bourguiba, Nabeul", Gouvernorat: "Nabeul"},
		StoreSnapshot:   interfaces.JSONMap{"name": "MAGIC Nabeul — Habib Bourguiba"},
	}
	data := svc.buildOrderConfirmationData(order)
	assert.Equal(t, "Retrait boutique", data.ShippingLabel)
	assert.Equal(t, "Boutique de retrait", data.AddressLabel)
	assert.Equal(t, "Paiement en boutique", data.PaymentMethod)
	assert.Contains(t, data.ShippingAddress, "MAGIC Nabeul")
}

func TestBoutiqueService_Create_RejectsMissingCoords(t *testing.T) {
	svc := NewBoutiqueService(new(MockBoutiqueStore), nil)
	_, err := svc.Create(context.Background(), &api.CreateBoutiqueRequest{
		Code: "11", Name: "Test", City: "Tunis", Address: "Rue", Gouvernorat: "Tunis",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "coordinates")
}

func TestBoutiqueService_Get_NotFound(t *testing.T) {
	store := new(MockBoutiqueStore)
	id := uuid.New().String()
	store.On("GetByID", mock.Anything, id).Return((*interfaces.Boutique)(nil), errs.ErrNoSuchEntity)
	svc := NewBoutiqueService(store, nil)
	_, err := svc.Get(context.Background(), id)
	require.ErrorIs(t, err, errs.ErrNoSuchEntity)
}

func TestBoutiqueService_Get_InvalidID(t *testing.T) {
	svc := NewBoutiqueService(new(MockBoutiqueStore), nil)
	_, err := svc.Get(context.Background(), "not-a-store")
	require.ErrorIs(t, err, errs.ErrNoSuchEntity)
}
