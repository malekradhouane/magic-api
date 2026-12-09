package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/malekradhouane/magic/internal/analyst"
	"github.com/stretchr/testify/require"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// The CI PostgreSQL service runs this test on each push. Temporary tables
// shadow production relations on a single connection for fixture isolation.
func TestPostgresAnalystReports(t *testing.T) {
	dsn := os.Getenv("MAGIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires MAGIC_TEST_POSTGRES_DSN")
	}
	db, err := gorm.Open(pg.Open(dsn))
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	const sold = "00000000-0000-4000-8000-000000000001"
	const idle = "00000000-0000-4000-8000-000000000002"
	err = db.Connection(func(conn *gorm.DB) error {
		for _, statement := range []string{
			"CREATE TEMP TABLE products (id uuid primary key,name text,is_active bool,deleted_at timestamptz,created_at timestamptz,view_count int)",
			"CREATE TEMP TABLE orders (id int,status text,currency text,created_at timestamptz,total_price numeric(10,2),shipping_info jsonb)",
			"CREATE TEMP TABLE order_items (order_id int,product_id uuid,quantity int,line_total numeric(10,2))",
			"CREATE TEMP TABLE product_variants(product_id uuid,stock int)",
			`INSERT INTO products VALUES ('` + sold + `','Robe',true,null,'2023-01-01',100),('` + idle + `','Manteau',true,null,'2023-01-01',25)`,
			`INSERT INTO orders VALUES (1,'confirmed','TND','2024-02-15T12:00Z',100,'{}'),(2,'delivered','TND','2024-02-29T23:00Z',75,'{"gouvernorat":"Tunis"}'),(3,'cancelled','TND','2024-03-15',999,'{}'),(4,'pending','EUR','2024-03-15',500,'{}'),(5,'pending','TND','2024-03-31T23:00Z',40,'{}')`,
			`INSERT INTO order_items VALUES (2,'` + sold + `',5,75),(3,'` + idle + `',1,999),(1,'` + idle + `',1,100)`,
			`INSERT INTO product_variants VALUES ('` + idle + `',3),('` + idle + `',4)`,
		} {
			if err := conn.Exec(statement).Error; err != nil {
				return err
			}
		}
		loc, err := time.LoadLocation("Africa/Tunis")
		require.NoError(t, err)
		from := time.Date(2024, 3, 1, 0, 0, 0, 0, loc)
		w := analyst.Window{From: from, Until: from.AddDate(0, 1, 0)}
		store := NewAnalystStore(conn)
		for _, tc := range []struct {
			tool, label, value, id string
			n                      int
		}{
			{analyst.Sales, "Total des commandes", "75.00", "", 1},
			{analyst.Compare, "Mois précédent", "100.00", "", 5},
			{analyst.Top, "Robe", "5", sold, 1},
			{analyst.Slow, "Manteau", "0", idle, 2},
			{analyst.Declines, "Manteau", "100.00", idle, 1},
			{analyst.Dead, "Manteau", "7", idle, 1},
			{analyst.Conversion, "Manteau", "4.00", idle, 2},
			{analyst.Orders, "Tunis", "1", "", 1},
		} {
			rows, err := store.Read(context.Background(), tc.tool, w)
			require.NoError(t, err, tc.tool)
			require.Len(t, rows, tc.n, tc.tool)
			require.Equal(t, tc.label, rows[0].Label)
			require.Equal(t, tc.value, rows[0].Value)
			require.Equal(t, tc.id, rows[0].ProductID)
			if tc.tool == analyst.Compare {
				require.Equal(t, "-25.00", rows[2].Value)
			}
		}
		brief, err := store.SalesBrief(context.Background(), from.AddDate(0, 0, -30), from, from.AddDate(0, 0, 30))
		require.NoError(t, err)
		require.Equal(t, 75.0, brief.Current.Revenue)
		require.Equal(t, 100.0, brief.Previous.Revenue)
		require.Equal(t, 75.0, *brief.Current.Basket)
		require.Equal(t, &analyst.SalesBridge{Volume: 0, Basket: -25}, brief.Bridge)
		require.Len(t, brief.Timeline, 30)
		require.Equal(t, 75.0, brief.Timeline[0].Revenue)
		require.Equal(t, 0.0, brief.Timeline[1].Revenue)
		require.Len(t, brief.Gains, 1)
		require.Equal(t, sold, brief.Gains[0].ProductID)
		require.Nil(t, brief.Gains[0].Stock)
		require.Len(t, brief.Losses, 1)
		require.Equal(t, -100.0, brief.Losses[0].Change)
		require.Equal(t, int64(7), *brief.Losses[0].Stock)
		require.NoError(t, conn.Exec(`INSERT INTO orders VALUES (6,'delivered','TND','2024-03-20T12:00Z',50,'{}')`).Error)
		brief, err = store.SalesBrief(context.Background(), from.AddDate(0, 0, -30), from, from.AddDate(0, 0, 30))
		require.NoError(t, err)
		require.Equal(t, &analyst.SalesBridge{Volume: 100, Basket: -75}, brief.Bridge)
		emptyEnd := from.AddDate(-1, 0, 0)
		empty, err := store.SalesBrief(context.Background(), emptyEnd.AddDate(0, 0, -14), emptyEnd.AddDate(0, 0, -7), emptyEnd)
		require.NoError(t, err)
		require.Len(t, empty.Timeline, 7)
		require.Empty(t, empty.Gains)
		require.Nil(t, empty.Current.Basket)
		require.Nil(t, empty.Bridge)

		_, err = store.Read(context.Background(), "DELETE", w)
		require.Error(t, err)
		rows, err := store.Read(context.Background(), analyst.Compare, analyst.Window{From: from.AddDate(-1, 0, 0), Until: w.Until.AddDate(-1, 0, 0)})
		require.NoError(t, err)
		require.Empty(t, rows)
		return nil
	})
	require.NoError(t, err)
}
