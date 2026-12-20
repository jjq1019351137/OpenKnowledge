package server

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/openknowledge/openknowledge/internal/activity"
	"github.com/openknowledge/openknowledge/internal/attachment"
	"github.com/openknowledge/openknowledge/internal/backup"
	"github.com/openknowledge/openknowledge/internal/collection"
	"github.com/openknowledge/openknowledge/internal/config"
	"github.com/openknowledge/openknowledge/internal/db"
	"github.com/openknowledge/openknowledge/internal/device"
	"github.com/openknowledge/openknowledge/internal/document"
	"github.com/openknowledge/openknowledge/internal/export"
	"github.com/openknowledge/openknowledge/internal/relation"
	"github.com/openknowledge/openknowledge/internal/search"
	"github.com/openknowledge/openknowledge/internal/tag"
)

type Server struct {
	cfg         config.Config
	db          *sql.DB
	devices     *device.Store
	documents   *document.Store
	tags        *tag.Store
	relations   *relation.Store
	attachments *attachment.Store
	search      *search.Store
	collections   *collection.Store
	exports       *export.Service
	activityStats *activity.Store
	backups       *backup.Service
	mux           *http.ServeMux
	http          *http.Server
	version       string
}

func New(cfg config.Config, sqlDB *sql.DB, version string) *Server {
	act := activity.New(sqlDB)
	cols := collection.NewStore(sqlDB, act)
	s := &Server{
		cfg:           cfg,
		db:            sqlDB,
		devices:       device.NewStore(sqlDB),
		documents:     document.NewStore(sqlDB, cfg.VersionHistoryN, act),
		tags:          tag.NewStore(sqlDB, act),
		relations:     relation.NewStore(sqlDB, act),
		attachments:   attachment.NewStore(sqlDB, cfg, act),
		search:        search.NewStore(sqlDB),
		collections:   cols,
		exports:       export.NewService(cfg, sqlDB, cols, act),
		activityStats: activity.NewStore(sqlDB),
		backups:       backup.NewService(cfg, sqlDB),
		mux:           http.NewServeMux(),
		version:       version,
	}
	s.routes()
	s.http = &http.Server{
		Addr:              cfg.Addr(),
		Handler:           withCORS(withRequestID(s.spaHandler(s.mux))),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	auth := s.requireAuth
	s.mux.Handle("GET /api/v1/auth/me", auth(http.HandlerFunc(s.handleAuthMe)))
	s.mux.Handle("GET /api/v1/devices", auth(http.HandlerFunc(s.handleListDevices)))
	s.mux.Handle("GET /api/v1/devices/{id}", auth(http.HandlerFunc(s.handleGetDevice)))
	s.mux.Handle("PATCH /api/v1/devices/{id}", auth(http.HandlerFunc(s.handlePatchDevice)))
	s.mux.Handle("POST /api/v1/devices/{id}/revoke", auth(http.HandlerFunc(s.handleRevokeDevice)))
	// Key admin (owner requested Web manage): create returns plaintext once; revoke deletes access.
	s.mux.Handle("GET /api/v1/keys", auth(http.HandlerFunc(s.handleListKeys)))
	s.mux.Handle("POST /api/v1/keys", auth(http.HandlerFunc(s.handleCreateKey)))
	s.mux.Handle("POST /api/v1/keys/{id}/revoke", auth(http.HandlerFunc(s.handleRevokeKey)))
	s.mux.Handle("DELETE /api/v1/keys/{id}", auth(http.HandlerFunc(s.handleRevokeKey)))

	s.mux.Handle("GET /api/v1/documents", auth(http.HandlerFunc(s.handleListDocuments)))
	s.mux.Handle("POST /api/v1/documents", auth(http.HandlerFunc(s.handleCreateDocument)))
	s.mux.Handle("POST /api/v1/documents/upsert", auth(http.HandlerFunc(s.handleUpsertDocument)))
	s.mux.Handle("GET /api/v1/documents/by-title", auth(http.HandlerFunc(s.handleGetDocumentByTitle)))
	s.mux.Handle("GET /api/v1/documents/{id}", auth(http.HandlerFunc(s.handleGetDocument)))
	s.mux.Handle("PATCH /api/v1/documents/{id}", auth(http.HandlerFunc(s.handlePatchDocument)))
	s.mux.Handle("DELETE /api/v1/documents/{id}", auth(http.HandlerFunc(s.handleDeleteDocument)))
	s.mux.Handle("POST /api/v1/documents/{id}/favorite", auth(http.HandlerFunc(s.handleFavoriteDocument)))
	s.mux.Handle("DELETE /api/v1/documents/{id}/favorite", auth(http.HandlerFunc(s.handleUnfavoriteDocument)))
	s.mux.Handle("PUT /api/v1/documents/{id}/tags", auth(http.HandlerFunc(s.handlePutDocumentTags)))
	s.mux.Handle("GET /api/v1/documents/{id}/versions", auth(http.HandlerFunc(s.handleListVersions)))
	s.mux.Handle("GET /api/v1/documents/{id}/versions/{version_no}", auth(http.HandlerFunc(s.handleGetVersion)))
	s.mux.Handle("GET /api/v1/documents/{id}/relations", auth(http.HandlerFunc(s.handleDocumentRelations)))
	s.mux.Handle("POST /api/v1/documents/{id}/attachments", auth(http.HandlerFunc(s.handleUploadAttachment)))

	s.mux.Handle("GET /api/v1/tags", auth(http.HandlerFunc(s.handleListTags)))
	s.mux.Handle("GET /api/v1/tags/tree", auth(http.HandlerFunc(s.handleTagTree)))
	s.mux.Handle("POST /api/v1/tags", auth(http.HandlerFunc(s.handleCreateTag)))
	s.mux.Handle("PATCH /api/v1/tags/{id}", auth(http.HandlerFunc(s.handlePatchTag)))
	s.mux.Handle("DELETE /api/v1/tags/{id}", auth(http.HandlerFunc(s.handleDeleteTag)))
	s.mux.Handle("POST /api/v1/tags/{id}/move", auth(http.HandlerFunc(s.handleMoveTag)))

	s.mux.Handle("GET /api/v1/relations", auth(http.HandlerFunc(s.handleListRelations)))
	s.mux.Handle("POST /api/v1/relations", auth(http.HandlerFunc(s.handleCreateRelation)))
	s.mux.Handle("DELETE /api/v1/relations/{id}", auth(http.HandlerFunc(s.handleDeleteRelation)))

	s.mux.Handle("GET /api/v1/attachments/{id}", auth(http.HandlerFunc(s.handleGetAttachment)))
	s.mux.Handle("GET /api/v1/attachments/{id}/download", auth(http.HandlerFunc(s.handleDownloadAttachment)))
	s.mux.Handle("DELETE /api/v1/attachments/{id}", auth(http.HandlerFunc(s.handleDeleteAttachment)))

	s.mux.Handle("GET /api/v1/search", auth(http.HandlerFunc(s.handleSearch)))
	s.mux.Handle("POST /api/v1/search", auth(http.HandlerFunc(s.handleSearch)))

	s.mux.Handle("GET /api/v1/collections", auth(http.HandlerFunc(s.handleListCollections)))
	s.mux.Handle("POST /api/v1/collections", auth(http.HandlerFunc(s.handleCreateCollection)))
	s.mux.Handle("GET /api/v1/collections/{id}", auth(http.HandlerFunc(s.handleGetCollection)))
	s.mux.Handle("PATCH /api/v1/collections/{id}", auth(http.HandlerFunc(s.handlePatchCollection)))
	s.mux.Handle("DELETE /api/v1/collections/{id}", auth(http.HandlerFunc(s.handleDeleteCollection)))
	s.mux.Handle("PUT /api/v1/collections/{id}/items", auth(http.HandlerFunc(s.handlePutCollectionItems)))

	s.mux.Handle("POST /api/v1/exports/preview", auth(http.HandlerFunc(s.handleExportPreview)))
	s.mux.Handle("POST /api/v1/exports", auth(http.HandlerFunc(s.handleCreateExport)))
	s.mux.Handle("GET /api/v1/exports/{id}", auth(http.HandlerFunc(s.handleGetExport)))
	s.mux.Handle("GET /api/v1/exports/{id}/download", auth(http.HandlerFunc(s.handleDownloadExport)))

	s.mux.Handle("GET /api/v1/activity/heatmap", auth(http.HandlerFunc(s.handleActivityHeatmap)))
	s.mux.Handle("GET /api/v1/activity/summary", auth(http.HandlerFunc(s.handleActivitySummary)))
	s.mux.Handle("GET /api/v1/activity/logs", auth(http.HandlerFunc(s.handleActivityLogs)))

	s.mux.Handle("POST /api/v1/backup", auth(http.HandlerFunc(s.handleCreateBackup)))
	s.mux.Handle("GET /api/v1/backup", auth(http.HandlerFunc(s.handleListBackups)))
	s.mux.Handle("POST /api/v1/backup/verify", auth(http.HandlerFunc(s.handleVerifyBackup)))
}

func (s *Server) ListenAndServe() error {
	return s.http.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s *Server) Handler() http.Handler {
	return s.http.Handler
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	meta, err := db.ReadMeta(r.Context(), s.db)
	status := "ok"
	dbOK := true
	if err != nil {
		status = "degraded"
		dbOK = false
	}
	writeJSON(w, r, http.StatusOK, map[string]any{
		"status":  status,
		"version": s.version,
		"time":    time.Now().UTC().Format(time.RFC3339),
		"database": map[string]any{
			"ok":           dbOK,
			"journal_mode": meta.JournalMode,
			"foreign_keys": meta.ForeignKeys == 1,
		},
	})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	a, ok := authFrom(r)
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid API key")
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{
		"device": a.Device,
		"key": map[string]any{
			"id":         a.Key.ID,
			"key_prefix": a.Key.KeyPrefix,
			"status":     a.Key.Status,
			"created_at": a.Key.CreatedAt,
		},
	})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	items, err := s.devices.ListDevices(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list devices")
		return
	}
	if items == nil {
		items = []device.Device{}
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGetDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d, err := s.devices.GetDevice(r.Context(), id)
	if err == device.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Device not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get device")
		return
	}
	writeJSON(w, r, http.StatusOK, d)
}

