package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/sirupsen/logrus"
)

// ProviderConfig selects any OpenAI-compatible chat API.
// Changing these three values is enough to switch provider.
type ProviderConfig struct {
	APIKey  string
	Model   string
	BaseURL string
}

type tokenUsage struct {
	Input    int
	Output   int
	Thoughts int
}

type imagePart struct {
	MIME   string
	Base64 string
}

type completion struct {
	Text  string
	Usage tokenUsage
}

type chatClient struct {
	apiKey  string
	model   string
	baseURL string
	http    *http.Client
}

func newChatClient(cfg ProviderConfig) (*chatClient, error) {
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if cfg.APIKey == "" || cfg.Model == "" || cfg.BaseURL == "" {
		return nil, fmt.Errorf("api_key, model and base_url are required")
	}
	parsed, err := url.Parse(cfg.BaseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, fmt.Errorf("base_url must be an http(s) URL")
	}
	return &chatClient{
		apiKey:  cfg.APIKey,
		model:   cfg.Model,
		baseURL: cfg.BaseURL,
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (c *chatClient) complete(ctx context.Context, flow aiWorkflow, system, user string, image *imagePart) (completion, error) {
	if err := claimModelCall(ctx, flow, flow.maxTokens); err != nil {
		return completion{}, err
	}
	body, err := json.Marshal(chatRequest{
		Model:     c.model,
		Messages:  chatMessages(system, user, image),
		MaxTokens: flow.maxTokens,
	})
	if err != nil {
		return completion{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return completion{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return completion{}, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return completion{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		logrus.WithField("status", resp.StatusCode).Error("AI provider request failed")
		return completion{}, fmt.Errorf("ai provider status %d", resp.StatusCode)
	}
	var parsed chatResponse
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return completion{}, err
	}
	result := completion{Usage: tokenUsage{Input: parsed.Usage.PromptTokens, Output: parsed.Usage.CompletionTokens, Thoughts: parsed.Usage.CompletionTokensDetails.ReasoningTokens}}
	if len(parsed.Choices) == 0 {
		return result, nil
	}
	result.Text, err = messageText(parsed.Choices[0].Message.Content)
	return result, err
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

func chatMessages(system, user string, image *imagePart) []chatMessage {
	messages := []chatMessage{{Role: "system", Content: system}}
	if image == nil {
		return append(messages, chatMessage{Role: "user", Content: user})
	}
	return append(messages, chatMessage{Role: "user", Content: []contentPart{
		{Type: "text", Text: user},
		{Type: "image_url", ImageURL: &imageURL{URL: "data:" + image.MIME + ";base64," + image.Base64}},
	}})
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens            int `json:"prompt_tokens"`
		CompletionTokens        int `json:"completion_tokens"`
		CompletionTokensDetails struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
}

func messageText(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	if raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", err
		}
		return text, nil
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, part := range parts {
		if part.Type == "" || part.Type == "text" || part.Type == "output_text" {
			b.WriteString(part.Text)
		}
	}
	return b.String(), nil
}
