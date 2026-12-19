package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openknowledge/openknowledge/internal/config"

	_ "modernc.org/sqlite"
)

type Service struct {
	cfg config.Config
	db  *sql.DB
}

type Info struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
	Path      string `json:"path"`
	DBFile    string `json:"db_file"`
	OK        bool   `json:"ok"`
}

type Manifest struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
	DBFile    string `json:"db_file"`
	Version   string `json:"schema_note"`
}

type VerifyResult struct {
	OK        bool   `json:"ok"`
	BackupID  string `json:"backup_id,omitempty"`
	Message   string `json:"message"`
	Integrity string `json:"integrity,omitempty"`
}

func NewService(cfg config.Config, db *sql.DB) *Service {
	return &Service{cfg: cfg, db: db}
}

// Create performs an online SQLite backup into backups/<id>/ and writes a manifest.
func (s *Service) Create(ctx context.Context) (Info, error) {
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	dir := filepath.Join(s.cfg.BackupsDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Info{}, err
	}
	destDB := filepath.Join(dir, "knowledge.db")

	if err := vacuumInto(ctx, s.db, destDB); err != nil {
		_ = os.RemoveAll(dir)
		return Info{}, err
	}

	attDest := filepath.Join(dir, "attachments")
	if err := copyDir(s.cfg.AttachmentsDir, attDest); err != nil {
		_ = os.RemoveAll(dir)
		return Info{}, fmt.Errorf("copy attachments: %w", err)
	}

	man := Manifest{
		ID:        id,
		CreatedAt: now,
		DBFile:    "knowledge.db",
		Version:   "phase1",
	}
	mb, _ := json.MarshalIndent(man, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), mb, 0o644); err != nil {
		_ = os.RemoveAll(dir)
		return Info{}, err
	}

	_ = s.prune()
	return Info{ID: id, CreatedAt: now, Path: dir, DBFile: destDB, OK: true}, nil
}

func (s *Service) List() ([]Info, error) {
	entries, err := os.ReadDir(s.cfg.BackupsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Info{}, nil
		}
		return nil, err
	}
	var out []Info
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(s.cfg.BackupsDir, e.Name())
		b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err != nil {
			continue
		}
		var man Manifest
		if err := json.Unmarshal(b, &man); err != nil {
			continue
		}
		out = append(out, Info{
			ID:        man.ID,
			CreatedAt: man.CreatedAt,
			Path:      dir,
			DBFile:    filepath.Join(dir, man.DBFile),
			OK:        true,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

// Verify checks a backup by id, or the live database when backupID is empty.
func (s *Service) Verify(ctx context.Context, backupID string) (VerifyResult, error) {
	if backupID == "" {
		var result string
		if err := s.db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
			return VerifyResult{}, err
		}
		return VerifyResult{OK: result == "ok", Message: "live database integrity_check", Integrity: result}, nil
	}
	dir := filepath.Join(s.cfg.BackupsDir, backupID)
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		return VerifyResult{}, fmt.Errorf("backup not found")
	}
	dbPath := filepath.Join(dir, "knowledge.db")
	checkDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return VerifyResult{OK: false, BackupID: backupID, Message: err.Error()}, nil
	}
	defer checkDB.Close()
	var result string
	if err := checkDB.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return VerifyResult{OK: false, BackupID: backupID, Message: err.Error()}, nil
	}
	return VerifyResult{
		OK:        result == "ok",
		BackupID:  backupID,
		Message:   "backup integrity_check",
		Integrity: result,
	}, nil
}

func (s *Service) prune() error {
	items, err := s.List()
	if err != nil {
		return err
	}
	if s.cfg.BackupRetain <= 0 || len(items) <= s.cfg.BackupRetain {
		return nil
	}
	for _, item := range items[s.cfg.BackupRetain:] {
		_ = os.RemoveAll(item.Path)
	}
	return nil
}

func vacuumInto(ctx context.Context, src *sql.DB, dest string) error {
	_ = os.Remove(dest)
	q := fmt.Sprintf("VACUUM INTO %s", sqliteQuote(dest))
	_, err := src.ExecContext(ctx, q)
	return err
}

func sqliteQuote(path string) string {
	p := filepath.ToSlash(path)
	return "'" + strings.ReplaceAll(p, "'", "''") + "'"
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
