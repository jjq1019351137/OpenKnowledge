package collection

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/openknowledge/openknowledge/internal/activity"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid")
)

type Collection struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

type Item struct {
	ID           string  `json:"id"`
	CollectionID string  `json:"collection_id"`
	DocumentID   string  `json:"document_id"`
	SortOrder    int     `json:"sort_order"`
	ChapterTitle *string `json:"chapter_title"`
	Included     bool    `json:"included"`
}

type Store struct {
	db       *sql.DB
	activity *activity.Logger
}

func NewStore(db *sql.DB, act *activity.Logger) *Store {
	return &Store{db: db, activity: act}
}

func (s *Store) Create(ctx context.Context, title, description, deviceID string) (Collection, error) {
	if title == "" {
		return Collection{}, fmt.Errorf("%w: title required", ErrInvalid)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	c := Collection{ID: uuid.NewString(), Title: title, Description: description, CreatedAt: now, UpdatedAt: now}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO collections(id, title, description, created_at, updated_at) VALUES(?,?,?,?,?)`,
		c.ID, c.Title, c.Description, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return Collection{}, err
	}
	s.activity.Log(ctx, deviceID, "collection.create", "collection", c.ID, nil)
	return c, nil
}

func (s *Store) List(ctx context.Context) ([]Collection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, description, created_at, updated_at FROM collections ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Collection
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if out == nil {
		out = []Collection{}
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, id string) (Collection, error) {
	var c Collection
	err := s.db.QueryRowContext(ctx, `SELECT id, title, description, created_at, updated_at FROM collections WHERE id = ?`, id).
		Scan(&c.ID, &c.Title, &c.Description, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Collection{}, ErrNotFound
	}
	return c, err
}

func (s *Store) Update(ctx context.Context, id, title, description, deviceID string) (Collection, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `UPDATE collections SET title=?, description=?, updated_at=? WHERE id=?`, title, description, now, id)
	if err != nil {
		return Collection{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return Collection{}, ErrNotFound
	}
	s.activity.Log(ctx, deviceID, "collection.update", "collection", id, nil)
	return s.Get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id, deviceID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM collections WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.activity.Log(ctx, deviceID, "collection.delete", "collection", id, nil)
	return nil
}

func (s *Store) ListItems(ctx context.Context, collectionID string) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, collection_id, document_id, sort_order, chapter_title, included
FROM collection_items WHERE collection_id = ? ORDER BY sort_order ASC`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		var ch sql.NullString
		var inc int
		if err := rows.Scan(&it.ID, &it.CollectionID, &it.DocumentID, &it.SortOrder, &ch, &inc); err != nil {
			return nil, err
		}
		if ch.Valid {
			it.ChapterTitle = &ch.String
		}
		it.Included = inc == 1
		out = append(out, it)
	}
	if out == nil {
		out = []Item{}
	}
	return out, rows.Err()
}

type ItemInput struct {
	DocumentID   string  `json:"document_id"`
	SortOrder    int     `json:"sort_order"`
	ChapterTitle *string `json:"chapter_title"`
	Included     *bool   `json:"included"`
}

func (s *Store) ReplaceItems(ctx context.Context, collectionID string, items []ItemInput, deviceID string) ([]Item, error) {
	if _, err := s.Get(ctx, collectionID); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM collection_items WHERE collection_id = ?`, collectionID); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, in := range items {
		if in.DocumentID == "" {
			return nil, fmt.Errorf("%w: document_id required", ErrInvalid)
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM documents WHERE id = ?`, in.DocumentID).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, fmt.Errorf("%w: document not found", ErrInvalid)
		}
		inc := 1
		if in.Included != nil && !*in.Included {
			inc = 0
		}
		var ch any
		if in.ChapterTitle != nil {
			ch = *in.ChapterTitle
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO collection_items(id, collection_id, document_id, sort_order, chapter_title, included)
VALUES(?,?,?,?,?,?)`, uuid.NewString(), collectionID, in.DocumentID, in.SortOrder, ch, inc); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE collections SET updated_at=? WHERE id=?`, now, collectionID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.activity.Log(ctx, deviceID, "collection.organize", "collection", collectionID, nil)
	return s.ListItems(ctx, collectionID)
}
