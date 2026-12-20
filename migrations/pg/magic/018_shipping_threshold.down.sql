UPDATE settings
SET value = jsonb_set(value, '{free_shipping_threshold}', '0'),
    updated_at = NOW()
WHERE key = 'shipping'
  AND (value->>'free_shipping_threshold')::numeric = 150
  AND (value->>'default_shipping_cost')::numeric = 8;
