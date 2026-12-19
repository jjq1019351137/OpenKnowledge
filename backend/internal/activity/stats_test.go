package activity_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/openknowledge/openknowledge/internal/activity"
	"github.com/openknowledge/openknowledge/internal/config"
	"github.com/openknowledge/openknowledge/internal/db"
)

func TestHeatmapSummaryStreakFromRealLogs(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.ResolvePaths()
	_ = cfg.EnsureDirs()
	sqlDB, err := db.Open(cfg.DatabasePath, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.MigrateUp(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}

	logger := activity.New(sqlDB)
	store := activity.NewStore(sqlDB)
	ctx := context.Background()

	// Insert deterministic timestamps via SQL for streak math.
	now := time.Now().UTC()
	d0 := now.Format("2006-01-02") + "T10:00:00Z"
	d1 := now.AddDate(0, 0, -1).Format("2006-01-02") + "T10:00:00Z"
	d2 := now.AddDate(0, 0, -2).Format("2006-01-02") + "T10:00:00Z"
	for i, ts := range []string{d0, d1, d2} {
		_, err := sqlDB.Exec(`
INSERT INTO activity_logs(id, device_id, action, entity_type, entity_id, metadata_json, created_at)
VALUES(?,?,?,?,?,?,?)`, fmt.Sprintf("log-%d", i), nil, "document.create", "document", "d1", nil, ts)
		if err != nil {
			t.Fatal(err)
		}
	}
	logger.Log(ctx, "", "export.run", "export_task", "e1", nil)
	logger.Log(ctx, "", "attachment.create", "attachment", "a1", nil)
	logger.Log(ctx, "", "tag.move", "tag", "t1", nil)

	year := now.Year()
	hm, err := store.Heatmap(ctx, year)
	if err != nil {
		t.Fatal(err)
	}
	if hm.Total < 3 {
		t.Fatalf("heatmap total=%d", hm.Total)
	}
	found := false
	for _, day := range hm.Days {
		if day.Date == now.Format("2006-01-02") && day.Total > 0 {
			found = true
			if day.ByCat[activity.CatDocumentCreate] < 1 && day.ByCat[activity.CatExport] < 1 {
				// today has at least logger inserts
			}
		}
	}
	if !found {
		t.Fatal("expected today activity in heatmap")
	}

	sum, err := store.Summary(ctx, now.AddDate(0, 0, -7).Format("2006-01-02"), now.Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	if sum.DocumentCreates < 3 {
		t.Fatalf("creates=%d", sum.DocumentCreates)
	}
	if sum.CurrentStreak < 3 {
		t.Fatalf("current_streak=%d want >=3", sum.CurrentStreak)
	}
	if sum.LongestStreak < 3 {
		t.Fatalf("longest=%d", sum.LongestStreak)
	}
	if sum.ExportCount < 1 || sum.AttachmentCreates < 1 || sum.OrganizeCount < 1 {
		t.Fatalf("category counts: %+v", sum.ByCategory)
	}

	logs, total, err := store.ListLogs(ctx, 1, 10, "")
	if err != nil {
		t.Fatal(err)
	}
	if total < 6 || len(logs) == 0 {
		t.Fatalf("logs total=%d len=%d", total, len(logs))
	}
}

func TestCategorize(t *testing.T) {
	if activity.Categorize("document.create") != activity.CatDocumentCreate {
		t.Fatal()
	}
	if activity.Categorize("collection.organize") != activity.CatOrganize {
		t.Fatal()
	}
}
