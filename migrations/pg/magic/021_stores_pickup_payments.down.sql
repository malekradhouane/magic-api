DELETE FROM settings WHERE key = 'payments';

DROP INDEX IF EXISTS idx_orders_store_id;
DROP INDEX IF EXISTS idx_orders_fulfillment_type;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_fulfillment_type_check;
ALTER TABLE orders
    DROP COLUMN IF EXISTS store_snapshot,
    DROP COLUMN IF EXISTS store_id,
    DROP COLUMN IF EXISTS fulfillment_type;

DROP INDEX IF EXISTS idx_stores_active_position;
DROP TABLE IF EXISTS stores;
