-- Physical boutiques, store pickup reservations, and payment settings.

CREATE TABLE IF NOT EXISTS stores (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    code         VARCHAR(10)  NOT NULL UNIQUE,
    name         VARCHAR(150) NOT NULL,
    city         VARCHAR(100) NOT NULL,
    area         VARCHAR(150),
    address      VARCHAR(255) NOT NULL,
    gouvernorat  VARCHAR(100) NOT NULL,
    phone        VARCHAR(30),
    email        VARCHAR(150),
    hours        TEXT,
    latitude     DOUBLE PRECISION NOT NULL,
    longitude    DOUBLE PRECISION NOT NULL,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    position     INT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_stores_active_position ON stores (is_active, position, name);

INSERT INTO stores (code, name, city, area, address, gouvernorat, phone, email, hours, latitude, longitude, is_active, position)
VALUES
    ('01', 'MAGIC Nabeul — Habib Bourguiba', 'Nabeul', 'Nabeul', 'Rue Habib Bourguiba', 'Nabeul', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 36.451290, 10.735590, TRUE, 1),
    ('02', 'MAGIC Nabeul — Abdesslam Dimassi', 'Nabeul', 'Nabeul', 'Rue Abdesslam Dimassi', 'Nabeul', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 36.453500, 10.733800, TRUE, 2),
    ('03', 'MAGIC Nabeul — Hedi Chaker', 'Nabeul', 'Nabeul', 'Rue Hedi Chaker', 'Nabeul', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 36.449800, 10.737200, TRUE, 3),
    ('04', 'MAGIC Sousse — Sahloul', 'Sousse', 'Sahloul, Sousse', 'Rue Yasser Arafet', 'Sousse', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 35.847360, 10.579640, TRUE, 4),
    ('05', 'MAGIC Sfax — Mall of Sfax', 'Sfax', 'Sfax', 'Mall Of Sfax', 'Sfax', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 34.841380, 10.762300, TRUE, 5),
    ('06', 'MAGIC Soukra — Complexe Karam', 'Soukra', 'Complexe Karam, Soukra', 'Rue Uma', 'Ariana', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 36.874980, 10.245430, TRUE, 6),
    ('07', 'MAGIC Bizerte', 'Bizerte', 'Bizerte', 'Rue 38 Mocef Bey', 'Bizerte', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 37.270170, 9.875060, TRUE, 7),
    ('08', 'MAGIC Menzel Temime', 'Manzel Tmim', 'Manzel Tmim', 'Rue Habib Bourguiba', 'Nabeul', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 36.780710, 10.993910, TRUE, 8),
    ('09', 'MAGIC Béja', 'Beja', 'Beja', 'Rue Caid Jawher', 'Béja', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 36.723680, 9.185380, TRUE, 9),
    ('10', 'MAGIC Le Kef', 'Le Kef', 'Le Kef', 'Rue Monji Slim', 'Kef', '+216 95 579 684', 'contact@magic.tn', 'Lun–Sam 9h00–19h00', 36.174240, 8.704860, TRUE, 10)
ON CONFLICT (code) DO NOTHING;

ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS fulfillment_type VARCHAR(20) NOT NULL DEFAULT 'delivery',
    ADD COLUMN IF NOT EXISTS store_id UUID REFERENCES stores(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS store_snapshot JSONB;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_fulfillment_type_check;
ALTER TABLE orders
    ADD CONSTRAINT orders_fulfillment_type_check
    CHECK (fulfillment_type IN ('delivery', 'pickup'));

CREATE INDEX IF NOT EXISTS idx_orders_fulfillment_type ON orders (fulfillment_type);
CREATE INDEX IF NOT EXISTS idx_orders_store_id ON orders (store_id);

INSERT INTO settings (key, value) VALUES
    ('payments', '{
        "online_enabled": false,
        "online_provider": "",
        "cash_on_delivery_enabled": true,
        "pay_in_store_enabled": true
    }'::jsonb)
ON CONFLICT (key) DO NOTHING;

UPDATE settings
SET value = jsonb_set(COALESCE(value, '{}'::jsonb), '{online_provider}', '""'::jsonb, true)
WHERE key = 'payments';
