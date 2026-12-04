package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core"
	"github.com/firebase/genkit/go/genkit"
	"github.com/stretchr/testify/require"
)

func TestProductPhotoFlow(t *testing.T) {
	t.Setenv("GENKIT_ENV", "prod")
	ctx := context.Background()
	const model = "test/photo"
	g := genkit.Init(ctx, genkit.WithDefaultModel(model))
	genkit.DefineModel(g, model, &ai.ModelOptions{Supports: &ai.ModelSupports{Media: true, SystemRole: true, Multiturn: true, Constrained: ai.ConstrainedSupportAll}},
		func(_ context.Context, req *ai.ModelRequest, _ core.StreamCallback[*ai.ModelResponseChunk]) (*ai.ModelResponse, error) {
			require.NotEmpty(t, req.Messages)
			require.Empty(t, req.Tools)
			require.NotNil(t, req.Output)
			var media *ai.Part
			for _, msg := range req.Messages {
				for _, part := range msg.Content {
					if part.Kind == ai.PartMedia {
						media = part
					}
				}
			}
			require.NotNil(t, media)
			require.Equal(t, "image/png", media.ContentType)
			require.Equal(t, "data:image/png;base64,cGhvdG8=", media.Text)
			response, err := json.Marshal(ProductSuggestions{Name: "Nom proposé", Description: "Motif rayé", CategoryID: "shirts", Tags: []string{"Rayures", "rayures"}})
			require.NoError(t, err)
			return &ai.ModelResponse{Message: ai.NewModelTextMessage(string(response)), FinishReason: ai.FinishReasonStop}, nil
		})
	s := newAIServiceWithGenkit(g)
	result, err := s.SuggestProduct(ctx, ProductPhotoInput{ImageKey: "products/shirt.png", Existing: ProductSuggestions{Name: "Nom humain", Tags: []string{}}, Categories: []ProductPhotoCategory{{ID: "shirts", Name: "Chemises"}}}, []byte("photo"), "image/png")
	require.NoError(t, err)
	require.Empty(t, result.Name)
	require.Equal(t, "Motif rayé", result.Description)
	require.Equal(t, "shirts", result.CategoryID)
	require.Equal(t, []string{"rayures"}, result.Tags)
}

func TestProductPhotoPreservesExistingFields(t *testing.T) {
	input := ProductPhotoInput{ImageKey: "products/shirt.png", Existing: ProductSuggestions{Name: "Nom", Description: "Court", DescriptionLong: "Long", Entretien: "Lavage", MetaTitle: "Titre", CategoryID: "existing", Tags: []string{"original"}}}
	proposal := ProductSuggestions{Name: "Autre", Description: "Autre", DescriptionLong: "Autre", Entretien: "Autre", MetaTitle: "Autre", MetaDescription: "  SEO  ", CategoryID: "other", Tags: []string{"other"}}
	result, err := filterProductSuggestions(input, proposal)
	require.NoError(t, err)
	require.Equal(t, ProductSuggestions{MetaDescription: "SEO"}, result)
}

func TestProductPhotoRejectsUnusableSuggestions(t *testing.T) {
	input := ProductPhotoInput{ImageKey: "products/shirt.png", Categories: []ProductPhotoCategory{{ID: "shirts", Name: "Chemises"}}}
	_, err := filterProductSuggestions(input, ProductSuggestions{CategoryID: "not-listed", Tags: []string{" "}})
	require.ErrorIs(t, err, ErrEmptyProductSuggestions)
	_, err = filterProductSuggestions(input, ProductSuggestions{Name: strings.Repeat("a", 201)})
	require.ErrorIs(t, err, ErrInvalidProductPhoto)
}

func TestProductPhotoInputValidation(t *testing.T) {
	s := &AIService{analyze: func(context.Context, photoFlowInput) (ProductSuggestions, error) {
		t.Fatal("invalid input reached model")
		return ProductSuggestions{}, nil
	}}
	for _, key := range []string{"", "categories/photo.png", "products/photo.gif"} {
		_, err := s.SuggestProduct(context.Background(), ProductPhotoInput{ImageKey: key}, []byte("image"), "image/png")
		require.ErrorIs(t, err, ErrInvalidProductPhoto)
	}
	_, err := s.SuggestProduct(context.Background(), ProductPhotoInput{ImageKey: "products/photo.png"}, nil, "image/png")
	require.ErrorIs(t, err, ErrInvalidProductPhoto)
	_, err = s.SuggestProduct(context.Background(), ProductPhotoInput{ImageKey: "products/photo.png"}, []byte("image"), "text/plain")
	require.ErrorIs(t, err, ErrInvalidProductPhoto)
}
