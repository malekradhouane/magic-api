package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestProductPhotoFlow(t *testing.T) {
	var got chatRequest
	provider := testProvider(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		payload, err := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": "```json\n" + `{"name":"Nom proposé","description":"Motif rayé","category_id":"shirts","tags":["Rayures","rayures"]}` + "\n```"}}},
		})
		require.NoError(t, err)
		_, _ = w.Write(payload)
	})
	s := NewAIService(ProviderConfig{APIKey: "secret", Model: "other-model", BaseURL: "https://provider.test"})
	s.client.http.Transport = provider
	result, err := s.SuggestProduct(controlledTestContext(s), ProductPhotoInput{ImageKey: "products/shirt.png", Existing: ProductSuggestions{Name: "Nom humain", Tags: []string{}}, Categories: []ProductPhotoCategory{{ID: "shirts", Name: "Chemises"}}}, []byte("photo"), "image/png")
	require.NoError(t, err)
	require.Empty(t, result.Name)
	require.Equal(t, "Motif rayé", result.Description)
	require.Equal(t, "Motif rayé", result.DescriptionLong)
	require.Equal(t, "Nom humain", result.MetaTitle)
	require.Equal(t, "Motif rayé", result.MetaDescription)
	require.Equal(t, defaultEntretien, result.Entretien)
	require.Empty(t, result.Gender)
	require.Equal(t, "shirts", result.CategoryID)
	require.Equal(t, []string{"rayures"}, result.Tags)
	require.Equal(t, 4096, got.MaxTokens)
	require.Equal(t, "other-model", got.Model)
	system, _ := got.Messages[0].Content.(string)
	require.Contains(t, system, "Ne devine jamais")
	raw, err := json.Marshal(got.Messages[1].Content)
	require.NoError(t, err)
	require.Contains(t, string(raw), "data:image/png;base64,cGhvdG8=")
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
	result, err := filterProductSuggestions(input, ProductSuggestions{Name: strings.Repeat("a", 250)})
	require.NoError(t, err)
	require.Equal(t, 200, len([]rune(result.Name)))
	require.Equal(t, 60, len([]rune(result.MetaTitle)))
}

func TestPhotoSuggestionsFillOmittedSEO(t *testing.T) {
	input := ProductPhotoInput{ImageKey: "products/shirt.png", Categories: []ProductPhotoCategory{{ID: "shirts", Name: "Chemises"}}}
	result, err := filterProductSuggestions(input, ProductSuggestions{
		Name:        "Robe rayée",
		Description: "Robe longue à rayures verticales, coupe fluide et col rond.",
		CategoryID:  "shirts",
		Tags:        []string{"robe", "rayures"},
	})
	require.NoError(t, err)
	require.Equal(t, "Robe rayée", result.MetaTitle)
	require.Equal(t, "Robe longue à rayures verticales, coupe fluide et col rond.", result.MetaDescription)
	require.Equal(t, result.Description, result.DescriptionLong)
	require.Equal(t, defaultEntretien, result.Entretien)
	require.Equal(t, "shirts", result.CategoryID)
}

func TestClipRunesUsesRuneBoundaries(t *testing.T) {
	value := strings.Repeat("é", 5) + " " + strings.Repeat("a", 30)
	got := clipRunes(value, 20)
	require.Equal(t, 20, utf8.RuneCountInString(got))
	require.True(t, strings.HasPrefix(got, strings.Repeat("é", 5)+" "))
}

func TestPhotoSuggestionsGender(t *testing.T) {
	input := ProductPhotoInput{ImageKey: "products/shirt.png"}
	result, err := filterProductSuggestions(input, ProductSuggestions{Gender: "Femme"})
	require.NoError(t, err)
	require.Equal(t, "femme", result.Gender)
	result, err = filterProductSuggestions(input, ProductSuggestions{Gender: "unisex"})
	require.NoError(t, err)
	require.Equal(t, "unisexe", result.Gender)
	_, err = filterProductSuggestions(input, ProductSuggestions{Gender: "inconnu"})
	require.ErrorIs(t, err, ErrEmptyProductSuggestions)
	kept := ProductPhotoInput{ImageKey: "products/shirt.png", Existing: ProductSuggestions{Gender: "homme"}}
	result, err = filterProductSuggestions(kept, ProductSuggestions{Gender: "femme", Name: "Chemise"})
	require.NoError(t, err)
	require.Empty(t, result.Gender)
	require.Equal(t, "Chemise", result.Name)
}

func TestProductPhotoInputValidation(t *testing.T) {
	s := &AIService{analyze: func(context.Context, photoFlowInput) (ProductSuggestions, error) {
		t.Fatal("invalid input reached model")
		return ProductSuggestions{}, nil
	}}
	for _, key := range []string{"", "categories/photo.png", "products/photo.gif"} {
		_, err := s.SuggestProduct(controlledTestContext(s), ProductPhotoInput{ImageKey: key}, []byte("image"), "image/png")
		require.ErrorIs(t, err, ErrInvalidProductPhoto)
	}
	_, err := s.SuggestProduct(controlledTestContext(s), ProductPhotoInput{ImageKey: "products/photo.png"}, nil, "image/png")
	require.ErrorIs(t, err, ErrInvalidProductPhoto)
	_, err = s.SuggestProduct(controlledTestContext(s), ProductPhotoInput{ImageKey: "products/photo.png"}, []byte("image"), "text/plain")
	require.ErrorIs(t, err, ErrInvalidProductPhoto)
}
