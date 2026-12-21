ALTER TABLE product_images
    ADD COLUMN webp_prefix text,
    ADD COLUMN webp_retry_at timestamptz;
CREATE INDEX product_images_pending_webp ON product_images (created_at DESC)
    WHERE webp_prefix IS NULL;
