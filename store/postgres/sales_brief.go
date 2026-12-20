package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/malekradhouane/magic/internal/analyst"
	"gorm.io/gorm"
)

// SalesBrief reads all panels from one snapshot. Ranges are half-open in Tunis time.
func (s *AnalystStore) SalesBrief(ctx context.Context, prior, start, end time.Time) (analyst.SalesBrief, error) {
	b := analyst.SalesBrief{Start: start.Format(time.DateOnly), End: end.AddDate(0, 0, -1).Format(time.DateOnly), PreviousStart: prior.Format(time.DateOnly), PreviousEnd: start.AddDate(0, 0, -1).Format(time.DateOnly), Gains: []analyst.ProductMovement{}, Losses: []analyst.ProductMovement{}}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var totals struct {
			Current  analyst.SalesTotals `gorm:"embedded;embeddedPrefix:cur_"`
			Previous analyst.SalesTotals `gorm:"embedded;embeddedPrefix:prev_"`
			Volume   *float64
			Basket   *float64
		}
		err := tx.Raw(`WITH orders_in_scope AS (
			SELECT total_price, created_at >= ? AS recent FROM orders WHERE `+booked+`
			AND created_at >= ? AND created_at < ?
		), totals AS (
			SELECT COALESCE(SUM(total_price) FILTER (WHERE recent),0) AS cur_revenue,
			       COALESCE(SUM(total_price) FILTER (WHERE NOT recent),0) AS prev_revenue,
			       COUNT(*) FILTER (WHERE recent) AS cur_orders, COUNT(*) FILTER (WHERE NOT recent) AS prev_orders
			FROM orders_in_scope
		), effects AS (
			SELECT totals.*, CASE WHEN cur_orders>0 THEN ROUND((cur_orders-prev_orders)*prev_revenue/NULLIF(prev_orders,0),2) END AS volume
			FROM totals
		)
		SELECT effects.*, ROUND(cur_revenue/NULLIF(cur_orders,0),2) AS cur_basket,
		       ROUND(prev_revenue/NULLIF(prev_orders,0),2) AS prev_basket, cur_revenue-prev_revenue-volume AS basket
		FROM effects`, start, prior, end).Scan(&totals).Error
		if err != nil {
			return err
		}
		b.Current, b.Previous = totals.Current, totals.Previous
		if totals.Volume != nil && totals.Basket != nil {
			b.Bridge = &analyst.SalesBridge{Volume: *totals.Volume, Basket: *totals.Basket}
		}
		err = tx.Raw(`WITH daily AS (SELECT (created_at AT TIME ZONE 'Africa/Tunis')::date AS d,
 SUM(total_price) AS revenue, COUNT(*) AS orders FROM orders WHERE `+booked+` AND created_at>=? AND created_at<? GROUP BY 1)
 SELECT to_char(dates.d,'YYYY-MM-DD') AS day,COALESCE(revenue,0) AS revenue,COALESCE(orders,0) AS orders
 FROM generate_series(?::text::date::timestamp,?::text::date::timestamp,interval '1 day') AS dates(d)
 LEFT JOIN daily ON dates.d=daily.d ORDER BY dates.d`, start, end, b.Start, b.End).Scan(&b.Timeline).Error
		if err != nil {
			return err
		}
		var moves []analyst.ProductMovement
		err = tx.Raw(`WITH items AS (SELECT i.product_id,i.line_total,i.quantity,o.created_at>=? AS recent
 FROM order_items i JOIN orders o ON o.id=i.order_id WHERE o.status<>'cancelled' AND o.currency='TND' AND o.created_at>=? AND o.created_at<?),
 sales AS (SELECT product_id,COALESCE(SUM(line_total) FILTER (WHERE recent),0) AS current,
 COALESCE(SUM(line_total) FILTER (WHERE NOT recent),0) AS previous,
 COALESCE(SUM(quantity) FILTER (WHERE recent),0) AS units,COALESCE(SUM(quantity) FILTER (WHERE NOT recent),0) AS previous_units
 FROM items GROUP BY product_id), ranked AS (SELECT s.*,p.name,current-previous AS change,
 row_number() OVER (PARTITION BY current>previous ORDER BY ABS(current-previous) DESC,p.id) AS position
 FROM sales s JOIN products p ON s.product_id=p.id WHERE current<>previous AND p.deleted_at IS NULL)
 SELECT r.*,(SELECT SUM(v.stock) FROM product_variants v WHERE v.product_id=r.product_id) AS stock
 FROM ranked r WHERE position<=5 ORDER BY position,product_id`, start, prior, end).Scan(&moves).Error
		if err != nil {
			return err
		}
		for _, m := range moves {
			if m.Change > 0 {
				b.Gains = append(b.Gains, m)
			} else {
				b.Losses = append(b.Losses, m)
			}
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	return b, err
}
