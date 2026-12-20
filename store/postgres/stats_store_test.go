package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Orders between midnight and 01:00 in Tunis fall on the previous UTC day.
// The dashboard window is civil Tunis time, so the chart must use the same day.
func TestRevenueByDayUsesTunisCivilDates(t *testing.T) {
	dsn := os.Getenv("MAGIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires MAGIC_TEST_POSTGRES_DSN")
	}
	db, err := gorm.Open(pg.Open(dsn))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	err = db.Connection(func(conn *gorm.DB) error {
		if err := conn.Exec("SET TIME ZONE 'UTC'").Error; err != nil {
			return err
		}
		if err := conn.Exec("CREATE TEMP TABLE orders (status text, created_at timestamptz, total_price numeric)").Error; err != nil {
			return err
		}
		// 00:30 Africa/Tunis on 13 Dec is 23:30 UTC on 12 Dec.
		if err := conn.Exec("INSERT INTO orders VALUES ('confirmed', '2026-12-12 23:30:00+00', 40), ('cancelled', '2026-12-12 23:45:00+00', 99)").Error; err != nil {
			return err
		}
		store := &StatsStore{Client: &Client{session: &Session{db: conn}}}
		loc, err := time.LoadLocation("Africa/Tunis")
		if err != nil {
			loc = time.FixedZone("Africa/Tunis", 3600)
		}
		start := time.Date(2026, 12, 13, 0, 0, 0, 0, loc)
		rows, err := store.RevenueByDay(context.Background(), start, start.AddDate(0, 0, 1))
		if err != nil {
			return err
		}
		require.Len(t, rows, 1)
		require.Equal(t, "2026-12-13", rows[0].Day)
		require.Equal(t, 40.0, rows[0].Revenue)
		require.Equal(t, int64(1), rows[0].Orders)
		return nil
	})
	require.NoError(t, err)
}
