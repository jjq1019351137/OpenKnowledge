package export_test

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/openknowledge/openknowledge/internal/activity"
	"github.com/openknowledge/openknowledge/internal/collection"
	"github.com/openknowledge/openknowledge/internal/config"
	"github.com/openknowledge/openknowledge/internal/db"
	"github.com/openknowledge/openknowledge/internal/document"
	"github.com/openknowledge/openknowledge/internal/export"
)

func setup(t *testing.T) (*export.Service, *document.Store, *collection.Store) {
	t.Helper()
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
	docs := document.NewStore(sqlDB, 50, act)
	cols := collection.NewStore(sqlDB, act)
	svc := export.NewService(cfg, sqlDB, cols, act)
	return svc, docs, cols
}

func TestAssemblerOnceAllFormats(t *testing.T) {
	svc, docs, cols := setup(t)
	ctx := context.Background()
	d1, err := docs.Create(ctx, document.CreateInput{
		Title:             "Doc A",
		Type:              "markdown",
		RawContent:        "# Hello\n\n```go\npackage main\n```\n",
		NormalizedContent: "# Hello\n\n```go\npackage main\n```\n",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	d2, err := docs.Create(ctx, document.CreateInput{
		Title: "Doc B", Type: "plain_text", RawContent: "plain body", NormalizedContent: "plain body",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	col, err := cols.Create(ctx, "Pack", "", "")
	if err != nil {
		t.Fatal(err)
	}
	inc := true
	_, err = cols.ReplaceItems(ctx, col.ID, []collection.ItemInput{
		{DocumentID: d1.ID, SortOrder: 0, Included: &inc},
		{DocumentID: d2.ID, SortOrder: 1, Included: &inc},
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	preview, err := svc.Preview(ctx, export.ExportRequest{CollectionID: col.ID, Title: "Pack"})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Sections) != 2 {
		t.Fatalf("sections=%d", len(preview.Sections))
	}
	hasCode := false
	for _, sec := range preview.Sections {
		for _, b := range sec.Blocks {
			if b.Type == "code" && strings.Contains(b.Code, "package main") {
				hasCode = true
			}
		}
	}
	if !hasCode {
		t.Fatal("expected code block in intermediate doc")
	}

	for _, format := range []string{"markdown", "txt", "html", "json", "docx", "pdf", "pptx"} {
		task, err := svc.Export(ctx, export.ExportRequest{CollectionID: col.ID, Format: format}, "")
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if task.Status != "succeeded" {
			t.Fatalf("%s status=%s err=%v", format, task.Status, task.ErrorMessage)
		}
		path, err := svc.AbsoluteFile(task)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil || len(b) < 20 {
			t.Fatalf("%s empty file", format)
		}
		switch format {
		case "markdown":
			if !bytes.Contains(b, []byte("package main")) {
				t.Fatal("md missing code")
			}
		case "html":
			if !bytes.Contains(b, []byte("<pre><code>")) {
				t.Fatal("html missing code")
			}
		case "docx", "pptx":
			zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
			if err != nil {
				t.Fatalf("%s not zip: %v", format, err)
			}
			if len(zr.File) < 2 {
				t.Fatalf("%s too few zip entries", format)
			}
		case "pdf":
			if !bytes.HasPrefix(b, []byte("%PDF")) {
				t.Fatal("not pdf")
			}
		}
	}
}

func TestPDFChineseWhenSystemFontExists(t *testing.T) {
	svc, docs, cols := setup(t)
	ctx := context.Background()
	d, err := docs.Create(ctx, document.CreateInput{
		Title: "中文标题", Type: "markdown",
		RawContent: "你好世界 Docker", NormalizedContent: "你好世界 Docker",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	col, err := cols.Create(ctx, "中文导出", "", "")
	if err != nil {
		t.Fatal(err)
	}
	inc := true
	_, err = cols.ReplaceItems(ctx, col.ID, []collection.ItemInput{
		{DocumentID: d.ID, SortOrder: 0, Included: &inc},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	task, err := svc.Export(ctx, export.ExportRequest{CollectionID: col.ID, Format: "pdf", Title: "中文标题"}, "")
	if err != nil {
		t.Skipf("pdf export unavailable (no CJK font?): %v", err)
	}
	if task.Status != "succeeded" {
		t.Fatalf("status=%s err=%v", task.Status, task.ErrorMessage)
	}
	path, err := svc.AbsoluteFile(task)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(b, []byte("%PDF")) {
		t.Fatal("invalid pdf")
	}
	if len(b) < 1000 {
		t.Fatalf("pdf unexpectedly small: %d", len(b))
	}
}
