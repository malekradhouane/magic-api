package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/store/types"
)

var (
	_ types.OrderStore = &OrderStore{}

	theOrderStoreMtx sync.Mutex
	theOrderStore    *OrderStore
)

// OrderStore is the PostgreSQL implementation of OrderStore
type OrderStore struct {
	*Client
}

func (os *OrderStore) ExpiredPendingIDs(ctx context.Context, cutoff time.Time, after string, limit int) ([]string, error) {
	query := os.db(ctx).Model(&interfaces.Order{}).
		Where("status = ? AND created_at <= ?", interfaces.OrderStatusPending, cutoff).
		Order("id ASC").Limit(limit)
	if after != "" {
		query = query.Where("id > ?", after)
	}
	var ids []string
	err := query.Pluck("id", &ids).Error
	return ids, err
}

// NewOrderStore creates the singleton OrderStore
func NewOrderStore() (*OrderStore, error) {
	theOrderStoreMtx.Lock()
	defer theOrderStoreMtx.Unlock()

	if theOrderStore != nil {
		return theOrderStore, nil
	}
	if err := MustClientInitialized(client); err != nil {
		return nil, err
	}
	theOrderStore = &OrderStore{Client: client}

	logrus.Info("OrderStore created")
	return theOrderStore, nil
}

// FindCheckout serializes retries even before the first order row exists.
func (os *OrderStore) FindCheckout(ctx context.Context, key string) (*interfaces.Order, error) {
	db := os.db(ctx)
	if err := db.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", key).Error; err != nil {
		return nil, err
	}
	var order interfaces.Order
	err := db.Preload("Items").Where("checkout_key = ?", key).Take(&order).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// Create persists an order with its items in a single transaction
func (os *OrderStore) Create(ctx context.Context, order *interfaces.Order, items []interfaces.OrderItem) (*interfaces.Order, error) {
	if order == nil {
		return nil, fmt.Errorf("order is nil")
	}
	if order.ID == uuid.Nil {
		order.ID = uuid.New()
	}

	err := withTransaction(os.db(ctx), func(tx *gorm.DB) error {
		// Insert the order WITHOUT auto-creating its associations. The Order
		// model carries an `Items` slice (order.Items) that GORM would
		// otherwise persist automatically here; we insert the items explicitly
		// below, so we must skip the association to avoid inserting them twice
		// (which caused a duplicate order_items_pkey violation).
		if err := tx.Omit("Items").Create(order).Error; err != nil {
			return fmt.Errorf("failed to create order: %w", err)
		}

		for i := range items {
			items[i].OrderID = order.ID
			if items[i].ID == uuid.Nil {
				items[i].ID = uuid.New()
			}
			if err := tx.Create(&items[i]).Error; err != nil {
				return fmt.Errorf("failed to create order items: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return os.GetByID(ctx, order.ID.String())
}

// GetByID returns an order with items preloaded (id must be a valid UUID string).
func (os *OrderStore) GetByID(ctx context.Context, id string) (*interfaces.Order, error) {
	id = strings.TrimSpace(id)
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, errs.ErrNoSuchEntity
	}
	o := new(interfaces.Order)
	err = os.checkoutRead(ctx).
		Preload("Items").
		Where("id = ?", uid).
		Take(o).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to get order: %w", err)
	}
	return o, nil
}

// GetByOrderNumber returns an order by its human-readable number
func (os *OrderStore) GetByOrderNumber(ctx context.Context, orderNumber string) (*interfaces.Order, error) {
	o := new(interfaces.Order)
	err := os.db(ctx).
		Preload("Items").
		Where("order_number = ?", orderNumber).
		Take(o).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.ErrNoSuchEntity
		}
		return nil, fmt.Errorf("failed to get order by number: %w", err)
	}
	return o, nil
}

// ListByUserID returns orders owned by the given user (strict user_id match).
func (os *OrderStore) ListByUserID(ctx context.Context, userID string, limit, offset int) ([]*interfaces.Order, int64, error) {
	if limit <= 0 {
		limit = 20
	}

	uid, err := uuid.Parse(strings.TrimSpace(userID))
	if err != nil {
		return nil, 0, fmt.Errorf("invalid user id: %w", err)
	}

	db := os.db(ctx).
		Model(&interfaces.Order{}).
		Where("user_id = ?", uid)

	var totalCount int64
	if err := db.Count(&totalCount).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count orders: %w", err)
	}

	var orders []*interfaces.Order
	if err := db.
		Preload("Items").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&orders).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list user orders: %w", err)
	}
	return orders, totalCount, nil
}

// List returns paginated, filtered orders (admin)
func (os *OrderStore) List(ctx context.Context, filters *api.ListOrdersFilters) ([]*interfaces.Order, int64, error) {
	if filters == nil {
		filters = &api.ListOrdersFilters{Limit: 50, Offset: 0}
	}
	if filters.Limit <= 0 {
		filters.Limit = 50
	}

	db := os.db(ctx).Model(&interfaces.Order{})

	if filters.Status != "" {
		db = db.Where("status = ?", filters.Status)
	}
	if filters.PaymentStatus != "" {
		db = db.Where("payment_status = ?", filters.PaymentStatus)
	}
	if filters.PaymentMethod != "" {
		db = db.Where("payment_method = ?", filters.PaymentMethod)
	}
	if filters.FulfillmentType != "" {
		db = db.Where("fulfillment_type = ?", filters.FulfillmentType)
	}
	if filters.UserID != "" {
		db = db.Where("user_id = ?", filters.UserID)
	}
	if filters.Phone != "" {
		like := "%" + filters.Phone + "%"
		db = db.Where("shipping_info->>'phone' ILIKE ?", like)
	}
	if filters.Search != "" {
		like := "%" + filters.Search + "%"
		db = db.Where(
			"order_number ILIKE ? OR shipping_info->>'firstName' ILIKE ? OR shipping_info->>'lastName' ILIKE ? OR shipping_info->>'phone' ILIKE ?",
			like, like, like, like,
		)
	}

	var totalCount int64
	if err := db.Count(&totalCount).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count orders: %w", err)
	}

	var orders []*interfaces.Order
	if err := db.
		Preload("Items").
		Order("created_at DESC").
		Limit(filters.Limit).
		Offset(filters.Offset).
		Find(&orders).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list orders: %w", err)
	}
	return orders, totalCount, nil
}

// UpdateStatus applies status / payment / tracking changes
func (os *OrderStore) UpdateStatus(ctx context.Context, id string, fields map[string]interface{}) (*interfaces.Order, error) {
	if id == "" {
		return nil, fmt.Errorf("order ID is required")
	}
	if len(fields) == 0 {
		return nil, errs.ErrEmptyUpdate
	}

	db := os.db(ctx)
	if err := db.Model(&interfaces.Order{}).Where("id = ?", id).Updates(fields).Error; err != nil {
		return nil, fmt.Errorf("failed to update order: %w", err)
	}

	return os.GetByID(ctx, id)
}
