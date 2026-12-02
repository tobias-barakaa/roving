package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	huggingFaceBaseURL = "https://router.huggingface.co/v1"
	openAIBaseURL      = "https://api.openai.com/v1"
	maxProviderBody    = 2 << 20 // 2 MiB
)

type openAICompatibleProvider struct {
	name    string
	baseURL string
	client  *http.Client
}

func NewHuggingFaceProvider(client *http.Client) Provider {
	return newOpenAICompatibleProvider(
		ProviderHuggingFace,
		huggingFaceBaseURL,
		client,
	)
}

func NewOpenAIProvider(client *http.Client) Provider {
	return newOpenAICompatibleProvider(
		ProviderOpenAI,
		openAIBaseURL,
		client,
	)
}

func newOpenAICompatibleProvider(name, baseURL string, client *http.Client) Provider {
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}

	return &openAICompatibleProvider{
		name:    name,
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  client,
	}
}

func (p *openAICompatibleProvider) Name() string {
	return p.name
}

func (p *openAICompatibleProvider) ListModels(
	ctx context.Context,
	apiKey string,
) ([]AIModel, error) {
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}

	if err := p.doJSON(ctx, apiKey, http.MethodGet, "/models", nil, &result); err != nil {
		return nil, err
	}

	models := make([]AIModel, 0, len(result.Data))
	for _, item := range result.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}

		models = append(models, AIModel{
			ID:   id,
			Name: id,
		})
	}

	return models, nil
}

// Verify checks whether the provider accepts the API key for model listing.
// It does not guarantee that every model is available for inference.
func (p *openAICompatibleProvider) Verify(
	ctx context.Context,
	apiKey string,
) error {
	_, err := p.ListModels(ctx, apiKey)
	return err
}

func (p *openAICompatibleProvider) Chat(
	ctx context.Context,
	apiKey string,
	req AIRequest,
) (*AIResponse, error) {
	if strings.TrimSpace(req.Model) == "" || len(req.Messages) == 0 {
		return nil, ErrInvalid
	}

	payload := map[string]any{
		"model":    req.Model,
		"messages": req.Messages,
	}

	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}

	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}

	var result struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}

	if err := p.doJSON(
		ctx,
		apiKey,
		http.MethodPost,
		"/chat/completions",
		payload,
		&result,
	); err != nil {
		return nil, err
	}

	if len(result.Choices) == 0 {
		return nil, ErrProviderResponse
	}

	return &AIResponse{
		Content:      result.Choices[0].Message.Content,
		Model:        result.Model,
		InputTokens:  result.Usage.PromptTokens,
		OutputTokens: result.Usage.CompletionTokens,
	}, nil
}

func (p *openAICompatibleProvider) doJSON(
	ctx context.Context,
	apiKey string,
	method string,
	path string,
	payload any,
	target any,
) error {
	if strings.TrimSpace(apiKey) == "" {
		return ErrProviderUnauthorized
	}

	var body io.Reader

	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return ErrProviderResponse
		}
		body = bytes.NewReader(encoded)
	}

	url := p.baseURL + path

	request, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return ErrProviderUnavailable
	}

	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Accept", "application/json")

	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := p.client.Do(request)
	if err != nil {
		return ErrProviderUnavailable
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(
		io.LimitReader(response.Body, maxProviderBody+1),
	)
	if err != nil {
		return ErrProviderUnavailable
	}

	if len(responseBody) > maxProviderBody {
		return ErrProviderResponse
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		switch response.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return ErrProviderUnauthorized

		case http.StatusPaymentRequired:
			return ErrProviderPaymentRequired

		case http.StatusTooManyRequests:
			return ErrProviderUnavailable
		}

		if response.StatusCode >= 500 {
			return ErrProviderUnavailable
		}

		// Do not expose raw provider error bodies to the frontend.
		return fmt.Errorf("%w: provider returned HTTP %d",
			ErrProviderResponse,
			response.StatusCode,
		)
	}

	if err := json.Unmarshal(responseBody, target); err != nil {
		return ErrProviderResponse
	}

	return nil
}
