// internal/library/model.go
package library

import (
	"errors"
	"time"
)

var (
	ErrNotFound             = errors.New("not found")
	ErrInvalid              = errors.New("invalid request")
	ErrForbidden            = errors.New("forbidden")
	ErrTooLarge             = errors.New("file is too large")
	ErrStorageNotConfigured = errors.New("file storage is not configured")
)

// MaxFileSize is the largest PDF accepted (also enforced by the database).
const MaxFileSize = 50 << 20

// Kinds a library file can be filed under (a subset of reading_materials.kind).
var kinds = map[string]bool{"book": true, "article": true, "paper": true, "other": true}

// Material is a reading_materials row that has an uploaded file.
type Material struct {
	ID          string
	GroupID     string
	AddedBy     string
	AddedByName string
	Title       string
	Kind        string
	Author      string
	Description string
	FileKey     string
	FileName    string
	FileSize    int64
	ContentType string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ListFilter struct {
	GroupID string
	Query   string // case-insensitive substring over title, author and description
	Kind    string
	Sort    string // "new" (default) or "title"
	Limit   int
	Offset  int
}
