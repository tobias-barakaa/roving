package ai

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

type Service struct {
	repo   *Repository
	cipher *CredentialCipher
}

func NewService(repo *Repository, cipher *CredentialCipher) *Service {
	return &Service{
		repo:   repo,
		cipher: cipher,
	}
}

func validProvider(provider string) bool {
	switch provider {
	case ProviderHuggingFace, ProviderOpenAI:
		return true
	default:
		return false
	}
}

// SaveCredential validates and encrypts a user's provider API key.
func (s *Service) SaveCredential(
	ctx context.Context,
	userID, provider, apiKey string,
) error {
	provider = strings.TrimSpace(provider)
	apiKey = strings.TrimSpace(apiKey)

	if userID == "" || !validProvider(provider) {
		return ErrInvalid
	}
	if apiKey == "" || len(apiKey) > 4096 || !utf8.ValidString(apiKey) {
		return ErrInvalid
	}
	if s.cipher == nil {
		return errors.New("AI encryption is not configured")
	}

	encrypted, nonce, err := s.cipher.Encrypt([]byte(apiKey))
	if err != nil {
		return err
	}

	hint := apiKey
	if len(hint) > 8 {
		hint = hint[len(hint)-8:]
	}

	credential := &Credential{
		UserID:            userID,
		Provider:          provider,
		EncryptedAPIKey:   encrypted,
		EncryptionNonce:   nonce,
		KeyHint:           hint,
		EncryptionVersion: EncryptionVersion,
	}

	return s.repo.SaveCredential(ctx, credential)
}

// GetAPIKey decrypts a credential belonging to the specified user.
func (s *Service) GetAPIKey(
	ctx context.Context,
	userID, provider string,
) (string, error) {
	provider = strings.TrimSpace(provider)

	if userID == "" || !validProvider(provider) {
		return "", ErrInvalid
	}
	if s.cipher == nil {
		return "", errors.New("AI encryption is not configured")
	}

	credential, err := s.repo.GetCredential(ctx, userID, provider)
	if err != nil {
		return "", err
	}

	if credential.EncryptionVersion != EncryptionVersion {
		return "", errors.New("unsupported credential encryption version")
	}

	plaintext, err := s.cipher.Decrypt(
		credential.EncryptedAPIKey,
		credential.EncryptionNonce,
	)
	if err != nil {
		return "", err
	}
	defer clear(plaintext)

	return string(plaintext), nil
}

func (s *Service) ListCredentials(
	ctx context.Context,
	userID string,
) ([]CredentialStatus, error) {
	if userID == "" {
		return nil, ErrInvalid
	}
	return s.repo.ListCredentials(ctx, userID)
}

func (s *Service) DeleteCredential(
	ctx context.Context,
	userID, provider string,
) error {
	provider = strings.TrimSpace(provider)

	if userID == "" || !validProvider(provider) {
		return ErrInvalid
	}

	return s.repo.DeleteCredential(ctx, userID, provider)
}

func (s *Service) SavePreference(
	ctx context.Context,
	userID, provider, model string,
) error {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)

	if userID == "" {
		return ErrInvalid
	}

	// An empty provider and model clears the preference.
	if provider == "" && model == "" {
		return s.repo.SavePreference(ctx, &UserPreference{
			UserID: userID,
		})
	}

	if !validProvider(provider) || model == "" ||
		len(model) > 200 || !utf8.ValidString(model) {
		return ErrInvalid
	}

	// A default model cannot be selected without a saved provider key.
	if _, err := s.repo.GetCredential(ctx, userID, provider); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrInvalid
		}
		return err
	}

	return s.repo.SavePreference(ctx, &UserPreference{
		UserID:          userID,
		DefaultProvider: &provider,
		DefaultModel:    &model,
	})
}

func (s *Service) GetPreference(
	ctx context.Context,
	userID string,
) (*UserPreference, error) {
	if userID == "" {
		return nil, ErrInvalid
	}

	preference, err := s.repo.GetPreference(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		// No preference yet is a normal state.
		return &UserPreference{UserID: userID}, nil
	}
	return preference, err
}
