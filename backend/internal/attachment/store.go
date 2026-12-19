package attachment

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openknowledge/openknowledge/internal/activity"
	"github.com/openknowledge/openknowledge/internal/config"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid")
	ErrTooLarge = errors.New("too large")
)

type Attachment struct {
	ID           string  `json:"id"`
	DocumentID   string  `json:"document_id"`
	FileName     string  `json:"file_name"`
	StoredName   string  `json:"stored_name"`
	RelativePath string  `json:"relative_path"`
	MimeType     *string `json:"mime_type"`
	SizeBytes    int64   `json:"size_bytes"`
	ContentHash  string  `json:"content_hash"`
	Category     string  `json:"category"`
	CreatedAt    string  `json:"created_at"`
}

type Store struct {
	db       *sql.DB
	cfg      config.Config
	activity *activity.Logger
}

func NewStore(db *sql.DB, cfg config.Config, act *activity.Logger) *Store {
	return &Store{db: db, cfg: cfg, activity: act}
}

func (s *Store) Create(ctx context.Context, documentID, originalName string, r io.Reader, size int64, deviceID string) (Attachment, error) {
	if documentID == "" {
		return Attachment{}, fmt.Errorf("%w: document_id required", ErrInvalid)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM documents WHERE id = ?`, documentID).Scan(&n); err != nil {
		return Attachment{}, err
	}
	if n == 0 {
		return Attachment{}, fmt.Errorf("%w: document not found", ErrInvalid)
	}
	if size > s.cfg.MaxUploadBytes {
		return Attachment{}, ErrTooLarge
	}

	safeName := sanitizeFileName(originalName)
	ext := strings.ToLower(filepath.Ext(safeName))
	category := categorize(ext)
	id := uuid.NewString()
	stored := id + ext
	rel := filepath.ToSlash(filepath.Join(category, stored))
	abs := filepath.Join(s.cfg.AttachmentsDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return Attachment{}, err
	}

	f, err := os.OpenFile(abs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return Attachment{}, err
	}
	h := sha256.New()
	written, err := io.Copy(f, io.TeeReader(io.LimitReader(r, s.cfg.MaxUploadBytes+1), h))
	closeErr := f.Close()
	if err != nil {
		_ = os.Remove(abs)
		return Attachment{}, err
	}
	if closeErr != nil {
		_ = os.Remove(abs)
		return Attachment{}, closeErr
	}
	if written > s.cfg.MaxUploadBytes {
		_ = os.Remove(abs)
		return Attachment{}, ErrTooLarge
	}

	hash := hex.EncodeToString(h.Sum(nil))
	mimeType := mime.TypeByExtension(ext)
	now := time.Now().UTC().Format(time.RFC3339)
	att := Attachment{
		ID:           id,
		DocumentID:   documentID,
		FileName:     safeName,
		StoredName:   stored,
		RelativePath: rel,
		SizeBytes:    written,
		ContentHash:  hash,
		Category:     category,
		CreatedAt:    now,
	}
	if mimeType != "" {
		att.MimeType = &mimeType
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO attachments(id, document_id, file_name, stored_name, relative_path, mime_type, size_bytes, content_hash, category, created_at)
VALUES(?,?,?,?,?,?,?,?,?,?)`,
		att.ID, att.DocumentID, att.FileName, att.StoredName, att.RelativePath, nullStr(att.MimeType),
		att.SizeBytes, att.ContentHash, att.Category, att.CreatedAt)
	if err != nil {
		_ = os.Remove(abs)
		return Attachment{}, err
	}
	s.activity.Log(ctx, deviceID, "attachment.create", "attachment", att.ID, map[string]any{"document_id": documentID})
	return att, nil
}

func (s *Store) Get(ctx context.Context, id string) (Attachment, error) {
	var a Attachment
	var mime sql.NullString
	err := s.db.QueryRowContext(ctx, `
SELECT id, document_id, file_name, stored_name, relative_path, mime_type, size_bytes, content_hash, category, created_at
FROM attachments WHERE id = ?`, id).Scan(
		&a.ID, &a.DocumentID, &a.FileName, &a.StoredName, &a.RelativePath, &mime,
		&a.SizeBytes, &a.ContentHash, &a.Category, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	if err != nil {
		return Attachment{}, err
	}
	if mime.Valid {
		a.MimeType = &mime.String
	}
	return a, nil
}

func (s *Store) AbsolutePath(a Attachment) (string, error) {
	rel := filepath.Clean(filepath.FromSlash(a.RelativePath))
	if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%w: unsafe path", ErrInvalid)
	}
	abs := filepath.Join(s.cfg.AttachmentsDir, rel)
	absClean := filepath.Clean(abs)
	root := filepath.Clean(s.cfg.AttachmentsDir)
	if absClean != root && !strings.HasPrefix(absClean, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: path escape", ErrInvalid)
	}
	return absClean, nil
}

func (s *Store) Delete(ctx context.Context, id, deviceID string) error {
	a, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id); err != nil {
		return err
	}
	if p, err := s.AbsolutePath(a); err == nil {
		_ = os.Remove(p)
	}
	s.activity.Log(ctx, deviceID, "attachment.delete", "attachment", id, nil)
	return nil
}

func sanitizeFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return name
}

func categorize(ext string) string {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return "images"
	case ".pdf", ".doc", ".docx", ".ppt", ".pptx", ".xls", ".xlsx", ".txt", ".md":
		return "documents"
	case ".go", ".py", ".js", ".ts", ".java", ".c", ".cpp", ".rs", ".sh":
		return "code"
	default:
		return "other"
	}
}

func nullStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
