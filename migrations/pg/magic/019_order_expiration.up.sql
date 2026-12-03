INSERT INTO settings (key, value)
VALUES ('orders', '{"pending_expiration_days": 15}')
ON CONFLICT (key) DO NOTHING;

CREATE INDEX orders_pending_expiration_idx ON orders (created_at, id)
WHERE status = 'pending';

-- Retain the newest link of each type, then enforce one link per account.
DELETE FROM validation_tokens older
USING validation_tokens newer
WHERE older.user_id = newer.user_id
  AND older.token_type = newer.token_type
  AND (older.created_at, older.token) < (newer.created_at, newer.token);

CREATE UNIQUE INDEX validation_tokens_one_per_type
ON validation_tokens (user_id, token_type);
