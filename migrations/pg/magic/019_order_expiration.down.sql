DROP INDEX IF EXISTS validation_tokens_one_per_type;
DROP INDEX IF EXISTS orders_pending_expiration_idx;
DELETE FROM settings WHERE key = 'orders';
