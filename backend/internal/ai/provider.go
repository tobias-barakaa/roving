package ai

import (
	"context"
	"errors"
)

var (
	ErrProviderUnauthorized    = errors.New("provider rejected the API key")
	ErrProviderUnavailable     = errors.New("AI provider is temporarily unavailable")
	ErrProviderPaymentRequired = errors.New("AI provider requires payment or available credits")
	ErrModelUnavailable        = errors.New("requested AI model is unavailable")
	ErrProviderResponse        = errors.New("invalid response from AI provider")
)

type AIModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type AIRequest struct {
	Model       string
	Messages    []AIMessage
	MaxTokens   int
	Temperature *float64
}

type AIResponse struct {
	Content      string `json:"content"`
	Model        string `json:"model"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
}

// Provider defines the operations supported by an AI provider.
// API keys are passed per request and must never be stored in the adapter.
type Provider interface {
	Name() string

	// ListModels returns models available to the supplied credential.
	ListModels(ctx context.Context, apiKey string) ([]AIModel, error)

	// Verify checks whether the provider accepts the credential.
	// Successful authentication does not guarantee inference access.
	Verify(ctx context.Context, apiKey string) error

	// Chat generates a response using the requested model.
	Chat(ctx context.Context, apiKey string, req AIRequest) (*AIResponse, error)
}
