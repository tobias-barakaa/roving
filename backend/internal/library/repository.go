// internal/library/repository.go
package library

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgxExecutor: satisfied by *pgxpool.Pool and pgx.Tx.
type pgxExecutor interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

const materialCols = `m.id::text, m.group_id::text, m.added_by::text, u.display_name,
        m.title, m.kind, m.author, m.description, m.file_key, m.file_name,
        m.file_size, m.content_type, m.created_at, m.updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanMaterial(row scanner) (Material, error) {
	var m Material
	err := row.Scan(&m.ID, &m.GroupID, &m.AddedBy, &m.AddedByName, &m.Title, &m.Kind, &m.Author,
		&m.Description, &m.FileKey, &m.FileName, &m.FileSize, &m.ContentType, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

// MemberRole returns the caller's role in the group; ok is false when they are not an active member.
// NOTE: assumes group_memberships has a `role` column (owner, admin, moderator, member).
func (r *Repository) MemberRole(ctx context.Context, ex pgxExecutor, groupID, userID string) (role string, ok bool, err error) {
	err = ex.QueryRow(ctx,
		`SELECT role FROM group_memberships
		  WHERE group_id = $1::uuid AND user_id = $2::uuid AND status = 'active'`,
		groupID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return role, true, nil
}

func (r *Repository) Insert(ctx context.Context, ex pgxExecutor, m *Material) error {
	return ex.QueryRow(ctx,
		`INSERT INTO reading_materials
		    (group_id, added_by, title, kind, author, description, unit,
		     file_key, file_name, file_size, content_type)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, 'pages', $7, $8, $9, $10)
		 RETURNING id::text, created_at, updated_at`,
		m.GroupID, m.AddedBy, m.Title, m.Kind, m.Author, m.Description,
		m.FileKey, m.FileName, m.FileSize, m.ContentType,
	).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
}

func (r *Repository) Get(ctx context.Context, ex pgxExecutor, groupID, id string) (*Material, error) {
	m, err := scanMaterial(ex.QueryRow(ctx,
		`SELECT `+materialCols+`
		   FROM reading_materials m JOIN users u ON u.id = m.added_by
		  WHERE m.id = $1::uuid AND m.group_id = $2::uuid
		    AND m.archived_at IS NULL AND m.file_key IS NOT NULL`, id, groupID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Repository) List(ctx context.Context, ex pgxExecutor, f ListFilter) ([]Material, error) {
	rows, err := ex.Query(ctx,
		`SELECT `+materialCols+`
		   FROM reading_materials m JOIN users u ON u.id = m.added_by
		  WHERE m.group_id = $1::uuid AND m.archived_at IS NULL AND m.file_key IS NOT NULL
		    AND ($2 = '' OR m.kind = $2)
		    AND ($3 = '' OR position(lower($3) in lower(m.title || ' ' || m.author || ' ' || m.description)) > 0)
		  ORDER BY CASE WHEN $4 = 'title' THEN lower(m.title) END ASC,
		           m.created_at DESC, m.id DESC
		  LIMIT $5 OFFSET $6`,
		f.GroupID, f.Kind, f.Query, f.Sort, normalizeLimit(f.Limit), f.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Material{}
	for rows.Next() {
		m, err := scanMaterial(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type UpdateFields struct {
	Title       *string
	Author      *string
	Description *string
	Kind        *string
}

func (r *Repository) Update(ctx context.Context, ex pgxExecutor, groupID, id string, f UpdateFields) error {
	tag, err := ex.Exec(ctx,
		`UPDATE reading_materials SET
		    title       = COALESCE($3, title),
		    author      = COALESCE($4, author),
		    description = COALESCE($5, description),
		    kind        = COALESCE($6, kind)
		  WHERE id = $1::uuid AND group_id = $2::uuid AND archived_at IS NULL AND file_key IS NOT NULL`,
		id, groupID, f.Title, f.Author, f.Description, f.Kind)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Archive hides the material (rows are never hard-deleted so progress and notes survive).
func (r *Repository) Archive(ctx context.Context, ex pgxExecutor, groupID, id string) error {
	tag, err := ex.Exec(ctx,
		`UPDATE reading_materials SET archived_at = now()
		  WHERE id = $1::uuid AND group_id = $2::uuid AND archived_at IS NULL AND file_key IS NOT NULL`,
		id, groupID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func normalizeLimit(n int) int {
	if n <= 0 {
		return 50
	}
	if n > 200 {
		return 200
	}
	return n
}

func IsCheckViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}
