package server

import (
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/openknowledge/openknowledge/internal/collection"
	"github.com/openknowledge/openknowledge/internal/export"
)

func (s *Server) handleListCollections(w http.ResponseWriter, r *http.Request) {
	items, err := s.collections.List(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateCollection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	c, err := s.collections.Create(r.Context(), body.Title, body.Description, deviceID(r))
	if err == collection.ErrInvalid {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusCreated, c)
}

func (s *Server) handleGetCollection(w http.ResponseWriter, r *http.Request) {
	c, err := s.collections.Get(r.Context(), r.PathValue("id"))
	if err == collection.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Collection not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	items, err := s.collections.ListItems(r.Context(), c.ID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"collection": c, "items": items})
}

func (s *Server) handlePatchCollection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Title == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "title required")
		return
	}
	c, err := s.collections.Update(r.Context(), r.PathValue("id"), body.Title, body.Description, deviceID(r))
	if err == collection.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Collection not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, c)
}

func (s *Server) handleDeleteCollection(w http.ResponseWriter, r *http.Request) {
	err := s.collections.Delete(r.Context(), r.PathValue("id"), deviceID(r))
	if err == collection.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Collection not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handlePutCollectionItems(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []collection.ItemInput `json:"items"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	items, err := s.collections.ReplaceItems(r.Context(), r.PathValue("id"), body.Items, deviceID(r))
	if err == collection.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Collection not found")
		return
	}
	if err == collection.ErrInvalid {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleExportPreview(w http.ResponseWriter, r *http.Request) {
	var req export.ExportRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	doc, err := s.exports.Preview(r.Context(), req)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, doc)
}

func (s *Server) handleCreateExport(w http.ResponseWriter, r *http.Request) {
	var req export.ExportRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	if req.Format == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "format required")
		return
	}
	task, err := s.exports.Export(r.Context(), req, deviceID(r))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, task)
}

func (s *Server) handleGetExport(w http.ResponseWriter, r *http.Request) {
	task, err := s.exports.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Export not found")
		return
	}
	writeJSON(w, r, http.StatusOK, task)
}

func (s *Server) handleDownloadExport(w http.ResponseWriter, r *http.Request) {
	task, err := s.exports.Get(r.Context(), r.PathValue("id"))
	if err != nil || task.Status != "succeeded" {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Export not ready")
		return
	}
	path, err := s.exports.AbsoluteFile(task)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "File missing")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(path)+`"`)
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = io.Copy(w, f)
}
