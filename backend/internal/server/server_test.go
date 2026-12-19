package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func testServer(t *testing.T) (*server.Server, string) {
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
	store := device.NewStore(sqlDB)
	created, err := store.Create(context.Background(), "test-device", "web")
	if err != nil {
		t.Fatal(err)
	}
	srv := server.New(cfg, sqlDB, app.Version)
	return srv, created.Plaintext
}

func TestHealthPublic(t *testing.T) {
	srv, _ := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthRequiredAndMe(t *testing.T) {
	srv, key := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req2.Header.Set("Authorization", "Bearer "+key)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", rec2.Code, rec2.Body.String())
	}
}

func TestInvalidKey(t *testing.T) {
	srv, _ := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	req.Header.Set("Authorization", "Bearer ok_thisisnotavalidkeyvalue1234567890")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestRevokeThenFail(t *testing.T) {
	srv, key := testServer(t)
	// list devices to get id
	req := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("list devices: %d %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Data struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Data.Items) == 0 {
		t.Fatal("no devices")
	}
	id := list.Data.Items[0].ID

	reqR := httptest.NewRequest(http.MethodPost, "/api/v1/devices/"+id+"/revoke", bytes.NewReader(nil))
	reqR.Header.Set("Authorization", "Bearer "+key)
	recR := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recR, reqR)
	if recR.Code != 200 {
		t.Fatalf("revoke: %d %s", recR.Code, recR.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req2.Header.Set("Authorization", "Bearer "+key)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != 401 {
		t.Fatalf("expected 401 after revoke, got %d", rec2.Code)
	}
}

func TestBackupCreateAndVerify(t *testing.T) {
	srv, key := testServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/backup", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("backup create: %d %s", rec.Code, rec.Body.String())
	}
	reqV := httptest.NewRequest(http.MethodPost, "/api/v1/backup/verify", bytes.NewBufferString(`{}`))
	reqV.Header.Set("Authorization", "Bearer "+key)
	reqV.Header.Set("Content-Type", "application/json")
	recV := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recV, reqV)
	if recV.Code != 200 {
		t.Fatalf("verify: %d %s", recV.Code, recV.Body.String())
	}
}
