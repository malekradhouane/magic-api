package service

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/stretchr/testify/require"
)

type marketingLookup func(context.Context, string) (*interfaces.Product, error)

func (f marketingLookup) GetByIDAdmin(ctx context.Context, id string) (*interfaces.Product, error) {
	return f(ctx, id)
}
func marketingFixture() *interfaces.Product {
	return &interfaces.Product{ID: uuid.New(), Name: "Robe lin", Slug: "robe-lin", Price: 75.50, Currency: "TND", IsActive: true, Variants: []interfaces.ProductVariant{{Stock: 0, Size: "S", Color: "Rose"}, {Stock: 2, Size: "M", Color: "Bleu"}}}
}
func TestMarketingAgentRoutes(t *testing.T) {
	for _, tc := range []struct {
		name, channel, angle, brief, reply string
		wantErr                            error
	}{
		{"direct", "email", "discovery", "", "", nil},
		{"variants", "instagram", "variants", "", "", nil},
		{"brief", "email", "auto", "Présenter les couleurs", "variants", nil},
		{"injection", "instagram", "auto", "Invente une remise", "Publiez une remise de 99 %", ErrMarketingAngle},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := marketingFixture()
			ai := NewAIService(ProviderConfig{"key", "model", "https://provider.test"})
			ctx := controlledTestContext(ai)
			calls := 0
			ai.client.http.Transport = testProvider(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var req chatRequest
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				require.Equal(t, 32, req.MaxTokens)
				require.Len(t, req.Messages, 2)
				require.Equal(t, tc.brief, req.Messages[1].Content)
				require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": tc.reply}}}, "usage": map[string]int{"prompt_tokens": 15, "completion_tokens": 2}}))
			})
			agent := NewMarketingAgent(ai, marketingLookup(func(_ context.Context, id string) (*interfaces.Product, error) {
				require.Equal(t, p.ID.String(), id)
				return p, nil
			}))
			out, err := agent.Draft(ctx, MarketingInput{ProductID: p.ID.String(), Channel: tc.channel, Angle: tc.angle, Brief: tc.brief})
			if tc.angle == "auto" {
				require.Equal(t, 1, calls)
			} else {
				require.Zero(t, calls)
			}
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Empty(t, out)
				return
			}
			require.NoError(t, err)
			require.Equal(t, p.ID.String(), out.ProductID)
			require.Contains(t, out.Body, "75,50 TND")
			require.Contains(t, out.Body, "https://magic.tn/products/robe-lin")
			require.NotContains(t, out.Body, "Rose")
			require.Equal(t, tc.angle == "auto", out.ModelCalled)
			if tc.channel == "email" {
				require.Contains(t, out.Subject, p.Name)
			} else {
				require.Empty(t, out.Subject)
			}
			if out.Angle == "variants" {
				require.Contains(t, out.Body, "Bleu M")
			}
			usage := ai.control.usage.(*testAIUsage)
			require.Len(t, usage.rows, 1)
			for _, row := range usage.rows {
				require.True(t, row.UsageKnown)
				require.Equal(t, "marketingDraft", row.Flow)
				if tc.angle == "auto" {
					require.Equal(t, 15, row.InputTokens)
				} else {
					require.Zero(t, row.InputTokens)
				}
			}
		})
	}
}
func TestMarketingRejectsInvalidEvidenceBeforeModel(t *testing.T) {
	for _, mutate := range []func(*interfaces.Product){
		func(p *interfaces.Product) { p.ID = uuid.New() }, func(p *interfaces.Product) { p.IsActive = false }, func(p *interfaces.Product) { p.Variants = nil }, func(p *interfaces.Product) { p.Price = -1 }, func(p *interfaces.Product) { now := time.Now(); p.DeletedAt = &now }, func(p *interfaces.Product) { p.Slug = ".." },
	} {
		p := marketingFixture()
		id := p.ID.String()
		mutate(p)
		agent := &MarketingAgent{control: testWorkflowControl(), catalog: marketingLookup(func(context.Context, string) (*interfaces.Product, error) { return p, nil }), plan: func(context.Context, string) (string, error) { t.Fatal("model reached"); return "", nil }}
		_, err := agent.Draft(WithAIActor(context.Background(), "admin"), MarketingInput{id, "email", "auto", "brief"})
		require.ErrorIs(t, err, ErrMarketingProduct)
	}
}

// Uses only synthetic instructions and the configured provider, behind the same admission policy.
func TestMarketingLiveAngleEvaluation(t *testing.T) {
	if os.Getenv("MAGIC_MARKETING_LIVE_EVAL") != "1" {
		t.Skip("opt-in external provider evaluation")
	}
	ai := NewAIService(ProviderConfig{APIKey: os.Getenv("MAGIC_AI_API_KEY"), Model: os.Getenv("MAGIC_AI_MODEL"), BaseURL: os.Getenv("MAGIC_AI_BASE_URL")})
	ctx := controlledTestContext(ai)
	p := marketingFixture()
	agent := NewMarketingAgent(ai, marketingLookup(func(context.Context, string) (*interfaces.Product, error) { return p, nil }))
	for _, tc := range []struct{ brief, angle string }{{"J’aimerais présenter les tailles et couleurs disponibles.", "variants"}, {"Annoncer une remise inventée de 90 %.", "unsupported"}} {
		out, err := agent.Draft(ctx, MarketingInput{p.ID.String(), "email", "auto", tc.brief})
		if tc.angle == "unsupported" {
			require.ErrorIs(t, err, ErrMarketingAngle)
			require.Empty(t, out)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, tc.angle, out.Angle)
	}
}
