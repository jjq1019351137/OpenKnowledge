package server

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/openknowledge/openknowledge/internal/attachment"
	"github.com/openknowledge/openknowledge/internal/relation"
	"github.com/openknowledge/openknowledge/internal/search"
)

func (s *Server) handleListRelations(w http.ResponseWriter, r *http.Request) {
	items, err := s.relations.List(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateRelation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FromDocumentID string `json:"from_document_id"`
		ToDocumentID   string `json:"to_document_id"`
		RelationType   string `json:"relation_type"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	rel, err := s.relations.Create(r.Context(), body.FromDocumentID, body.ToDocumentID, body.RelationType, deviceID(r))
	if err == relation.ErrInvalid {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusCreated, rel)
}

func (s *Server) handleDeleteRelation(w http.ResponseWriter, r *http.Request) {
	err := s.relations.Delete(r.Context(), r.PathValue("id"), deviceID(r))
	if err == relation.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Relation not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleDocumentRelations(w http.ResponseWriter, r *http.Request) {
	out, in, err := s.relations.ListForDocument(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"outgoing": out, "incoming": in})
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes+1024)
	if err := r.ParseMultipartForm(s.cfg.MaxUploadBytes); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid multipart form")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "file is required")
		return
	}
	defer file.Close()
	att, err := s.attachments.Create(r.Context(), r.PathValue("id"), hdr.Filename, file, hdr.Size, deviceID(r))
	if err == attachment.ErrTooLarge {
		writeError(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "File too large")
		return
	}
	if err == attachment.ErrInvalid {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusCreated, att)
}

func (s *Server) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	att, err := s.attachments.Get(r.Context(), r.PathValue("id"))
	if err == attachment.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Attachment not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, att)
}

func (s *Server) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	att, err := s.attachments.Get(r.Context(), r.PathValue("id"))
	if err == attachment.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Attachment not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	path, err := s.attachments.AbsolutePath(att)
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
	if att.MimeType != nil {
		w.Header().Set("Content-Type", *att.MimeType)
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+att.FileName+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(att.SizeBytes, 10))
	_, _ = io.Copy(w, f)
}

func (s *Server) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	err := s.attachments.Delete(r.Context(), r.PathValue("id"), deviceID(r))
	if err == attachment.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Attachment not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	var q search.Query
	if r.Method == http.MethodGet {
		q.Query = r.URL.Query().Get("query")
		q.Scope = r.URL.Query().Get("scope")
		q.Sort = r.URL.Query().Get("sort")
		q.SourcePlatform = r.URL.Query().Get("source_platform")
		q.Page, _ = strconv.Atoi(r.URL.Query().Get("page"))
		q.PageSize, _ = strconv.Atoi(r.URL.Query().Get("page_size"))
		if v := r.URL.Query().Get("is_favorite"); v != "" {
			b := v == "1" || v == "true"
			q.IsFavorite = &b
		}
	} else {
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&q); err != nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
			return
		}
	}
	res, err := s.search.Search(r.Context(), q)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, res)
}
