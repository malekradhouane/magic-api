package main

import (
	"context"
	"os"
	"time"

	"github.com/malekradhouane/magic/pkg/storage/r2"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// Claim one row at a time across replicas. A failed or interrupted job
// becomes eligible again without keeping a transaction open during I/O.
const claimPhoto = `UPDATE product_images SET webp_retry_at=now()+interval '6 hours'
WHERE id = (SELECT id FROM product_images
 WHERE webp_prefix IS NULL AND (webp_retry_at IS NULL OR webp_retry_at <= now())
 ORDER BY created_at DESC, position ASC LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING id, url`

func runPhotos(ctx context.Context, db *gorm.DB, bucket *r2.Client) {
	script := os.Getenv("PRODUCT_IMAGE_SCRIPT")
	if script == "" || bucket == nil {
		return
	}
	if !db.WithContext(ctx).Migrator().HasColumn("product_images", "webp_prefix") {
		logrus.Warn("Product images require migration 022, using originals")
		return
	}
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		var row struct{ ID, URL string }
		result := db.WithContext(ctx).Raw(claimPhoto).Scan(&row)
		if result.Error != nil || row.ID == "" {
			timer.Reset(30 * time.Second)
			continue
		}
		job, cancel := context.WithTimeout(ctx, 90*time.Second)
		prefix, err := bucket.GenerateVariants(job, row.URL, script)
		if err == nil {
			// Empty prefix marks external URLs as original-only.
			err = db.WithContext(job).Exec("UPDATE product_images SET webp_prefix=?, webp_retry_at=NULL WHERE url=? AND webp_prefix IS NULL", prefix, row.URL).Error
		}
		cancel()
		if err != nil {
			logrus.WithField("image_id", row.ID).WithError(err).Warn("Image optimization deferred")
		}
		timer.Reset(time.Second)
	}
}
