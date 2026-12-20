-- The storefront advertised free shipping from 150 TND while the seed stored 0,
-- which disables the threshold and charges delivery on every order.
UPDATE settings
SET value = jsonb_set(value, '{free_shipping_threshold}', '150'),
    updated_at = NOW()
WHERE key = 'shipping'
  AND (value->>'free_shipping_threshold')::numeric = 0
  AND (value->>'default_shipping_cost')::numeric = 8;
