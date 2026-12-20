package postgres

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/malekradhouane/magic/api"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/service"
)

func migratedTestClient(t *testing.T) *Client {
	t.Helper()
	dsn := os.Getenv("MAGIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires the migrated CI PostgreSQL database")
	}
	db, err := gorm.Open(pg.Open(dsn))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return &Client{session: &Session{db: db}}
}

func TestPostgresOrderReservationAndConcurrentCancellation(t *testing.T) {
	client := migratedTestClient(t)
	db := client.session.GetDB()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pid := uuid.New()
	require.NoError(t, db.Exec("INSERT INTO products (id, slug, name, price) VALUES (?, ?, ?, 50)", pid, pid.String(), "CI product").Error)
	t.Cleanup(func() {
		require.NoError(t, db.Exec("DELETE FROM orders WHERE id IN (SELECT order_id FROM order_items WHERE product_id = ?)", pid).Error)
		require.NoError(t, db.Exec("DELETE FROM products WHERE id = ?", pid).Error)
	})
	require.NoError(t, db.Exec("INSERT INTO product_variants (product_id, size, color, stock) VALUES (?, 'M', 'Noir', 1)", pid).Error)
	orders, products := &OrderStore{client}, &ProductStore{client}
	svc := service.NewOrderService(orders, products, nil, nil, nil, nil, nil, "", "", "", nil)
	type outcome struct {
		order *interfaces.Order
		err   error
	}
	results := make(chan outcome, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			order, err := svc.Create(ctx, &api.CreateOrderRequest{CheckoutKey: uuid.NewString(),
				Items:        []api.CreateOrderItemRequest{{ProductID: pid.String(), Size: "M", Color: "Noir", Quantity: 1}},
				ShippingInfo: interfaces.ShippingInfo{Gouvernorat: "Tunis", Address: "Rue", Phone: "+21622334455"},
			}, "")
			results <- outcome{order, err}
		}()
	}
	wg.Wait()
	close(results)
	var winner *interfaces.Order
	failures := 0
	for result := range results {
		if result.err != nil {
			failures++
		} else {
			winner = result.order
		}
	}
	require.Equal(t, 1, failures)
	require.NotNil(t, winner)
	var stock int
	require.NoError(t, db.Raw("SELECT stock FROM product_variants WHERE product_id = ?", pid).Scan(&stock).Error)
	require.Zero(t, stock)
	// A repeated cancellation must never return the same stock twice.
	cancelResults := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status := interfaces.OrderStatusCancelled
			_, err := svc.UpdateStatus(ctx, winner.ID.String(), &api.UpdateOrderStatusRequest{Status: &status})
			cancelResults <- err
		}()
	}
	wg.Wait()
	close(cancelResults)
	for err := range cancelResults {
		require.NoError(t, err)
	}
	require.NoError(t, db.Raw("SELECT stock FROM product_variants WHERE product_id = ?", pid).Scan(&stock).Error)
	require.Equal(t, 1, stock)
	overdue, err := svc.Create(ctx, &api.CreateOrderRequest{
		Items:        []api.CreateOrderItemRequest{{ProductID: pid.String(), Size: "M", Color: "Noir", Quantity: 1}},
		ShippingInfo: interfaces.ShippingInfo{Gouvernorat: "Tunis", Address: "Rue", Phone: "+21622334455"},
	}, "")
	require.NoError(t, err)
	now := time.Now().UTC()
	require.NoError(t, db.Model(&interfaces.Order{}).Where("id = ?", overdue.ID).Update("created_at", now.AddDate(0, 0, -(service.DefaultPendingExpirationDays + 1))).Error)
	require.NoError(t, svc.ExpirePendingOrders(ctx, now))
	require.NoError(t, svc.ExpirePendingOrders(ctx, now))
	expired, err := orders.GetByID(ctx, overdue.ID.String())
	require.NoError(t, err)
	require.Equal(t, interfaces.OrderStatusCancelled, expired.Status)
	require.NoError(t, db.Raw("SELECT stock FROM product_variants WHERE product_id = ?", pid).Scan(&stock).Error)
	require.Equal(t, 1, stock)
}

func TestPostgresValidationTokenLifecycle(t *testing.T) {
	client := migratedTestClient(t)
	db := client.session.GetDB()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	id := uuid.New()
	require.NoError(t, db.Exec("INSERT INTO users (id, username, email, role) VALUES (?, ?, ?, 'user')", id, id.String(), id.String()+"@example.test").Error)
	t.Cleanup(func() { require.NoError(t, db.Exec("DELETE FROM users WHERE id = ?", id).Error) })
	users := &UserStore{client}
	before, err := users.Get(ctx, id.String())
	require.NoError(t, err)
	results := make(chan error, 2)
	for range 2 {
		go func() {
			results <- users.CreateValidationToken(ctx, &interfaces.ValidationToken{UserID: id, Token: uuid.NewString(), TokenType: "password_reset", ExpiredAt: time.Now().Add(time.Hour)})
		}()
	}
	for range 2 {
		require.NoError(t, <-results)
	}
	var tokens []interfaces.ValidationToken
	require.NoError(t, db.Where("user_id = ?", id).Find(&tokens).Error)
	require.Len(t, tokens, 1)
	for range 2 {
		go func() {
			results <- users.ConsumeValidationToken(ctx, tokens[0].Token, "password_reset", map[string]interface{}{"password_hash": "test-hash"})
		}()
	}
	successes := 0
	for range 2 {
		if err := <-results; err == nil {
			successes++
		}
	}
	require.Equal(t, 1, successes)
	after, err := users.Get(ctx, id.String())
	require.NoError(t, err)
	require.NotEqual(t, before.SessionVersion, after.SessionVersion)
}
