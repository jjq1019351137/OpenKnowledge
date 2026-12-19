package relation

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

var validTypes = map[string]bool{
	"related": true, "prerequisite": true, "follow_up": true,
	"same_project": true, "alternative": true, "supplement": true,
}

type Relation struct {
	ID             string `json:"id"`
	FromDocumentID string `json:"from_document_id"`
	ToDocumentID   string `json:"to_document_id"`
	RelationType   string `json:"relation_type"`
	CreatedAt      string `json:"created_at"`
}

type Store struct {
	db       *sql.DB
	activity *activity.Logger
}

func NewStore(db *sql.DB, act *activity.Logger) *Store {
	return &Store{db: db, activity: act}
}

func (s *Store) Create(ctx context.Context, fromID, toID, relType, deviceID string) (Relation, error) {
	if fromID == "" || toID == "" || fromID == toID {
		return Relation{}, fmt.Errorf("%w: invalid document ids", ErrInvalid)
	}
	if !validTypes[relType] {
		return Relation{}, fmt.Errorf("%w: invalid relation_type", ErrInvalid)
	}
	for _, id := range []string{fromID, toID} {
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM documents WHERE id = ?`, id).Scan(&n); err != nil {
			return Relation{}, err
		}
		if n == 0 {
			return Relation{}, fmt.Errorf("%w: document not found", ErrInvalid)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	r := Relation{
		ID:             uuid.NewString(),
		FromDocumentID: fromID,
		ToDocumentID:   toID,
		RelationType:   relType,
		CreatedAt:      now,
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO document_relations(id, from_document_id, to_document_id, relation_type, created_at)
VALUES(?,?,?,?,?)`, r.ID, r.FromDocumentID, r.ToDocumentID, r.RelationType, r.CreatedAt)
	if err != nil {
		return Relation{}, err
	}
	s.activity.Log(ctx, deviceID, "relation.create", "relation", r.ID, nil)
	return r, nil
}

func (s *Store) Delete(ctx context.Context, id, deviceID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM document_relations WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.activity.Log(ctx, deviceID, "relation.delete", "relation", id, nil)
	return nil
}

func (s *Store) ListForDocument(ctx context.Context, documentID string) (outgoing, incoming []Relation, err error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, from_document_id, to_document_id, relation_type, created_at
FROM document_relations
WHERE from_document_id = ? OR to_document_id = ?
ORDER BY created_at ASC`, documentID, documentID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	outgoing, incoming = []Relation{}, []Relation{}
	for rows.Next() {
		var r Relation
		if err := rows.Scan(&r.ID, &r.FromDocumentID, &r.ToDocumentID, &r.RelationType, &r.CreatedAt); err != nil {
			return nil, nil, err
		}
		if r.FromDocumentID == documentID {
			outgoing = append(outgoing, r)
		}
		if r.ToDocumentID == documentID {
			incoming = append(incoming, r)
		}
	}
	return outgoing, incoming, rows.Err()
}

func (s *Store) List(ctx context.Context) ([]Relation, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, from_document_id, to_document_id, relation_type, created_at
FROM document_relations ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Relation
	for rows.Next() {
		var r Relation
		if err := rows.Scan(&r.ID, &r.FromDocumentID, &r.ToDocumentID, &r.RelationType, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if out == nil {
		out = []Relation{}
	}
	return out, rows.Err()
}
