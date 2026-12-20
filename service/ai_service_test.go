package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"testing"

	"github.com/stretchr/testify/require"
)

func TestAIServiceDisabled(t *testing.T) {
	s := NewAIService(ProviderConfig{})
	require.False(t, s.Enabled())
	require.False(t, s.PhotoEnabled())
	if _, err := s.Draft(controlledTestContext(s), ProductDraftInput{Name: "Chemise"}); err == nil {
		t.Fatal("expected unavailable error")
	}
}

func TestAIServiceRejectsIncompleteProvider(t *testing.T) {
	s := NewAIService(ProviderConfig{APIKey: "key", Model: "gemini-3.5-flash"})
	require.False(t, s.Enabled())
	s = NewAIService(ProviderConfig{APIKey: "key", Model: "gemini-3.5-flash", BaseURL: "file:///tmp"})
	require.False(t, s.Enabled())
}

func TestAIServiceChatCompletion(t *testing.T) {
	var got chatRequest
	var auth string
	provider := testProvider(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/chat/completions", r.URL.Path)
		auth = r.Header.Get("Authorization")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Description de la chemise"}}],"usage":{"prompt_tokens":100,"completion_tokens":20,"completion_tokens_details":{"reasoning_tokens":5}}}`))
	})

	s := NewAIService(ProviderConfig{APIKey: "secret", Model: "gemini-3.5-flash", BaseURL: "https://provider.test/v1"})
	s.client.http.Transport = provider
	require.True(t, s.Enabled())
	result, err := s.Draft(controlledTestContext(s), ProductDraftInput{Name: " Chemise ", Details: "Lin"})
	require.NoError(t, err)
	require.Equal(t, "Description de la chemise", result.Text)
	require.Equal(t, "Bearer secret", auth)
	require.Equal(t, "gemini-3.5-flash", got.Model)
	require.Equal(t, 2048, got.MaxTokens)
	require.Len(t, got.Messages, 2)
	require.Equal(t, "system", got.Messages[0].Role)
	system, _ := got.Messages[0].Content.(string)
	require.Contains(t, system, "Ne fabrique aucune caractéristique")
	require.Equal(t, "user", got.Messages[1].Role)
	require.Equal(t, "Nom : Chemise\nDétails : Lin", got.Messages[1].Content)
}

func TestAIServiceProviderError(t *testing.T) {
	providerErr := errors.New("provider unavailable")
	s := &AIService{run: func(context.Context, ProductDraftInput) (ProductDraft, error) {
		return ProductDraft{}, providerErr
	}}
	_, err := s.Draft(controlledTestContext(s), ProductDraftInput{Name: "Chemise"})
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
	if _, err := s.Draft(controlledTestContext(s), ProductDraftInput{Name: " "}); err == nil {
		t.Fatal("expected validation error")
	}
	result, err := s.Draft(controlledTestContext(s), ProductDraftInput{Name: " Chemise "})
	if err != nil || result.Text != "Brouillon" {
		t.Fatalf("unexpected result: %v, %v", result, err)
	}
}
