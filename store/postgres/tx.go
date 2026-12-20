package postgres

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func withTransaction(db *gorm.DB, fn func(*gorm.DB) error) error {
	return db.Transaction(fn)
}

type checkoutTransactionKey struct{}

func (c *Client) db(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(checkoutTransactionKey{}).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	}
	return c.session.GetDB().WithContext(ctx)
}

// Serialize checkout decisions on the order, product or promo being changed.
func (c *Client) checkoutRead(ctx context.Context) *gorm.DB {
	db := c.db(ctx)
	if ctx.Value(checkoutTransactionKey{}) != nil {
		return db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return db
}

func (os *OrderStore) InTransaction(ctx context.Context, fn func(context.Context) error) error {
	return os.db(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, checkoutTransactionKey{}, tx))
	})
}
