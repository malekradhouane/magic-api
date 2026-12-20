package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/sirupsen/logrus"
)

var ErrAIDisabled = errors.New("AI disabled")
var ErrAIQuota = errors.New("AI quota exceeded")
var ErrAIControl = errors.New("AI controls unavailable")

type AISettings struct {
	Enabled           bool `json:"enabled"`
	RequestsPerDay    int  `json:"requests_per_day"`
	RequestsPerMinute int  `json:"requests_per_minute"`
}

func ParseAISettings(value interfaces.SettingsValue) (AISettings, error) {
	config := AISettings{Enabled: true, RequestsPerDay: 200, RequestsPerMinute: 5}
	if raw, ok := value["enabled"]; ok {
		v, valid := raw.(bool)
		if !valid {
			return config, fmt.Errorf("%w: enabled must be boolean", ErrInvalidSetting)
		}
		config.Enabled = v
	}
	for _, field := range []struct {
		key    string
		max    int
		target *int
	}{{"requests_per_day", 10000, &config.RequestsPerDay}, {"requests_per_minute", 60, &config.RequestsPerMinute}} {
		if raw, ok := value[field.key]; ok {
			n, valid := settingFloat(raw)
			if !valid || math.IsNaN(n) || n < 1 || n > float64(field.max) || math.Trunc(n) != n {
				return config, fmt.Errorf("%w: invalid %s", ErrInvalidSetting, field.key)
			}
			*field.target = int(n)
		}
	}
	return config, nil
}

type aiUsageStore interface {
	Reserve(context.Context, interfaces.AIUsage, time.Time, time.Time, int, int) (bool, error)
	Finish(context.Context, interfaces.AIUsage) error
	Summary(context.Context, time.Time) (interfaces.AIUsageSummary, error)
	ByFlow(context.Context, time.Time) ([]interfaces.AIFlowUsage, error)
}

type aiSettingsReader interface {
	GetByKey(context.Context, string) (*interfaces.Setting, error)
}

type AIControl struct {
	settings aiSettingsReader
	usage    aiUsageStore
	model    string
	now      func() time.Time
}

func NewAIControl(settings aiSettingsReader, usage aiUsageStore, model string) *AIControl {
	return &AIControl{settings: settings, usage: usage, model: model, now: time.Now}
}

func (c *AIControl) Config(ctx context.Context) (AISettings, error) {
	setting, err := c.settings.GetByKey(ctx, "ai")
	if errors.Is(err, errs.ErrNoSuchEntity) {
		return ParseAISettings(nil)
	}
	if err != nil || setting == nil {
		return AISettings{}, ErrAIControl
	}
	return ParseAISettings(setting.Value)
}

func (c *AIControl) Summary(ctx context.Context) (map[string]any, error) {
	config, err := c.Config(ctx)
	if err != nil {
		return nil, err
	}
	now := c.now().UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	today, err := c.usage.Summary(ctx, day)
	if err != nil {
		return nil, ErrAIControl
	}
	flows, err := c.usage.ByFlow(ctx, month)
	if err != nil {
		return nil, ErrAIControl
	}
	var monthly interfaces.AIUsageSummary
	for _, f := range flows {
		monthly.Requests += f.Requests
		monthly.Succeeded += f.Succeeded
		monthly.Failed += f.Failed
		monthly.KnownUsage += f.KnownUsage
		monthly.InputTokens += f.InputTokens
		monthly.OutputTokens += f.OutputTokens
		monthly.ThoughtsTokens += f.ThoughtsTokens
	}
	return map[string]any{"config": config, "today": today, "month": monthly, "flows": flows, "model": c.model}, nil
}

type aiActorKey struct{}
type aiUsageKey struct{}
type aiUsageCapture struct {
	mu                      sync.Mutex
	input, output, thoughts int
	called                  bool
	workflow                aiWorkflow
	known                   bool
}

func WithAIActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, aiActorKey{}, actor)
}

func captureAIUsage(ctx context.Context, usage tokenUsage) {
	tracker, ok := ctx.Value(aiUsageKey{}).(*aiUsageCapture)
	if !ok || usage.Input < 0 || usage.Output < 0 || usage.Thoughts < 0 || (usage.Input == 0 && usage.Output == 0 && usage.Thoughts == 0) {
		return
	}
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	tracker.input += usage.Input
	tracker.output += usage.Output
	tracker.thoughts += usage.Thoughts
	tracker.known = true
}

func (c *AIControl) begin(ctx context.Context, flow string) (context.Context, func(error) error, error) {
	actor, _ := ctx.Value(aiActorKey{}).(string)
	if actor == "" {
		return ctx, nil, ErrAIControl
	}
	config, err := c.Config(ctx)
	if err != nil {
		return ctx, nil, ErrAIControl
	}
	if !config.Enabled {
		return ctx, nil, ErrAIDisabled
	}
	now := c.now().UTC()
	usage := interfaces.AIUsage{ID: uuid.NewString(), ActorID: actor, Flow: flow, Model: c.model, Status: "pending", CreatedAt: now}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	allowed, err := c.usage.Reserve(ctx, usage, day, now.Add(-time.Minute), config.RequestsPerDay, config.RequestsPerMinute)
	if err != nil {
		return ctx, nil, ErrAIControl
	}
	if !allowed {
		return ctx, nil, ErrAIQuota
	}
	tracker := &aiUsageCapture{}
	finish := func(err error) error {
		usage.Status = "succeeded"
		if err != nil {
			usage.Status = "failed"
		}
		tracker.mu.Lock()
		usage.InputTokens, usage.OutputTokens, usage.ThoughtsTokens, usage.UsageKnown = tracker.input, tracker.output, tracker.thoughts, tracker.known || !tracker.called
		tracker.mu.Unlock()
		usage.DurationMS = c.now().Sub(now).Milliseconds()
		persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if err := c.usage.Finish(persist, usage); err != nil {
			logrus.WithError(err).Error("AI usage recording failed")
			return ErrAIControl
		}
		return nil
	}
	return context.WithValue(ctx, aiUsageKey{}, tracker), finish, nil
}
