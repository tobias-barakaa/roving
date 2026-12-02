// internal/library/storage.go
package library

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Storage is where the PDF bytes live. The library only needs these four things,
// so another provider (or a fake in tests) can replace Backblaze without other changes.
type Storage interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	PublicURL(key string) string
}

type B2Config struct {
	Endpoint      string // e.g. s3.us-west-004.backblazeb2.com
	Region        string // optional: derived from Endpoint when empty
	KeyID         string
	AppKey        string
	Bucket        string
	PublicBaseURL string // URL prefix that serves the bucket publicly, no trailing slash
}

// B2Storage talks to Backblaze B2 through its S3-compatible API.
type B2Storage struct {
	client *minio.Client
	bucket string
	base   string
}

func NewB2Storage(c B2Config) (*B2Storage, error) {
	endpoint := strings.TrimRight(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(c.Endpoint), "https://"), "http://"), "/")
	if endpoint == "" || c.KeyID == "" || c.AppKey == "" || c.Bucket == "" || strings.TrimSpace(c.PublicBaseURL) == "" {
		return nil, errors.New("B2 storage needs endpoint, key id, application key, bucket and public base URL")
	}
	region := strings.TrimSpace(c.Region)
	if region == "" { // s3.<region>.backblazeb2.com
		parts := strings.Split(endpoint, ".")
		if len(parts) >= 4 && parts[0] == "s3" {
			region = parts[1]
		}
	}
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(c.KeyID, c.AppKey, ""),
		Secure: true,
		Region: region,
	})
	if err != nil {
		return nil, err
	}
	return &B2Storage{client: client, bucket: c.Bucket, base: strings.TrimRight(strings.TrimSpace(c.PublicBaseURL), "/")}, nil
}

func (s *B2Storage) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (s *B2Storage) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := obj.Stat(); err != nil { // surfaces "no such key" now, not mid-download
		_ = obj.Close()
		return nil, err
	}
	return obj, nil
}

func (s *B2Storage) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

func (s *B2Storage) PublicURL(key string) string { return s.base + "/" + key }
