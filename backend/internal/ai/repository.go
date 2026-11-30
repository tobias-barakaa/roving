package ai

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// SaveCredential inserts a credential or replaces the existing key
// for the same user and provider.
func (r *Repository) SaveCredential(ctx context.Context, credential *Credential) error {
	return r.db.QueryRow(ctx,
		`INSERT INTO ai_provider_credentials
		    (user_id, provider, encrypted_api_key, encryption_nonce,
		     key_hint, encryption_version)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6)
		 ON CONFLICT (user_id, provider)
		 DO UPDATE SET
		    encrypted_api_key = EXCLUDED.encrypted_api_key,
		    encryption_nonce = EXCLUDED.encryption_nonce,
		    key_hint = EXCLUDED.key_hint,
		    encryption_version = EXCLUDED.encryption_version,
		    updated_at = now()
		 RETURNING id::text, created_at, updated_at`,
		credential.UserID,
		credential.Provider,
		credential.EncryptedAPIKey,
		credential.EncryptionNonce,
		credential.KeyHint,
		credential.EncryptionVersion,
	).Scan(&credential.ID, &credential.CreatedAt, &credential.UpdatedAt)
}

// GetCredential retrieves encrypted credential data for server-side use.
// The caller must verify ownership by supplying the authenticated user ID.
func (r *Repository) GetCredential(
	ctx context.Context,
	userID, provider string,
) (*Credential, error) {
	var credential Credential

	err := r.db.QueryRow(ctx,
		`SELECT id::text, user_id::text, provider,
		        encrypted_api_key, encryption_nonce, key_hint,
		        encryption_version, created_at, updated_at
		   FROM ai_provider_credentials
		  WHERE user_id = $1::uuid AND provider = $2`,
		userID, provider,
	).Scan(
		&credential.ID,
		&credential.UserID,
		&credential.Provider,
		&credential.EncryptedAPIKey,
		&credential.EncryptionNonce,
		&credential.KeyHint,
		&credential.EncryptionVersion,
		&credential.CreatedAt,
		&credential.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return &credential, nil
}

// ListCredentials returns safe metadata only, never encrypted key material.
func (r *Repository) ListCredentials(
	ctx context.Context,
	userID string,
) ([]CredentialStatus, error) {
	rows, err := r.db.Query(ctx,
		`SELECT provider, key_hint, created_at, updated_at
		   FROM ai_provider_credentials
		  WHERE user_id = $1::uuid
		  ORDER BY provider`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CredentialStatus, 0)
	for rows.Next() {
		var item CredentialStatus
		if err := rows.Scan(
			&item.Provider,
			&item.KeyHint,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}

	return out, rows.Err()
}

func (r *Repository) DeleteCredential(
	ctx context.Context,
	userID, provider string,
) error {
	tag, err := r.db.Exec(ctx,
		`DELETE FROM ai_provider_credentials
		  WHERE user_id = $1::uuid AND provider = $2`,
		userID, provider,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SavePreference creates or updates the user's default provider and model.
// Both values must be nil together or non-nil together.
func (r *Repository) SavePreference(
	ctx context.Context,
	preference *UserPreference,
) error {
	return r.db.QueryRow(ctx,
		`INSERT INTO ai_user_preferences
		    (user_id, default_provider, default_model)
		 VALUES ($1::uuid, $2, $3)
		 ON CONFLICT (user_id)
		 DO UPDATE SET
		    default_provider = EXCLUDED.default_provider,
		    default_model = EXCLUDED.default_model,
		    updated_at = now()
		 RETURNING updated_at`,
		preference.UserID,
		preference.DefaultProvider,
		preference.DefaultModel,
	).Scan(&preference.UpdatedAt)
}

func (r *Repository) GetPreference(
	ctx context.Context,
	userID string,
) (*UserPreference, error) {
	var preference UserPreference
	var provider, model pgtype.Text

	err := r.db.QueryRow(ctx,
		`SELECT user_id::text, default_provider, default_model, updated_at
		   FROM ai_user_preferences
		  WHERE user_id = $1::uuid`,
		userID,
	).Scan(
		&preference.UserID,
		&provider,
		&model,
		&preference.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if provider.Valid {
		preference.DefaultProvider = &provider.String
	}
	if model.Valid {
		preference.DefaultModel = &model.String
	}

	return &preference, nil
}
