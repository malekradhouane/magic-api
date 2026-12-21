package postgres

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/malekradhouane/magic/pkg/interfaces"
)

func TestUpsertImagesKeepsOnlyPublishedVariants(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.Exec(`CREATE TABLE product_images (
 id text primary key, created_at timestamp, product_id text, url text, alt text,
 position integer, is_primary boolean, color text, webp_prefix text)`).Error)
	id := uuid.NewString()
	require.NoError(t, db.Exec("INSERT INTO product_images (product_id,url,webp_prefix) VALUES (?, 'original', 'variants/v1/known/')", id).Error)
	store := ProductStore{&Client{session: &Session{db: db}}}
	err = store.UpsertImages(t.Context(), id, []interfaces.ProductImage{
		{URL: "new", WebPPrefix: "untrusted"},
		{URL: "original", Position: 1, Alt: "updated"},
	})
	require.NoError(t, err)
	var rows []interfaces.ProductImage
	require.NoError(t, db.Order("position").Find(&rows).Error)
	require.Len(t, rows, 2)
	require.Empty(t, rows[0].WebPPrefix)
	require.Equal(t, "variants/v1/known/", rows[1].WebPPrefix)
	require.Equal(t, "updated", rows[1].Alt)
}
