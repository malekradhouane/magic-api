package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/malekradhouane/magic/internal/analyst"
	"gorm.io/gorm"
)

type AnalystStore struct{ db *gorm.DB }

func NewAnalystStore(db *gorm.DB) *AnalystStore { return &AnalystStore{db} }

// Revenue follows the dashboard's booked order total, including delivery.
const booked = "status <> 'cancelled' AND currency = 'TND'"
const unitsByProduct = `SELECT i.product_id, SUM(i.quantity) AS units FROM order_items i
 JOIN orders o ON o.id=i.order_id WHERE o.status <> 'cancelled' AND o.currency='TND'`

func (s *AnalystStore) Read(ctx context.Context, tool string, w analyst.Window) ([]analyst.Row, error) {
	var query string
	args := []any{w.From, w.Until}
	switch tool {
	case analyst.Sales:
		query = "SELECT 'Total des commandes' AS label, SUM(total_price)::text AS value FROM orders WHERE " + booked + " AND created_at >= ? AND created_at < ? HAVING COUNT(*) > 0"
	case analyst.Declines:
		args = []any{w.From, w.From.AddDate(0, -1, 0), w.Until}
		query = `WITH changes AS (SELECT i.product_id, SUM(CASE WHEN o.created_at < ? THEN i.line_total ELSE -i.line_total END) AS decline
		 FROM order_items i JOIN orders o ON o.id=i.order_id WHERE o.status<>'cancelled' AND o.currency='TND' AND o.created_at>=? AND o.created_at<? GROUP BY i.product_id)
		 SELECT p.id AS product_id,p.name AS label,decline::text AS value FROM changes JOIN products p ON p.id=product_id
		 WHERE decline>0 AND p.deleted_at IS NULL ORDER BY decline DESC,p.id LIMIT 10`
	case analyst.Compare:
		args = []any{w.From, w.From.AddDate(0, -1, 0), w.Until}
		query = `WITH periods AS (SELECT total_price, created_at < ? AS prior FROM orders WHERE ` + booked + `
		 AND created_at >= ? AND created_at < ?), sums AS (
		 SELECT SUM(total_price) FILTER (WHERE prior) AS previous,
		 COALESCE(SUM(total_price) FILTER (WHERE NOT prior),0) AS current,
		 COUNT(*) FILTER (WHERE prior) AS nprev, COUNT(*) FILTER (WHERE NOT prior) AS ncur FROM periods)
		 SELECT metric.label,metric.value,metric.unit FROM sums CROSS JOIN LATERAL (VALUES
		 (1,'Mois précédent',previous::text,'TND'), (2,'Mois sélectionné',current::text,'TND'),
		 (3,'Évolution du montant',ROUND(100*(current-previous)/NULLIF(previous,0),2)::text,'%'),
		 (4,'Mois précédent',nprev::text,'commandes'), (5,'Mois sélectionné',ncur::text,'commandes')
		 ) AS metric(position,label,value,unit) WHERE previous > 0 ORDER BY metric.position`
	case analyst.Orders:
		query = `SELECT COALESCE(NULLIF(trim(shipping_info->>'gouvernorat'),''),'Non renseigné') AS label, COUNT(*)::text AS value FROM orders WHERE ` + booked + ` AND created_at >= ? AND created_at < ? GROUP BY 1 ORDER BY COUNT(*) DESC, 1 LIMIT 10`
	case analyst.Top, analyst.Slow, analyst.Dead:
		query = `WITH sold AS (` + unitsByProduct + ` AND o.created_at >= ? AND o.created_at < ? GROUP BY i.product_id)
		 SELECT p.id AS product_id,p.name AS label,COALESCE(s.units,0)::text AS value FROM products p
		 LEFT JOIN sold s ON s.product_id=p.id WHERE p.deleted_at IS NULL`
		switch tool {
		case analyst.Top:
			query += " AND s.units > 0 ORDER BY s.units DESC,p.id LIMIT 10"
		case analyst.Slow:
			query += " AND p.is_active AND p.created_at <= ? ORDER BY COALESCE(s.units,0),p.id LIMIT 10"
			args = append(args, w.From)
		case analyst.Dead:
			query = `WITH sold AS (` + unitsByProduct + ` AND o.created_at >= ? AND o.created_at < ? GROUP BY i.product_id)
			 SELECT p.id AS product_id,p.name AS label,SUM(v.stock)::text AS value FROM products p
			 JOIN product_variants v ON v.product_id=p.id LEFT JOIN sold s ON s.product_id=p.id
			 WHERE p.deleted_at IS NULL AND p.is_active AND p.created_at <= ? AND s.units IS NULL
			 GROUP BY p.id,p.name HAVING SUM(v.stock)>0 ORDER BY SUM(v.stock) DESC,p.id LIMIT 10`
			args = append(args, w.From)
		}
	case analyst.Conversion:
		args = nil
		query = `WITH sold AS (` + unitsByProduct + ` GROUP BY i.product_id)
		 SELECT p.id AS product_id,p.name AS label,ROUND(100.0*COALESCE(s.units,0)/p.view_count,2)::text AS value
		 FROM products p LEFT JOIN sold s ON s.product_id=p.id WHERE p.deleted_at IS NULL AND p.is_active AND p.view_count >= 20
		 ORDER BY 100.0*COALESCE(s.units,0)/p.view_count,p.view_count DESC,p.id LIMIT 10`
	default:
		return nil, errors.New("unknown analyst tool")
	}
	var rows []analyst.Row
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Raw(query, args...).Scan(&rows).Error
	}, &sql.TxOptions{ReadOnly: true})
	return rows, err
}
