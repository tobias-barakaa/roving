CREATE TABLE ai_provider_credentials (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider            text NOT NULL,
    encrypted_api_key   bytea NOT NULL,
    encryption_nonce    bytea NOT NULL,
    key_hint            text NOT NULL DEFAULT '',
    encryption_version smallint NOT NULL DEFAULT 1,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT ai_provider_credentials_provider_check
        CHECK (provider IN ('huggingface', 'openai')),

    CONSTRAINT ai_provider_credentials_user_provider_key
        UNIQUE (user_id, provider),

    CONSTRAINT ai_provider_credentials_nonce_length
        CHECK (octet_length(encryption_nonce) = 12),

    CONSTRAINT ai_provider_credentials_key_hint_length
        CHECK (char_length(key_hint) <= 8)
);

CREATE TABLE ai_user_preferences (
    user_id         uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    default_provider text,
    default_model    text,
    updated_at       timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT ai_user_preferences_provider_check
        CHECK (
            default_provider IS NULL
            OR default_provider IN ('huggingface', 'openai')
        ),

    CONSTRAINT ai_user_preferences_default_pair_check
        CHECK (
            (default_provider IS NULL AND default_model IS NULL)
            OR
            (default_provider IS NOT NULL AND default_model IS NOT NULL)
        )
);