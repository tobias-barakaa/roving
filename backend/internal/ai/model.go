package ai

import (
	"errors"
	"time"
)

var (
	ErrNotFound              = errors.New("AI credential not found")
	ErrInvalid               = errors.New("invalid AI request")
	ErrProviderNotConfigured = errors.New("AI provider is not configured")
	ErrPreferenceNotConfigured = errors.New("AI provider and model preference not configured")
)

const (
	ProviderHuggingFace = "huggingface"
	ProviderOpenAI      = "openai"

	EncryptionVersion = int16(1)
)

// Credential contains encrypted data only. Never serialize this directly
// into an HTTP response.
type Credential struct {
	ID                string
	UserID            string
	Provider          string
	EncryptedAPIKey   []byte
	EncryptionNonce   []byte
	KeyHint           string
	EncryptionVersion int16
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// CredentialStatus is safe to return to the frontend.
type CredentialStatus struct {
	Provider  string    `json:"provider"`
	KeyHint   string    `json:"keyHint"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type UserPreference struct {
	UserID          string
	DefaultProvider *string
	DefaultModel    *string
	UpdatedAt       time.Time
}


type AIChatResult struct {
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Content      string `json:"content"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
}