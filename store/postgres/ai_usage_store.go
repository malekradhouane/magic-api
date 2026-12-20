package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/malekradhouane/magic/pkg/interfaces"
	"gorm.io/gorm"
)

type AIUsageStore struct{ db *gorm.DB }

func NewAIUsageStore(db *gorm.DB) *AIUsageStore { return &AIUsageStore{db: db} }

// Reserve serializes quota admission across API replicas. Failed and pending
// calls count as attempts, including calls interrupted by a process crash.
func (s *AIUsageStore) Reserve(ctx context.Context, usage interfaces.AIUsage, dayStart, minuteStart time.Time, daily, perMinute int) (bool, error) {
	allowed := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", int64(78233102)).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&interfaces.AIUsage{}).Where("created_at >= ?", dayStart).Count(&count).Error; err != nil {
			return err
		}
		if count >= int64(daily) {
			return nil
		}
		if err := tx.Model(&interfaces.AIUsage{}).Where("actor_id = ? AND created_at >= ?", usage.ActorID, minuteStart).Count(&count).Error; err != nil {
			return err
		}
		if count >= int64(perMinute) {
			return nil
		}
		if err := tx.Create(&usage).Error; err != nil {
			return err
		}
		allowed = true
		return nil
	})
	return allowed, err
}

func (s *AIUsageStore) Finish(ctx context.Context, usage interfaces.AIUsage) error {
	result := s.db.WithContext(ctx).Model(&interfaces.AIUsage{}).Where("id = ? AND status = 'pending'", usage.ID).Updates(map[string]any{"status": usage.Status, "input_tokens": usage.InputTokens, "output_tokens": usage.OutputTokens, "thoughts_tokens": usage.ThoughtsTokens, "usage_known": usage.UsageKnown, "duration_ms": usage.DurationMS})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("AI usage reservation missing")
	}
	return nil
}

func (s *AIUsageStore) Summary(ctx context.Context, since time.Time) (interfaces.AIUsageSummary, error) {
	var result interfaces.AIUsageSummary
	err := s.db.WithContext(ctx).Model(&interfaces.AIUsage{}).Where("created_at >= ?", since).Select(usageMetrics).Scan(&result).Error
	return result, err
}

const usageMetrics = "COUNT(*) AS requests, COUNT(*) FILTER (WHERE status = 'succeeded') AS succeeded, COUNT(*) FILTER (WHERE status = 'failed') AS failed, COUNT(*) FILTER (WHERE usage_known) AS known_usage, COALESCE(SUM(input_tokens),0) AS input_tokens, COALESCE(SUM(output_tokens),0) AS output_tokens, COALESCE(SUM(thoughts_tokens),0) AS thoughts_tokens"

func (s *AIUsageStore) ByFlow(ctx context.Context, since time.Time) ([]interfaces.AIFlowUsage, error) {
	rows := []interfaces.AIFlowUsage{}
	err := s.db.WithContext(ctx).Model(&interfaces.AIUsage{}).Where("created_at >= ?", since).Select("flow, " + usageMetrics).Group("flow").Order("flow").Scan(&rows).Error
	return rows, err
}
