package device_test

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/openknowledge/openknowledge/internal/auth"
	"github.com/openknowledge/openknowledge/internal/config"
	"github.com/openknowledge/openknowledge/internal/db"
	"github.com/openknowledge/openknowledge/internal/device"
)

func setupStore(t *testing.T) *device.Store {
	t.Helper()
	auth.HashCost = bcrypt.MinCost
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir
	cfg.BusyTimeout = 5 * time.Second
	cfg.ResolvePaths()
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.Open(cfg.DatabasePath, cfg.BusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.MigrateUp(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	meta, err := db.ReadMeta(context.Background(), sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if meta.JournalMode != "wal" {
		t.Fatalf("expected wal, got %s", meta.JournalMode)
	}
	if meta.ForeignKeys != 1 {
		t.Fatalf("expected foreign_keys=1")
	}
	return device.NewStore(sqlDB)
}

func TestCreateAuthenticateRevoke(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()

	created, err := store.Create(ctx, "Windows-PC", "windows")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := store.Authenticate(ctx, created.Plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if auth.Device.Name != "Windows-PC" {
		t.Fatalf("name=%s", auth.Device.Name)
	}

	if err := store.RevokeKey(ctx, created.Key.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authenticate(ctx, created.Plaintext); err != device.ErrNotFound {
		t.Fatalf("expected ErrNotFound after revoke, got %v", err)
	}
}

func TestRotateInvalidatesOldKey(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()
	created, err := store.Create(ctx, "Mac", "macos")
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := store.RotateKey(ctx, created.Key.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authenticate(ctx, created.Plaintext); err != device.ErrNotFound {
		t.Fatalf("old key should fail: %v", err)
	}
	if _, err := store.Authenticate(ctx, rotated.Plaintext); err != nil {
		t.Fatal(err)
	}
}
