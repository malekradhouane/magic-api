DROP INDEX product_images_pending_webp;
ALTER TABLE product_images DROP COLUMN webp_retry_at, DROP COLUMN webp_prefix;
