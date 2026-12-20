package interfaces

import "time"

type AIUsage struct {
	ID             string `gorm:"primaryKey"`
	ActorID        string
	Flow           string
	Model          string
	Status         string
	InputTokens    int
	OutputTokens   int
	ThoughtsTokens int
	UsageKnown     bool
	DurationMS     int64
	CreatedAt      time.Time
}

func (AIUsage) TableName() string { return "ai_usage" }

type AIUsageSummary struct {
	Requests       int64 `json:"requests"`
	Succeeded      int64 `json:"succeeded"`
	Failed         int64 `json:"failed"`
	KnownUsage     int64 `json:"known_usage"`
	InputTokens    int64 `json:"input_tokens"`
	OutputTokens   int64 `json:"output_tokens"`
	ThoughtsTokens int64 `json:"thoughts_tokens"`
}

type AIFlowUsage struct {
	Flow string `json:"flow"`
	AIUsageSummary
}
