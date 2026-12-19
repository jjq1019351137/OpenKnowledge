package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/openknowledge/openknowledge/internal/app"
	"github.com/openknowledge/openknowledge/internal/auth"
	"github.com/openknowledge/openknowledge/internal/config"
	"github.com/openknowledge/openknowledge/internal/db"
	"github.com/openknowledge/openknowledge/internal/device"
	"github.com/openknowledge/openknowledge/internal/server"
)

func TestSPAStaticServing(t *testing.T) {
	auth.HashCost = bcrypt.MinCost

	staticDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html>ok-spa</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir
	cfg.StaticDir = staticDir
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
	if _, err := device.NewStore(sqlDB).Create(context.Background(), "web", "web"); err != nil {
		t.Fatal(err)
	}
	srv := server.New(cfg, sqlDB, app.Version)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "ok-spa") {
		t.Fatalf("GET / => %d %s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	if rec2.Code != 200 || !strings.Contains(rec2.Body.String(), "console.log") {
		t.Fatalf("GET /app.js => %d %s", rec2.Code, rec2.Body.String())
	}

	rec3 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/setup", nil))
	if rec3.Code != 200 || !strings.Contains(rec3.Body.String(), "ok-spa") {
		t.Fatalf("SPA fallback /setup => %d %s", rec3.Code, rec3.Body.String())
	}

	rec4 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec4, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if rec4.Code != 200 {
		t.Fatalf("health => %d", rec4.Code)
	}
}
