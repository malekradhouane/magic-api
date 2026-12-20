package service

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/sirupsen/logrus"

	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/store/types"
)

const DefaultPendingExpirationDays = 30

var ErrInvalidSetting = errors.New("invalid setting")

func pendingExpirationDays(value interfaces.SettingsValue) (int, error) {
	// A missing setting in an existing installation uses the default.
	raw, exists := value["pending_expiration_days"]
	if !exists {
		return DefaultPendingExpirationDays, nil
	}
	days, ok := settingFloat(raw)
	if !ok || math.IsNaN(days) || days < 1 || days > 3650 || math.Trunc(days) != days {
		return 0, fmt.Errorf("%w: pending_expiration_days must be an integer between 1 and 3650", ErrInvalidSetting)
	}
	return int(days), nil
}

// SettingsService handles settings business logic
type SettingsService struct {
	store  types.SettingsStore
	logger *logrus.Logger
}

// NewSettingsService constructs a SettingsService
func NewSettingsService(store types.SettingsStore, logger *logrus.Logger) *SettingsService {
	if logger == nil {
		logger = logrus.New()
	}
	return &SettingsService{store: store, logger: logger}
}

// GetAll returns every settings group
func (ss *SettingsService) GetAll(ctx context.Context) ([]*interfaces.Setting, error) {
	settings, err := ss.store.GetAll(ctx)
	if err != nil {
		ss.logger.WithError(err).Error("Failed to get all settings")
		return nil, err
	}
	return settings, nil
}

// GetByKey returns a single settings group by key
func (ss *SettingsService) GetByKey(ctx context.Context, key string) (*interfaces.Setting, error) {
	setting, err := ss.store.GetByKey(ctx, key)
	if err != nil {
		ss.logger.WithError(err).WithField("key", key).Error("Failed to get setting")
		return nil, err
	}
	return setting, nil
}

// Update upserts a single settings group
func (ss *SettingsService) Update(ctx context.Context, key string, value interfaces.SettingsValue) (*interfaces.Setting, error) {
	if key == "ai" {
		if _, err := ParseAISettings(value); err != nil {
			return nil, err
		}
	}
	if key == "orders" {
		if _, err := pendingExpirationDays(value); err != nil {
			return nil, err
		}
	}
	if key == "payments" {
		normalized, err := NormalizePaymentSettings(value)
		if err != nil {
			return nil, err
		}
		value = normalized
	}
	setting, err := ss.store.Upsert(ctx, key, value)
	if err != nil {
		ss.logger.WithError(err).WithField("key", key).Error("Failed to update setting")
		return nil, err
	}
	return setting, nil
}
