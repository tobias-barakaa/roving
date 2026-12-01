package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testHTTPProvider(server *httptest.Server) Provider {
	return newOpenAICompatibleProvider(
		"openai",
		server.URL,
		server.Client(),
	)
}

func TestProviderListModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}

		if r.URL.Path != "/models" {
			t.Errorf("expected /models, got %s", r.URL.Path)
		}

		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing or incorrect authorization header")
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [
				{"id": "model-one"},
				{"id": "model-two"}
			]
		}`))
	}))
	defer server.Close()

	provider := testHTTPProvider(server)

	models, err := provider.ListModels(
		context.Background(),
		"test-key",
	)
	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}

	if len(models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(models))
	}

	if models[0].ID != "model-one" {
		t.Errorf("unexpected first model: %s", models[0].ID)
	}
}

func TestProviderChat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}

		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		var request struct {
			Model    string      `json:"model"`
			Messages []AIMessage `json:"messages"`
		}

		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("could not decode request: %v", err)
		}

		if request.Model != "test-model" {
			t.Errorf("unexpected model: %s", request.Model)
		}

		if len(request.Messages) != 1 {
			t.Errorf("expected 1 message, got %d", len(request.Messages))
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"model": "test-model",
			"choices": [
				{"message": {"content": "Hello from the provider"}}
			],
			"usage": {
				"prompt_tokens": 12,
				"completion_tokens": 8
			}
		}`))
	}))
	defer server.Close()

	provider := testHTTPProvider(server)

	response, err := provider.Chat(
		context.Background(),
		"test-key",
		AIRequest{
			Model: "test-model",
			Messages: []AIMessage{
				{Role: "user", Content: "Hello"},
			},
		},
	)
	if err != nil {
		t.Fatalf("Chat failed: %v", err)
	}

	if response.Content != "Hello from the provider" {
		t.Errorf("unexpected content: %s", response.Content)
	}

	if response.InputTokens != 12 || response.OutputTokens != 8 {
		t.Errorf(
			"unexpected token usage: input=%d output=%d",
			response.InputTokens,
			response.OutputTokens,
		)
	}
}
404 page not found

func TestProviderUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		http.Error(w, "invalid API key", http.StatusUnauthorized)
	}))
	defer server.Close()

	provider := testHTTPProvider(server)

	_, err := provider.ListModels(
		context.Background(),
		"invalid-key",
	)

	if !errors.Is(err, ErrProviderUnauthorized) {
		t.Fatalf("expected ErrProviderUnauthorized, got %v", err)
	}
}

func TestProviderRejectsEmptyAPIKey(t *testing.T) {
	provider := testHTTPProvider(
		httptest.NewServer(http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			t.Error("server should not be called")
		})),
	)

	_, err := provider.ListModels(context.Background(), "")

	if !errors.Is(err, ErrProviderUnauthorized) {
		t.Fatalf("expected ErrProviderUnauthorized, got %v", err)
	}
}

func TestProviderRejectsInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer server.Close()

	provider := testHTTPProvider(server)

	_, err := provider.ListModels(
		context.Background(),
		"test-key",
	)

	if !errors.Is(err, ErrProviderResponse) {
		t.Fatalf("expected ErrProviderResponse, got %v", err)
	}
}

func TestProviderRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(strings.Repeat("x", maxProviderBody+1)))
	}))
	defer server.Close()

	provider := testHTTPProvider(server)

	_, err := provider.ListModels(
		context.Background(),
		"test-key",
	)

	if !errors.Is(err, ErrProviderResponse) {
		t.Fatalf("expected ErrProviderResponse, got %v", err)
	}
}
