package export

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openknowledge/openknowledge/internal/activity"
	"github.com/openknowledge/openknowledge/internal/collection"
	"github.com/openknowledge/openknowledge/internal/config"
)

type Service struct {
	cfg        config.Config
	db         *sql.DB
	assembler  *Assembler
	collections *collection.Store
	activity   *activity.Logger
}

type Task struct {
	ID           string  `json:"id"`
	CollectionID *string `json:"collection_id"`
	Format       string  `json:"format"`
	Status       string  `json:"status"`
	OutputPath   *string `json:"output_path"`
	ErrorMessage *string `json:"error_message"`
	CreatedAt    string  `json:"created_at"`
	FinishedAt   *string `json:"finished_at"`
}

func NewService(cfg config.Config, db *sql.DB, cols *collection.Store, act *activity.Logger) *Service {
	return &Service{
		cfg:         cfg,
		db:          db,
		assembler:   NewAssembler(db),
		collections: cols,
		activity:    act,
	}
}

type ExportRequest struct {
	CollectionID string         `json:"collection_id"`
	Format       string         `json:"format"`
	Title        string         `json:"title"`
	Items        []AssembleItem `json:"items"` // optional override; else load from collection
}

func (s *Service) Preview(ctx context.Context, req ExportRequest) (IntermediateDocument, error) {
	in, err := s.buildInput(ctx, req)
	if err != nil {
		return IntermediateDocument{}, err
	}
	return s.assembler.Assemble(ctx, in)
}

func (s *Service) Export(ctx context.Context, req ExportRequest, deviceID string) (Task, error) {
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	var collID any
	if req.CollectionID != "" {
		collID = req.CollectionID
	}
	if _, err := s.db.ExecContext(ctx, `
INSERT INTO export_tasks(id, collection_id, format, status, created_at) VALUES(?,?,?,'running',?)`,
		id, collID, req.Format, now); err != nil {
		return Task{}, err
	}

	in, err := s.buildInput(ctx, req)
	if err != nil {
		return s.fail(ctx, id, err)
	}
	doc, err := s.assembler.Assemble(ctx, in)
	if err != nil {
		return s.fail(ctx, id, err)
	}
	rendered, err := Render(req.Format, doc)
	if err != nil {
		return s.fail(ctx, id, err)
	}

	dir := filepath.Join(s.cfg.ExportsDir, id)
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		return s.fail(ctx, id, err)
	}
	outFile := filepath.Join(dir, rendered.FileName)
	if err := os.WriteFile(outFile, rendered.Bytes, 0o644); err != nil {
		return s.fail(ctx, id, err)
	}
	// copy referenced assets best-effort
	for _, asset := range doc.Assets {
		src := filepath.Join(s.cfg.AttachmentsDir, filepath.FromSlash(asset.RelativePath))
		dst := filepath.Join(dir, "assets", filepath.Base(asset.RelativePath))
		if b, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(dst, b, 0o644)
		}
	}
	man, _ := json.MarshalIndent(map[string]any{
		"export_task_id": id,
		"format":         req.Format,
		"file":           rendered.FileName,
		"created_at":     now,
		"title":          doc.Title,
	}, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "manifest.json"), man, 0o644)

	rel := filepath.ToSlash(filepath.Join(id, rendered.FileName))
	fin := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `
UPDATE export_tasks SET status='succeeded', output_path=?, finished_at=? WHERE id=?`, rel, fin, id); err != nil {
		return s.fail(ctx, id, err)
	}
	s.activity.Log(ctx, deviceID, "export.run", "export_task", id, map[string]any{"format": req.Format})
	return s.Get(ctx, id)
}

func (s *Service) buildInput(ctx context.Context, req ExportRequest) (AssembleInput, error) {
	in := AssembleInput{Title: req.Title, Items: req.Items}
	if req.CollectionID != "" {
		id := req.CollectionID
		in.CollectionID = &id
		col, err := s.collections.Get(ctx, req.CollectionID)
		if err != nil {
			return AssembleInput{}, err
		}
		if in.Title == "" {
			in.Title = col.Title
		}
		if len(in.Items) == 0 {
			items, err := s.collections.ListItems(ctx, req.CollectionID)
			if err != nil {
				return AssembleInput{}, err
			}
			for _, it := range items {
				chapter := ""
				if it.ChapterTitle != nil {
					chapter = *it.ChapterTitle
				}
				in.Items = append(in.Items, AssembleItem{
					DocumentID: it.DocumentID, ChapterTitle: chapter,
					Included: it.Included, SortOrder: it.SortOrder,
				})
			}
		}
	}
	if len(in.Items) == 0 {
		return AssembleInput{}, fmt.Errorf("no items to export")
	}
	return in, nil
}

func (s *Service) fail(ctx context.Context, id string, err error) (Task, error) {
	msg := err.Error()
	fin := time.Now().UTC().Format(time.RFC3339)
	_, _ = s.db.ExecContext(ctx, `
UPDATE export_tasks SET status='failed', error_message=?, finished_at=? WHERE id=?`, msg, fin, id)
	t, _ := s.Get(ctx, id)
	return t, err
}

func (s *Service) Get(ctx context.Context, id string) (Task, error) {
	var t Task
	var coll, out, emsg, fin sql.NullString
	err := s.db.QueryRowContext(ctx, `
SELECT id, collection_id, format, status, output_path, error_message, created_at, finished_at
FROM export_tasks WHERE id = ?`, id).Scan(
		&t.ID, &coll, &t.Format, &t.Status, &out, &emsg, &t.CreatedAt, &fin)
	if err == sql.ErrNoRows {
		return Task{}, fmt.Errorf("not found")
	}
	if err != nil {
		return Task{}, err
	}
	if coll.Valid {
		t.CollectionID = &coll.String
	}
	if out.Valid {
		t.OutputPath = &out.String
	}
	if emsg.Valid {
		t.ErrorMessage = &emsg.String
	}
	if fin.Valid {
		t.FinishedAt = &fin.String
	}
	return t, nil
}

func (s *Service) AbsoluteFile(task Task) (string, error) {
	if task.OutputPath == nil || *task.OutputPath == "" {
		return "", fmt.Errorf("no output")
	}
	abs := filepath.Join(s.cfg.ExportsDir, filepath.FromSlash(*task.OutputPath))
	abs = filepath.Clean(abs)
	root := filepath.Clean(s.cfg.ExportsDir)
	if abs != root && !hasPrefixPath(abs, root) {
		return "", fmt.Errorf("path escape")
	}
	return abs, nil
}

func hasPrefixPath(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}
