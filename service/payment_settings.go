package service

import (
	"fmt"
	"strings"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/pkg/interfaces"
)

// PaymentSettings is the admin-controlled payment configuration.
// OnlineProvider is kept for a later gateway choice; checkout does not use it yet.
type PaymentSettings struct {
	OnlineEnabled         bool
	OnlineProvider        string
	CashOnDeliveryEnabled bool
	PayInStoreEnabled     bool
}

func defaultPaymentSettings() PaymentSettings {
	return PaymentSettings{
		OnlineEnabled:         false,
		CashOnDeliveryEnabled: true,
		PayInStoreEnabled:     true,
	}
}

func parsePaymentSettings(value interfaces.SettingsValue) (PaymentSettings, error) {
	cfg := defaultPaymentSettings()
	if value == nil {
		return cfg, nil
	}
	if v, ok := value["online_enabled"].(bool); ok {
		cfg.OnlineEnabled = v
	}
	if v, ok := value["cash_on_delivery_enabled"].(bool); ok {
		cfg.CashOnDeliveryEnabled = v
	}
	if v, ok := value["pay_in_store_enabled"].(bool); ok {
		cfg.PayInStoreEnabled = v
	}
	if v, ok := value["online_provider"].(string); ok {
		cfg.OnlineProvider = strings.ToLower(strings.TrimSpace(v))
	}
	if !cfg.CashOnDeliveryEnabled && !cfg.PayInStoreEnabled && !cfg.OnlineEnabled {
		return PaymentSettings{}, fmt.Errorf("%w: at least one payment method must stay enabled", ErrInvalidSetting)
	}
	// Cash on delivery stays available until a live online gateway is wired.
	if !cfg.CashOnDeliveryEnabled {
		return PaymentSettings{}, fmt.Errorf("%w: keep cash on delivery enabled until online payment is live", ErrInvalidSetting)
	}
	if !cfg.PayInStoreEnabled && !cfg.OnlineEnabled {
		return PaymentSettings{}, fmt.Errorf("%w: keep pay in store enabled until online payment is live", ErrInvalidSetting)
	}
	return cfg, nil
}

// GatewayReady reports whether a live online payment gateway is wired.
// The provider is not chosen yet, so checkout stays on cash methods.
func GatewayReady(_ string) bool {
	return false
}

func PaymentOptionsFrom(value interfaces.SettingsValue) api.PaymentOptions {
	cfg, err := parsePaymentSettings(value)
	if err != nil {
		cfg = defaultPaymentSettings()
	}
	ready := GatewayReady(cfg.OnlineProvider)
	provider := ""
	if ready {
		provider = cfg.OnlineProvider
	}
	return api.PaymentOptions{
		CashOnDeliveryEnabled: cfg.CashOnDeliveryEnabled,
		PayInStoreEnabled:     cfg.PayInStoreEnabled,
		OnlineRequested:       cfg.OnlineEnabled,
		GatewayReady:          ready,
		OnlineEnabled:         cfg.OnlineEnabled && ready,
		OnlineProvider:        provider,
	}
}

// NormalizePaymentSettings validates and stores a payments payload without a
// gateway name until a live provider is actually wired.
func NormalizePaymentSettings(value interfaces.SettingsValue) (interfaces.SettingsValue, error) {
	cfg, err := parsePaymentSettings(value)
	if err != nil {
		return nil, err
	}
	out := interfaces.SettingsValue{}
	for k, v := range value {
		out[k] = v
	}
	out["online_enabled"] = cfg.OnlineEnabled
	out["cash_on_delivery_enabled"] = cfg.CashOnDeliveryEnabled
	out["pay_in_store_enabled"] = cfg.PayInStoreEnabled
	if GatewayReady(cfg.OnlineProvider) {
		out["online_provider"] = cfg.OnlineProvider
	} else {
		out["online_provider"] = ""
	}
	return out, nil
}

func isOnlinePaymentMethod(method string) bool {
	switch method {
	case interfaces.PaymentMethodCard, interfaces.PaymentMethodD17, interfaces.PaymentMethodPaymee, interfaces.PaymentMethodKonnect:
		return true
	default:
		return false
	}
}
