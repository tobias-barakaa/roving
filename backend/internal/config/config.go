package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"time"
)

// B2 holds the Backblaze B2 settings for the PDF library. All five must be set to enable uploads.
type B2 struct {
	Endpoint      string // B2_ENDPOINT, e.g. s3.us-west-004.backblazeb2.com
	Region        string // B2_REGION (optional; derived from the endpoint)
	KeyID         string // B2_KEY_ID
	AppKey        string // B2_APP_KEY
	Bucket        string // B2_BUCKET
	PublicBaseURL string // B2_PUBLIC_BASE_URL, e.g. https://f004.backblazeb2.com/file/my-bucket
}

// Configured reports whether every required B2 value is present.
func (b B2) Configured() bool {
	return b.Endpoint != "" && b.KeyID != "" && b.AppKey != "" && b.Bucket != "" && b.PublicBaseURL != ""
}

type Config struct {
	Env                  string
	FrontendOrigin       string
	CookieSecure         bool
	ResendAPIKey         string
	MailFrom             string
	RequireVerifiedEmail bool
	SessionTTL           time.Duration
	SessionIdleTTL       time.Duration

	// AIEncryptionKey is a 32-byte key used to encrypt provider credentials.
	AIEncryptionKey []byte

	// B2 is the object storage for the PDF library.
	B2 B2
}

func Load() (*Config, error) {
	c := &Config{
		Env:                  get("APP_ENV", "development"),
		FrontendOrigin:       strings.TrimRight(get("FRONTEND_ORIGIN", "http://localhost:4321"), "/"),
		ResendAPIKey:         strings.TrimSpace(os.Getenv("RESEND_API_KEY")),
		MailFrom:             get("MAIL_FROM", "Rovingr <onboarding@resend.dev>"),
		RequireVerifiedEmail: get("REQUIRE_VERIFIED_EMAIL", "false") == "true",
		SessionTTL:           30 * 24 * time.Hour,
		SessionIdleTTL:       7 * 24 * time.Hour,
		B2: B2{
			Endpoint:      get("B2_ENDPOINT", ""),
			Region:        get("B2_REGION", ""),
			KeyID:         get("B2_KEY_ID", ""),
			AppKey:        get("B2_APP_KEY", ""),
			Bucket:        get("B2_BUCKET", ""),
			PublicBaseURL: strings.TrimRight(get("B2_PUBLIC_BASE_URL", ""), "/"),
		},
	}

	c.CookieSecure = c.Env == "production"

	if c.Env == "production" && !strings.HasPrefix(c.FrontendOrigin, "https://") {
		return nil, fmt.Errorf("FRONTEND_ORIGIN must be https in production")
	}

	encodedKey := strings.TrimSpace(os.Getenv("AI_ENCRYPTION_KEY"))
	if encodedKey != "" {
		key, err := base64.StdEncoding.DecodeString(encodedKey)
		if err != nil {
			return nil, fmt.Errorf("AI_ENCRYPTION_KEY must be valid base64")
		}
		if len(key) != 32 {
			return nil, fmt.Errorf("AI_ENCRYPTION_KEY must decode to exactly 32 bytes")
		}
		c.AIEncryptionKey = key
	}

	return c, nil
}

func get(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
