package document_test

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/openknowledge/openknowledge/internal/activity"
	"github.com/openknowledge/openknowledge/internal/auth"
	"github.com/openknowledge/openknowledge/internal/config"
	"github.com/openknowledge/openknowledge/internal/db"
	"github.com/openknowledge/openknowledge/internal/document"
	"github.com/openknowledge/openknowledge/internal/tag"
)

func setup(t *testing.T) (*document.Store, *tag.Store) {
	t.Helper()
	auth.HashCost = bcrypt.MinCost
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.ResolvePaths()
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.Open(cfg.DatabasePath, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.MigrateUp(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	act := activity.New(sqlDB)
	return document.NewStore(sqlDB, 50, act), tag.NewStore(sqlDB, act)
}

func TestCRUDMixedAndVersions(t *testing.T) {
	docs, tags := setup(t)
	ctx := context.Background()
	tg, err := tags.Create(ctx, "Linux", nil, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	raw := "# hello\n```go\npackage main\n```\n![img](a.png)"
	doc, err := docs.Create(ctx, document.CreateInput{
		Title: "mixed GPT answer", Type: "mixed",
		RawContent: raw, NormalizedContent: raw,
		TagIDs: []string{tg.ID},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if doc.RawContent != raw {
		t.Fatal("raw content mutated")
	}
	if len(doc.TagIDs) != 1 {
		t.Fatalf("tags=%v", doc.TagIDs)
	}

	updated, err := docs.Update(ctx, doc.ID, document.UpdateInput{
		Title: strPtr("mixed GPT answer v2"),
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "mixed GPT answer v2" {
		t.Fatal(updated.Title)
	}
	vers, err := docs.ListVersions(ctx, doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(vers) != 1 {
		t.Fatalf("expected 1 version snapshot, got %d", len(vers))
	}
	if vers[0].Title != "mixed GPT answer" {
		t.Fatalf("snapshot title=%s", vers[0].Title)
	}

	if err := docs.Delete(ctx, doc.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Get(ctx, doc.ID); err != document.ErrNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}

func strPtr(s string) *string { return &s }
