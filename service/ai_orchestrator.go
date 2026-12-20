package service

import (
	"context"
	"errors"
	"time"
)

// Each route selects its own policy. Neither the model nor the caller supplies
// a workflow name, a timeout or a token limit.
type aiWorkflow struct {
	name      string
	timeout   time.Duration
	maxTokens int
}

var (
	draftWorkflow          = aiWorkflow{"productDraft", 22 * time.Second, 2048}
	photoWorkflow          = aiWorkflow{"productPhoto", 25 * time.Second, 4096}
	analystWorkflow        = aiWorkflow{"businessAnalyst", 12 * time.Second, 32}
	marketingWorkflow      = aiWorkflow{"marketingDraft", 12 * time.Second, 32}
	errWorkflowInterrupted = errors.New("AI workflow interrupted")
)

func runAIWorkflow[T any](ctx context.Context, control *AIControl, flow aiWorkflow, run func(context.Context) (T, error)) (result T, err error) {
	var zero T
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	if control == nil || ctx.Value(aiUsageKey{}) != nil {
		return zero, ErrAIControl
	}
	ctx, cancel := context.WithTimeout(ctx, flow.timeout)
	defer cancel()
	ctx, finish, err := control.begin(ctx, flow.name)
	if err != nil {
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		return zero, err
	}
	tracker := ctx.Value(aiUsageKey{}).(*aiUsageCapture)
	tracker.workflow = flow
	// If run panics the reservation is still finished as failed. Gin retains
	// responsibility for recovering the panic at the HTTP boundary.
	completed := false
	defer func() {
		if !completed {
			_ = finish(errWorkflowInterrupted)
			return
		}
		if recordErr := finish(err); recordErr != nil && err == nil {
			result = zero
			err = recordErr
		}
	}()
	if err = ctx.Err(); err == nil {
		result, err = run(ctx)
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	completed = true
	if err != nil {
		return zero, err
	}
	return result, nil
}

// The budget is consumed before transport, including when a provider fails.
func claimModelCall(ctx context.Context, flow aiWorkflow, tokens int) error {
	tracker, ok := ctx.Value(aiUsageKey{}).(*aiUsageCapture)
	if !ok {
		return ErrAIControl
	}
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	if tracker.workflow != flow || tracker.called || tokens <= 0 || tokens > tracker.workflow.maxTokens {
		return ErrAIControl
	}
	tracker.called = true
	return ctx.Err()
}
