package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/malekradhouane/magic/internal/analyst"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/stretchr/testify/require"
)

func TestSharedWorkflowQuotaBeforeStoreAndPhotoRead(t *testing.T) {
	usage := &testAIUsage{rows: map[string]interfaces.AIUsage{}}
	ai := NewAIService(ProviderConfig{"key", "model", "https://provider.test"})
	ai.SetControl(NewAIControl(testAISettings{value: interfaces.SettingsValue{"requests_per_minute": 1}}, usage, "model"))
	ctx := WithAIActor(context.Background(), "admin")
	a := NewBusinessAnalyst(ai, nil)
	_, err := a.Analyze(ctx, analyst.Input{Question: reports[analyst.Margin].question, Month: "2024-01"})
	require.NoError(t, err)
	m := NewMarketingAgent(ai, marketingLookup(func(context.Context, string) (*interfaces.Product, error) {
		t.Fatal("quota must precede catalog")
		return nil, nil
	}))
	_, err = m.Draft(ctx, MarketingInput{marketingFixture().ID.String(), "email", "discovery", ""})
	require.ErrorIs(t, err, ErrAIQuota)
	_, err = ai.SuggestProductFromImage(ctx, ProductPhotoInput{ImageKey: "products/example.png"}, func(context.Context, string) ([]byte, string, error) {
		t.Fatal("quota must precede storage")
		return nil, "", nil
	})
	require.ErrorIs(t, err, ErrAIQuota)
	require.Len(t, usage.rows, 1)
}
func TestWorkflowBudgetAndFinalization(t *testing.T) {
	control := testWorkflowControl()
	ctx := WithAIActor(context.Background(), "admin")
	_, err := runAIWorkflow(ctx, control, marketingWorkflow, func(ctx context.Context) (string, error) {
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.LessOrEqual(t, time.Until(deadline), marketingWorkflow.timeout)
		require.ErrorIs(t, claimModelCall(ctx, analystWorkflow, 32), ErrAIControl)
		require.ErrorIs(t, claimModelCall(ctx, marketingWorkflow, 33), ErrAIControl)
		require.NoError(t, claimModelCall(ctx, marketingWorkflow, 32))
		require.ErrorIs(t, claimModelCall(ctx, marketingWorkflow, 1), ErrAIControl)
		_, err := runAIWorkflow(ctx, control, draftWorkflow, func(context.Context) (string, error) { t.Fatal("nested workflow reached"); return "", nil })
		return "unverified", err
	})
	require.ErrorIs(t, err, ErrAIControl)
	require.Panics(t, func() {
		_, _ = runAIWorkflow(ctx, control, marketingWorkflow, func(context.Context) (string, error) { panic("fixture") })
	})
	rows := control.usage.(*testAIUsage).rows
	require.Len(t, rows, 2)
	for _, row := range rows {
		require.Equal(t, "failed", row.Status)
	}
	_, err = runAIWorkflow(ctx, nil, draftWorkflow, func(context.Context) (string, error) { t.Fatal("missing admission"); return "", nil })
	require.ErrorIs(t, err, ErrAIControl)
}

type failedFinish struct{ *testAIUsage }

func (failedFinish) Finish(context.Context, interfaces.AIUsage) error { return errors.New("db down") }
func TestWorkflowWithholdsResultOnAuditFailure(t *testing.T) {
	control := NewAIControl(testAISettings{}, failedFinish{&testAIUsage{rows: map[string]interfaces.AIUsage{}}}, "test")
	result, err := runAIWorkflow(WithAIActor(context.Background(), "admin"), control, marketingWorkflow, func(context.Context) (string, error) { return "draft", nil })
	require.ErrorIs(t, err, ErrAIControl)
	require.Empty(t, result)
}
