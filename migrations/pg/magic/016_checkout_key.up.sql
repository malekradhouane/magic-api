ALTER TABLE orders ADD COLUMN checkout_key UUID UNIQUE, ADD COLUMN checkout_fingerprint TEXT;
