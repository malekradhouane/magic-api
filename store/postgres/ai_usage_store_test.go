package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUsageBreakdownIncludesPendingAndUnknown(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, db.AutoMigrate(&interfaces.AIUsage{}))
	now := time.Now().UTC()
	for _, row := range []interfaces.AIUsage{
		{ID: "a", Flow: "marketingDraft", Status: "succeeded", UsageKnown: true, InputTokens: 12, OutputTokens: 2, CreatedAt: now},
		{ID: "b", Flow: "marketingDraft", Status: "failed", CreatedAt: now},
		{ID: "c", Flow: "marketingDraft", Status: "pending", CreatedAt: now},
		{ID: "d", Flow: "businessAnalyst", Status: "succeeded", UsageKnown: true, CreatedAt: now},
		{ID: "older", Flow: "productPhoto", Status: "failed", CreatedAt: now.AddDate(0, -2, 0)},
	} {
		require.NoError(t, db.Create(&row).Error)
	}
	flows, err := NewAIUsageStore(db).ByFlow(context.Background(), now.Add(-time.Hour))
	require.NoError(t, err)
	require.Len(t, flows, 2)
	require.Equal(t, "businessAnalyst", flows[0].Flow)
	require.Equal(t, "marketingDraft", flows[1].Flow)
	require.Equal(t, interfaces.AIUsageSummary{Requests: 3, Succeeded: 1, Failed: 1, KnownUsage: 1, InputTokens: 12, OutputTokens: 2}, flows[1].AIUsageSummary)
}
