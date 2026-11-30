package ai

import (
	"context"
	"errors"
	"testing"
)

func TestValidProvider(t *testing.T) {
	tests := []struct {
		provider string
		want     bool
	}{
		{ProviderHuggingFace, true},
		{ProviderOpenAI, true},
		{"unknown", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := validProvider(tt.provider); got != tt.want {
			t.Errorf("validProvider(%q) = %v, want %v",
				tt.provider, got, tt.want)
		}
	}
}

func TestSaveCredentialRejectsInvalidInput(t *testing.T) {
	svc := NewService(nil, nil)

	err := svc.SaveCredential(
		context.Background(),
		"user-id",
		"unknown",
		"some-key",
	)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid, got %v", err)
	}
}

func TestSaveCredentialRequiresCipher(t *testing.T) {
	svc := NewService(nil, nil)

	err := svc.SaveCredential(
		context.Background(),
		"user-id",
		ProviderOpenAI,
		"some-api-key",
	)
	if err == nil || err.Error() != "AI encryption is not configured" {
		t.Fatalf("expected encryption configuration error, got %v", err)
	}
}
