package tag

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
	ErrConflict = errors.New("conflict")
)

type Tag struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	ParentID      *string `json:"parent_id"`
	SortOrder     int     `json:"sort_order"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	DocumentCount int     `json:"document_count"`
	Children      []*Tag  `json:"children,omitempty"`
}

type Store struct {
	db       *sql.DB
	activity *activity.Logger
}

func NewStore(db *sql.DB, act *activity.Logger) *Store {
	return &Store{db: db, activity: act}
}

func (s *Store) Create(ctx context.Context, name string, parentID *string, sortOrder int, deviceID string) (Tag, error) {
	if name == "" {
		return Tag{}, fmt.Errorf("%w: name required", ErrInvalid)
	}
	if parentID != nil && *parentID != "" {
		if _, err := s.Get(ctx, *parentID); err != nil {
			return Tag{}, err
		}
	} else {
		parentID = nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	t := Tag{
		ID:        uuid.NewString(),
		Name:      name,
		ParentID:  parentID,
		SortOrder: sortOrder,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO tags(id, name, parent_id, sort_order, created_at, updated_at) VALUES(?,?,?,?,?,?)`,
		t.ID, t.Name, nullStr(t.ParentID), t.SortOrder, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return Tag{}, err
	}
	s.activity.Log(ctx, deviceID, "tag.create", "tag", t.ID, map[string]any{"name": name})
	return s.Get(ctx, t.ID)
}

func (s *Store) Get(ctx context.Context, id string) (Tag, error) {
	var t Tag
	var parent sql.NullString
	err := s.db.QueryRowContext(ctx, `
SELECT id, name, parent_id, sort_order, created_at, updated_at,
  (SELECT COUNT(1) FROM document_tags dt WHERE dt.tag_id = tags.id)
FROM tags WHERE id = ?`, id).Scan(&t.ID, &t.Name, &parent, &t.SortOrder, &t.CreatedAt, &t.UpdatedAt, &t.DocumentCount)
	if errors.Is(err, sql.ErrNoRows) {
		return Tag{}, ErrNotFound
	}
	if err != nil {
		return Tag{}, err
	}
	if parent.Valid {
		t.ParentID = &parent.String
	}
	return t, nil
}

func (s *Store) List(ctx context.Context) ([]Tag, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, parent_id, sort_order, created_at, updated_at,
  (SELECT COUNT(1) FROM document_tags dt WHERE dt.tag_id = tags.id)
FROM tags ORDER BY sort_order ASC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tag
	for rows.Next() {
		var t Tag
		var parent sql.NullString
		if err := rows.Scan(&t.ID, &t.Name, &parent, &t.SortOrder, &t.CreatedAt, &t.UpdatedAt, &t.DocumentCount); err != nil {
			return nil, err
		}
		if parent.Valid {
			t.ParentID = &parent.String
		}
		out = append(out, t)
	}
	if out == nil {
		out = []Tag{}
	}
	return out, rows.Err()
}

func (s *Store) Tree(ctx context.Context) ([]*Tag, error) {
	items, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[string]*Tag{}
	for i := range items {
		t := items[i]
		cp := t
		cp.Children = []*Tag{}
		byID[t.ID] = &cp
	}
	var roots []*Tag
	for _, t := range byID {
		if t.ParentID == nil || *t.ParentID == "" {
			roots = append(roots, t)
			continue
		}
		if p, ok := byID[*t.ParentID]; ok {
			p.Children = append(p.Children, t)
		} else {
			roots = append(roots, t)
		}
	}
	if roots == nil {
		roots = []*Tag{}
	}
	return roots, nil
}

func (s *Store) Update(ctx context.Context, id, name string, sortOrder *int, deviceID string) (Tag, error) {
	cur, err := s.Get(ctx, id)
	if err != nil {
		return Tag{}, err
	}
	if name != "" {
		cur.Name = name
	}
	if sortOrder != nil {
		cur.SortOrder = *sortOrder
	}
	cur.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.ExecContext(ctx, `
UPDATE tags SET name=?, sort_order=?, updated_at=? WHERE id=?`, cur.Name, cur.SortOrder, cur.UpdatedAt, id)
	if err != nil {
		return Tag{}, err
	}
	s.activity.Log(ctx, deviceID, "tag.update", "tag", id, nil)
	return s.Get(ctx, id)
}

func (s *Store) Move(ctx context.Context, id string, newParentID *string, sortOrder *int, deviceID string) (Tag, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return Tag{}, err
	}
	if newParentID != nil && *newParentID != "" {
		if *newParentID == id {
			return Tag{}, fmt.Errorf("%w: cannot parent to self", ErrInvalid)
		}
		if _, err := s.Get(ctx, *newParentID); err != nil {
			return Tag{}, err
		}
		// prevent cycles
		cur := newParentID
		for cur != nil && *cur != "" {
			if *cur == id {
				return Tag{}, fmt.Errorf("%w: move would create cycle", ErrInvalid)
			}
			p, err := s.Get(ctx, *cur)
			if err != nil {
				return Tag{}, err
			}
			cur = p.ParentID
		}
	} else {
		newParentID = nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if sortOrder != nil {
		_, err := s.db.ExecContext(ctx, `UPDATE tags SET parent_id=?, sort_order=?, updated_at=? WHERE id=?`,
			nullStr(newParentID), *sortOrder, now, id)
		if err != nil {
			return Tag{}, err
		}
	} else {
		_, err := s.db.ExecContext(ctx, `UPDATE tags SET parent_id=?, updated_at=? WHERE id=?`,
			nullStr(newParentID), now, id)
		if err != nil {
			return Tag{}, err
		}
	}
	s.activity.Log(ctx, deviceID, "tag.move", "tag", id, map[string]any{"parent_id": newParentID})
	return s.Get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id, deviceID string) error {
	var children int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM tags WHERE parent_id = ?`, id).Scan(&children); err != nil {
		return err
	}
	if children > 0 {
		return fmt.Errorf("%w: tag has children", ErrConflict)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.activity.Log(ctx, deviceID, "tag.delete", "tag", id, nil)
	return nil
}

func nullStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
