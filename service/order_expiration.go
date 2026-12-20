package service

import (
	"context"
	"errors"
	"time"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/pkg/interfaces"
)

// ExpirePendingOrders cancels overdue pending orders, using the same locked
// transaction as a manual cancellation to restore inventory and promotions.
func (os *OrderService) ExpirePendingOrders(ctx context.Context, now time.Time) error {
	days := DefaultPendingExpirationDays
	if os.settingsService != nil {
		setting, err := os.settingsService.GetByKey(ctx, "orders")
		if err != nil && !errors.Is(err, errs.ErrNoSuchEntity) {
			return err
		}
		if setting != nil {
			days, err = pendingExpirationDays(setting.Value)
			if err != nil {
				return err
			}
		}
	}
	cutoff := now.UTC().AddDate(0, 0, -days)
	const batchSize = 100
	var after string
	var failures error
	for {
		ids, err := os.orderStore.ExpiredPendingIDs(ctx, cutoff, after, batchSize)
		if err != nil {
			return errors.Join(failures, err)
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return errors.Join(failures, err)
			}
			if err := os.expirePendingOrder(ctx, id, cutoff); err != nil {
				failures = errors.Join(failures, err)
				os.logger.WithError(err).WithField("order_id", id).Error("Failed to expire pending order")
			}
			after = id
		}
		if len(ids) < batchSize {
			return failures
		}
	}
}

func (os *OrderService) expirePendingOrder(ctx context.Context, id string, cutoff time.Time) error {
	return os.orderStore.InTransaction(ctx, func(tx context.Context) error {
		order, err := os.orderStore.GetByID(tx, id)
		if errors.Is(err, errs.ErrNoSuchEntity) {
			return nil
		}
		if err != nil {
			return err
		}
		// Confirmation and cancellation acquire the same row lock.
		if order.Status != interfaces.OrderStatusPending || order.CreatedAt.After(cutoff) {
			return nil
		}
		status := interfaces.OrderStatusCancelled
		_, _, err = os.updateLockedOrder(tx, id, order, &api.UpdateOrderStatusRequest{Status: &status})
		return err
	})
}

func (os *OrderService) RunPendingExpiration(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := os.ExpirePendingOrders(ctx, time.Now()); err != nil && ctx.Err() == nil {
			os.logger.WithError(err).Error("Pending order expiration failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
