// internal/library/service.go
package library

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Service struct {
	repo  *Repository
	db    *pgxpool.Pool
	store Storage // nil when Backblaze is not configured
}

func NewService(repo *Repository, db *pgxpool.Pool, store Storage) *Service {
	return &Service{repo: repo, db: db, store: store}
}

func (s *Service) PublicURL(key string) string {
	if s.store == nil {
		return ""
	}
	return s.store.PublicURL(key)
}

// ---------- access ----------

// member returns the caller's role. Non-members get ErrNotFound (anti-enumeration).
func (s *Service) member(ctx context.Context, groupID, actorID string) (string, error) {
	if !uuidRe.MatchString(groupID) {
		return "", ErrNotFound
	}
	role, ok, err := s.repo.MemberRole(ctx, s.db, groupID, actorID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNotFound
	}
	return role, nil
}

func canManage(role string) bool {
	switch role {
	case "owner", "admin", "moderator":
		return true
	}
	return false
}

// RequireMember lets the handler reject outsiders before it reads a large upload.
func (s *Service) RequireMember(ctx context.Context, actorID, groupID string) error {
	_, err := s.member(ctx, groupID, actorID)
	return err
}

// ---------- upload ----------

type UploadInput struct {
	Title, Description, Author, Kind, FileName string
	Size                                       int64
	File                                       io.Reader
}

func (s *Service) Upload(ctx context.Context, actorID, groupID string, in UploadInput) (*Material, error) {
	if s.store == nil {
		return nil, ErrStorageNotConfigured
	}
	if _, err := s.member(ctx, groupID, actorID); err != nil {
		return nil, err
	}

	name := cleanFileName(in.FileName)
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = strings.TrimSuffix(name, filepath.Ext(name))
	}
	author := strings.TrimSpace(in.Author)
	desc := strings.TrimSpace(in.Description)
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "book"
	}
	switch {
	case title == "" || utf8.RuneCountInString(title) > 200:
		return nil, fmt.Errorf("%w: the title must be 1 to 200 characters", ErrInvalid)
	case utf8.RuneCountInString(author) > 200:
		return nil, fmt.Errorf("%w: the author must be at most 200 characters", ErrInvalid)
	case utf8.RuneCountInString(desc) > 2000:
		return nil, fmt.Errorf("%w: the description must be at most 2000 characters", ErrInvalid)
	case !kinds[kind]:
		return nil, fmt.Errorf("%w: unknown kind", ErrInvalid)
	case in.Size <= 0:
		return nil, fmt.Errorf("%w: the file is empty", ErrInvalid)
	case in.Size > MaxFileSize:
		return nil, ErrTooLarge
	}

	// A real PDF starts with "%PDF-". The extension and browser-reported type are not trusted.
	br := bufio.NewReaderSize(in.File, 4096)
	if head, err := br.Peek(5); err != nil || string(head) != "%PDF-" {
		return nil, fmt.Errorf("%w: that file is not a PDF", ErrInvalid)
	}

	key := fmt.Sprintf("groups/%s/%s.pdf", strings.ToLower(groupID), uuid.NewString())
	if err := s.store.Put(ctx, key, br, in.Size, "application/pdf"); err != nil {
		return nil, fmt.Errorf("store file: %w", err)
	}

	m := &Material{
		GroupID: groupID, AddedBy: actorID, Title: title, Kind: kind, Author: author,
		Description: desc, FileKey: key, FileName: name, FileSize: in.Size, ContentType: "application/pdf",
	}
	if err := s.repo.Insert(ctx, s.db, m); err != nil {
		s.dropObject(key) // don't leave an orphan file behind
		if IsCheckViolation(err) {
			return nil, fmt.Errorf("%w: value rejected by database constraints", ErrInvalid)
		}
		return nil, err
	}
	m.AddedByName = "" // filled by the next read; the handler uses the caller's own name
	return m, nil
}

func (s *Service) dropObject(key string) {
	if s.store == nil {
		return
	}
	if err := s.store.Delete(context.Background(), key); err != nil {
		log.Printf("library: could not remove object %s: %v", key, err)
	}
}

// ---------- read ----------

// List returns the group's PDFs and whether the caller may manage (delete) any of them.
func (s *Service) List(ctx context.Context, actorID string, f ListFilter) ([]Material, bool, error) {
	role, err := s.member(ctx, f.GroupID, actorID)
	if err != nil {
		return nil, false, err
	}
	f.Query = strings.TrimSpace(f.Query)
	if utf8.RuneCountInString(f.Query) > 100 {
		return nil, false, fmt.Errorf("%w: search text is too long", ErrInvalid)
	}
	if f.Kind != "" && !kinds[f.Kind] {
		return nil, false, fmt.Errorf("%w: unknown kind", ErrInvalid)
	}
	if f.Sort != "title" {
		f.Sort = "new"
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	rows, err := s.repo.List(ctx, s.db, f)
	return rows, canManage(role), err
}

func (s *Service) Get(ctx context.Context, actorID, groupID, id string) (*Material, bool, error) {
	role, err := s.member(ctx, groupID, actorID)
	if err != nil {
		return nil, false, err
	}
	if !uuidRe.MatchString(id) {
		return nil, false, ErrNotFound
	}
	m, err := s.repo.Get(ctx, s.db, groupID, id)
	return m, canManage(role), err
}

// Open returns the file bytes for a download.
func (s *Service) Open(ctx context.Context, actorID, groupID, id string) (*Material, io.ReadCloser, error) {
	if s.store == nil {
		return nil, nil, ErrStorageNotConfigured
	}
	m, _, err := s.Get(ctx, actorID, groupID, id)
	if err != nil {
		return nil, nil, err
	}
	rc, err := s.store.Get(ctx, m.FileKey)
	if err != nil {
		return nil, nil, fmt.Errorf("open file: %w", err)
	}
	return m, rc, nil
}

// ---------- change ----------

func (s *Service) Update(ctx context.Context, actorID, groupID, id string, req UpdateRequest) error {
	m, manage, err := s.Get(ctx, actorID, groupID, id)
	if err != nil {
		return err
	}
	if m.AddedBy != actorID && !manage {
		return ErrForbidden
	}
	f := UpdateFields{Title: trimPtr(req.Title), Author: trimPtr(req.Author), Description: trimPtr(req.Description), Kind: req.Kind}
	if f.Title != nil && (*f.Title == "" || utf8.RuneCountInString(*f.Title) > 200) {
		return fmt.Errorf("%w: the title must be 1 to 200 characters", ErrInvalid)
	}
	return s.repo.Update(ctx, s.db, groupID, id, f)
}

// Delete hides the material and removes the file. Uploader, or group owner/admin/moderator.
func (s *Service) Delete(ctx context.Context, actorID, groupID, id string) error {
	m, manage, err := s.Get(ctx, actorID, groupID, id)
	if err != nil {
		return err
	}
	if m.AddedBy != actorID && !manage {
		return ErrForbidden
	}
	if err := s.repo.Archive(ctx, s.db, groupID, id); err != nil {
		return err
	}
	s.dropObject(m.FileKey)
	return nil
}

// ---------- helpers ----------

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	return &t
}

// cleanFileName keeps only the base name, drops control characters and bounds the length.
func cleanFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		name = "document.pdf"
	}
	if r := []rune(name); len(r) > 255 {
		name = string(r[:255])
	}
	return name
}
