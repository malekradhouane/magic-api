package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"net/http"

	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/stretchr/testify/require"
)

type testAISettings struct {
	value interfaces.SettingsValue
	err   error
}

func (s testAISettings) GetByKey(context.Context, string) (*interfaces.Setting, error) {
	return &interfaces.Setting{Value: s.value}, s.err
}

type testAIUsage struct {
	mu   sync.Mutex
	rows map[string]interfaces.AIUsage
	err  error
}

func (s *testAIUsage) Reserve(_ context.Context, row interfaces.AIUsage, day, minute time.Time, daily, perMinute int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return false, s.err
	}
	global, personal := 0, 0
	for _, r := range s.rows {
		if !r.CreatedAt.Before(day) {
			global++
		}
		if r.ActorID == row.ActorID && !r.CreatedAt.Before(minute) {
			personal++
		}
	}
	if global >= daily || personal >= perMinute {
		return false, nil
	}
	s.rows[row.ID] = row
	return true, nil
}
func (s *testAIUsage) Finish(ctx context.Context, row interfaces.AIUsage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.rows[row.ID] = row
	return nil
}
func (s *testAIUsage) Summary(_ context.Context, since time.Time) (interfaces.AIUsageSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result interfaces.AIUsageSummary
	for _, r := range s.rows {
		if !r.CreatedAt.Before(since) {
			result.Requests++
		}
	}
	return result, nil
}

func TestAISettingsValidation(t *testing.T) {
	config, err := ParseAISettings(nil)
	require.NoError(t, err)
	require.Equal(t, 200, config.RequestsPerDay)
	require.Equal(t, 5, config.RequestsPerMinute)
	for _, value := range []interfaces.SettingsValue{{"enabled": "yes"}, {"requests_per_day": 0}, {"requests_per_minute": 61}, {"requests_per_day": 1.5}} {
		_, err := ParseAISettings(value)
		require.ErrorIs(t, err, ErrInvalidSetting)
	}
}

func TestAIControlSharedQuota(t *testing.T) {
	store := &testAIUsage{rows: map[string]interfaces.AIUsage{}}
	control := NewAIControl(testAISettings{value: interfaces.SettingsValue{"requests_per_day": 3, "requests_per_minute": 2}}, store, "model")
	control.now = func() time.Time { return time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC) }
	var wg sync.WaitGroup
	var mu sync.Mutex
	admitted := 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, finish, err := control.begin(WithAIActor(context.Background(), "admin"), "productPhoto")
			if err == nil {
				finish(nil)
				mu.Lock()
				admitted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	require.Equal(t, 2, admitted)
	_, finish, err := control.begin(WithAIActor(context.Background(), "other"), "productDraft")
	require.NoError(t, err)
	finish(errors.New("provider"))
	_, _, err = control.begin(WithAIActor(context.Background(), "third"), "productPhoto")
	require.ErrorIs(t, err, ErrAIQuota)
	summary, err := control.Summary(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(3), summary["today"].(interfaces.AIUsageSummary).Requests)
}

func TestAIControlFailsClosed(t *testing.T) {
	store := &testAIUsage{rows: map[string]interfaces.AIUsage{}}
	ctx := WithAIActor(context.Background(), "admin")
	control := NewAIControl(testAISettings{value: interfaces.SettingsValue{"enabled": false}}, store, "model")
	_, _, err := control.begin(ctx, "productPhoto")
	require.ErrorIs(t, err, ErrAIDisabled)
	control = NewAIControl(testAISettings{}, store, "model")
	_, _, err = control.begin(context.Background(), "productPhoto")
	require.ErrorIs(t, err, ErrAIControl)
	store.err = errors.New("database unavailable")
	_, _, err = control.begin(ctx, "productPhoto")
	require.ErrorIs(t, err, ErrAIControl)
	require.Empty(t, store.rows)
}

func TestAIControlCapturesProviderUsage(t *testing.T) {
	ctx := context.Background()
	provider := testProvider(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Description"}}],"usage":{"prompt_tokens":100,"completion_tokens":20,"completion_tokens_details":{"reasoning_tokens":5}}}`))
	})
	store := &testAIUsage{rows: map[string]interfaces.AIUsage{}}
	s := NewAIService(ProviderConfig{APIKey: "secret", Model: "test/usage", BaseURL: "https://provider.test"})
	s.client.http.Transport = provider
	s.SetControl(NewAIControl(testAISettings{}, store, "test/usage"))
	_, err := s.Draft(WithAIActor(ctx, "admin"), ProductDraftInput{Name: "Chemise"})
	require.NoError(t, err)
	require.Len(t, store.rows, 1)
	for _, row := range store.rows {
		require.True(t, row.UsageKnown)
		require.Equal(t, 100, row.InputTokens)
		require.Equal(t, 20, row.OutputTokens)
		require.Equal(t, 5, row.ThoughtsTokens)
		require.Equal(t, "succeeded", row.Status)
	}
	_, err = s.Draft(WithAIActor(ctx, "admin"), ProductDraftInput{Name: strings.Repeat("a", 201)})
	require.Error(t, err)
	require.Len(t, store.rows, 1)
}

func testWorkflowControl() *AIControl {
	return NewAIControl(testAISettings{}, &testAIUsage{rows: map[string]interfaces.AIUsage{}}, "test")
}
func controlledTestContext(s *AIService) context.Context {
	s.SetControl(testWorkflowControl())
	return WithAIActor(context.Background(), "admin")
}

func (s *testAIUsage) ByFlow(context.Context, time.Time) ([]interfaces.AIFlowUsage, error) {
	return []interfaces.AIFlowUsage{}, nil
}