func (s *Server) handlePatchDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "name is required")
		return
	}
	d, err := s.devices.RenameDevice(r.Context(), id, body.Name)
	if err == device.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Device not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update device")
		return
	}
	writeJSON(w, r, http.StatusOK, d)
}

func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.devices.RevokeDevice(r.Context(), id)
	if err == device.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Device not found")
		return
	}
	if err == device.ErrAlreadyRevoked {
		writeError(w, r, http.StatusConflict, "CONFLICT", "Device already revoked")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to revoke device")
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"revoked": true, "id": id})
}

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request) {
	items, err := s.devices.ListKeysDetailed(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list keys")
		return
	}
	if items == nil {
		items = []device.KeyListItem{}
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Device   string `json:"device"`
		Name     string `json:"name"`
		Platform string `json:"platform"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = strings.TrimSpace(body.Device)
	}
	if name == "" {
		name = "web-device"
	}
	platform := strings.TrimSpace(body.Platform)
	if platform == "" {
		platform = "web"
	}
	res, err := s.devices.Create(r.Context(), name, platform)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create key")
		return
	}
	// Plaintext shown once; never stored or logged in full.
	writeJSON(w, r, http.StatusCreated, map[string]any{
		"device":  res.Device,
		"key":     res.Key,
		"api_key": res.Plaintext,
		"message": "请立即保存 api_key，服务端不会再次显示明文",
	})
}

func (s *Server) handleRevokeKey(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.devices.RevokeKey(r.Context(), id)
	if err == device.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Key not found")
		return
	}
	if err == device.ErrAlreadyRevoked {
		writeError(w, r, http.StatusConflict, "CONFLICT", "Key already revoked")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to revoke key")
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"revoked": true, "id": id})
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	info, err := s.backups.Create(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Backup failed: "+err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, info)
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	items, err := s.backups.List()
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list backups")
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleVerifyBackup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BackupID string `json:"backup_id"`
	}
	_ = decodeJSON(r, &body)
	res, err := s.backups.Verify(r.Context(), body.BackupID)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, res)
}
