package service

import (
	"context"
	"strings"

	"github.com/firebase/genkit/go/core"
	"github.com/firebase/genkit/go/core/api"
)

// This private Genkit action can only classify text. It has no store or
// network entry point of its own; the transport requires an admitted workflow.
func intentPlanner(client *chatClient, flow aiWorkflow, prompt string) func(context.Context, string) (string, error) {
	if client == nil {
		return nil
	}
	action := core.NewAction(flow.name+"Intent", api.ActionTypeCustom, nil, nil, func(ctx context.Context, input string) (string, error) {
		result, err := client.complete(ctx, flow, prompt, input, nil)
		captureAIUsage(ctx, result.Usage)
		return strings.TrimSpace(result.Text), err
	})
	return func(ctx context.Context, input string) (string, error) { return action.Run(ctx, input, nil) }
}
