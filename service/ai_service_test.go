package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core"
	"github.com/firebase/genkit/go/genkit"
	"github.com/stretchr/testify/require"
)

func TestAIServiceInitPanicDisablesAssistant(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "test-key")
	original := startGenkit
	t.Cleanup(func() { startGenkit = original })
	startGenkit = func(context.Context, string, string) *AIService {
		panic("genkit down")
	}
	s := NewAIService(context.Background())
	require.False(t, s.Enabled())
	require.False(t, s.PhotoEnabled())
}

func TestAIServiceDisabled(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	s := NewAIService(context.Background())
	if s.Enabled() {
		t.Fatal("AI must be disabled without credentials")
	}
	if _, err := s.Draft(context.Background(), ProductDraftInput{Name: "Chemise"}); err == nil {
		t.Fatal("expected unavailable error")
	}
}

func TestAIServiceGenkitFlow(t *testing.T) {
	t.Setenv("GENKIT_ENV", "prod")
	ctx := context.Background()
	const model = "test/catalogue"
	g := genkit.Init(ctx, genkit.WithDefaultModel(model))
	calls := 0
	genkit.DefineModel(g, model, &ai.ModelOptions{Supports: &ai.ModelSupports{SystemRole: true, Multiturn: true}},
		func(_ context.Context, req *ai.ModelRequest, _ core.StreamCallback[*ai.ModelResponseChunk]) (*ai.ModelResponse, error) {
			calls++
			require.Len(t, req.Messages, 2)
			require.Equal(t, ai.RoleSystem, req.Messages[0].Role)
			require.Contains(t, req.Messages[0].Text(), "Ne fabrique aucune caractéristique")
			require.Equal(t, ai.RoleUser, req.Messages[1].Role)
			require.Equal(t, "Nom : Chemise\nDétails : Lin", req.Messages[1].Text())
			require.Empty(t, req.Tools)
			config, err := json.Marshal(req.Config)
			require.NoError(t, err)
			require.JSONEq(t, `{"maxOutputTokens":2048}`, string(config))
			return &ai.ModelResponse{Message: ai.NewModelTextMessage("Description de la chemise"), FinishReason: ai.FinishReasonStop}, nil
		})
	s := newAIServiceWithGenkit(g)
	require.True(t, s.Enabled())
	result, err := s.Draft(ctx, ProductDraftInput{Name: " Chemise ", Details: "Lin"})
	require.NoError(t, err)
	require.Equal(t, "Description de la chemise", result.Text)
	require.Equal(t, 1, calls)
}

func TestAIServiceProviderError(t *testing.T) {
	providerErr := errors.New("provider unavailable")
	s := &AIService{run: func(context.Context, ProductDraftInput) (ProductDraft, error) {
		return ProductDraft{}, providerErr
	}}
	_, err := s.Draft(context.Background(), ProductDraftInput{Name: "Chemise"})
	require.ErrorIs(t, err, providerErr)
}

func TestAIServiceContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := &AIService{run: func(ctx context.Context, _ ProductDraftInput) (ProductDraft, error) {
		return ProductDraft{}, ctx.Err()
	}}
	_, err := s.Draft(ctx, ProductDraftInput{Name: "Chemise"})
	require.ErrorIs(t, err, context.Canceled)
}

func TestAIServiceDraft(t *testing.T) {
	s := &AIService{run: func(_ context.Context, input ProductDraftInput) (ProductDraft, error) {
		if input.Name != "Chemise" {
			t.Fatalf("unexpected input: %q", input.Name)
		}
		return ProductDraft{Text: "Brouillon"}, nil
	}}
	if _, err := s.Draft(context.Background(), ProductDraftInput{Name: " "}); err == nil {
		t.Fatal("expected validation error")
	}
	result, err := s.Draft(context.Background(), ProductDraftInput{Name: " Chemise "})
	if err != nil || result.Text != "Brouillon" {
		t.Fatalf("unexpected result: %v, %v", result, err)
	}
}
