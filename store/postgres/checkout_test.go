package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/malekradhouane/magic/errs"
)

const couponTable = "(id text primary key, usage_count integer, usage_limit integer, updated_at timestamp)"

func TestCouponUsageRollsBackWithOrder(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.Exec("CREATE TABLE promo_codes "+couponTable).Error)
	require.NoError(t, db.Exec("INSERT INTO promo_codes (id, usage_count, usage_limit) VALUES ('coupon', 0, 1)").Error)
	client := &Client{session: &Session{db: db}}
	orders, coupons := OrderStore{client}, PromoStore{client}
	failed := errors.New("order failed")
	err = orders.InTransaction(context.Background(), func(tx context.Context) error {
		if err := coupons.IncrementUsage(tx, "coupon"); err != nil {
			return err
		}
		return failed
	})
	require.ErrorIs(t, err, failed)
	var count int
	require.NoError(t, db.Raw("SELECT usage_count FROM promo_codes").Scan(&count).Error)
	require.Zero(t, count)
}

func TestPostgresConcurrentLastCoupon(t *testing.T) {
	dsn := os.Getenv("MAGIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires a PostgreSQL test database")
	}
	db, err := gorm.Open(pg.Open(dsn))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	schema := "checkout_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	require.NoError(t, db.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() { require.NoError(t, db.Exec("DROP SCHEMA "+schema+" CASCADE").Error) })
	require.NoError(t, db.Exec("CREATE TABLE "+schema+".promo_codes "+couponTable).Error)
	require.NoError(t, db.Exec("INSERT INTO "+schema+".promo_codes (id, usage_count, usage_limit) VALUES ('coupon', 0, 1)").Error)
	client := &Client{session: &Session{db: db}}
	orders, coupons := OrderStore{client}, PromoStore{client}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- orders.InTransaction(ctx, func(tx context.Context) error {
				if err := client.db(tx).Exec("SET LOCAL search_path TO " + schema).Error; err != nil {
					return err
				}
				return coupons.IncrementUsage(tx, "coupon")
			})
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a == nil {
		a, b = b, a
	}
	require.ErrorIs(t, a, errs.ErrPromoUsageLimitReached)
	require.NoError(t, b)
	var count int
	require.NoError(t, db.Raw("SELECT usage_count FROM "+schema+".promo_codes").Scan(&count).Error)
	require.Equal(t, 1, count)
}
