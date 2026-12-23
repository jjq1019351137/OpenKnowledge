package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/openknowledge/openknowledge/internal/document"
)

func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	f := document.ListFilter{
		Type:           r.URL.Query().Get("type"),
		TagID:          r.URL.Query().Get("tag_id"),
		SourcePlatform: r.URL.Query().Get("source_platform"),
		Query:          r.URL.Query().Get("q"),
		Sort:           r.URL.Query().Get("sort"),
		Order:          r.URL.Query().Get("order"),
	}
	if v := r.URL.Query().Get("is_favorite"); v != "" {
		b := v == "1" || v == "true"
		f.IsFavorite = &b
	}
	if v := r.URL.Query().Get("title_mark"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.TitleMark = &n
		}
	}
	if v := r.URL.Query().Get("content_mark"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.ContentMark = &n
		}
	}
	f.Page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	f.PageSize, _ = strconv.Atoi(r.URL.Query().Get("page_size"))
	items, total, err := s.documents.List(r.Context(), f)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list documents")
		return
	}
	page := f.Page
	if page < 1 {
		page = 1
	}
	size := f.PageSize
	if size < 1 {
		size = 20
	}
	pages := 0
	if total > 0 {
		pages = (total + size - 1) / size
	}
	writeJSON(w, r, http.StatusOK, map[string]any{
		"items": items,
		"pagination": map[string]any{
			"page": page, "page_size": size, "total": total, "total_pages": pages,
		},
	})
}

func parseCreateBody(r *http.Request) (document.CreateInput, error) {
	var body struct {
		Title                string   `json:"title"`
		Type                 string   `json:"type"`
		RawContent           string   `json:"raw_content"`
		NormalizedContent    string   `json:"normalized_content"`
		Summary              string   `json:"summary"`
		SourcePlatform       *string  `json:"source_platform"`
		SourceConversationID *string  `json:"source_conversation_id"`
		SourceURL            *string  `json:"source_url"`
		SourceTime           *string  `json:"source_time"`
		IsFavorite           bool     `json:"is_favorite"`
		TitleMark            int      `json:"title_mark"`
		ContentMark          int      `json:"content_mark"`
		TagIDs               []string `json:"tag_ids"`
		ContentKind          string   `json:"content_kind"` // auto|text|code
	}
	if err := decodeJSON(r, &body); err != nil {
		return document.CreateInput{}, err
	}
	if body.Type == "" {
		body.Type = "markdown"
	}
	if body.ContentKind == "" {
		body.ContentKind = "auto"
	}
	return document.CreateInput{
		Title: body.Title, Type: body.Type, RawContent: body.RawContent,
		NormalizedContent: body.NormalizedContent, Summary: body.Summary,
		SourcePlatform: body.SourcePlatform, SourceConversationID: body.SourceConversationID,
		SourceURL: body.SourceURL, SourceTime: body.SourceTime,
		IsFavorite: body.IsFavorite, TitleMark: body.TitleMark, ContentMark: body.ContentMark,
		TagIDs: body.TagIDs, ContentKind: body.ContentKind,
	}, nil
}

func (s *Server) handleCreateDocument(w http.ResponseWriter, r *http.Request) {
	in, err := parseCreateBody(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	doc, err := s.documents.Create(r.Context(), in, deviceID(r))
	if errors.Is(err, document.ErrInvalid) {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if errors.Is(err, document.ErrConflict) {
		writeError(w, r, http.StatusConflict, "CONFLICT", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusCreated, doc)
}

func (s *Server) handleUpsertDocument(w http.ResponseWriter, r *http.Request) {
	in, err := parseCreateBody(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	doc, created, err := s.documents.UpsertByTitle(r.Context(), in, deviceID(r))
	if errors.Is(err, document.ErrInvalid) {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, r, status, doc)
}

func (s *Server) handleGetDocumentByTitle(w http.ResponseWriter, r *http.Request) {
	title := r.URL.Query().Get("title")
	if title == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "title required")
		return
	}
	doc, err := s.documents.GetByTitle(r.Context(), title)
	if err == document.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get document")
		return
	}
	writeJSON(w, r, http.StatusOK, doc)
}

func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.documents.Get(r.Context(), r.PathValue("id"))
	if err == document.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get document")
		return
	}
	writeJSON(w, r, http.StatusOK, doc)
}

func (s *Server) handlePatchDocument(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	in := document.UpdateInput{}
	if v, ok := body["title"]; ok {
		var s string
		_ = json.Unmarshal(v, &s)
		in.Title = &s
	}
	if v, ok := body["type"]; ok {
		var s string
		_ = json.Unmarshal(v, &s)
		in.Type = &s
	}
	if v, ok := body["raw_content"]; ok {
		var s string
		_ = json.Unmarshal(v, &s)
		in.RawContent = &s
	}
	if v, ok := body["normalized_content"]; ok {
		var s string
		_ = json.Unmarshal(v, &s)
		in.NormalizedContent = &s
	}
	if v, ok := body["summary"]; ok {
		var s string
		_ = json.Unmarshal(v, &s)
		in.Summary = &s
	}
	if v, ok := body["is_favorite"]; ok {
		var b bool
		_ = json.Unmarshal(v, &b)
		in.IsFavorite = &b
	}
	if v, ok := body["source_platform"]; ok {
		var s *string
		_ = json.Unmarshal(v, &s)
		in.SourcePlatform = s
	}
	if v, ok := body["title_mark"]; ok {
		var n int
		_ = json.Unmarshal(v, &n)
		in.TitleMark = &n
	}
	if v, ok := body["content_mark"]; ok {
		var n int
		_ = json.Unmarshal(v, &n)
		in.ContentMark = &n
	}
	doc, err := s.documents.Update(r.Context(), r.PathValue("id"), in, deviceID(r))
	if errors.Is(err, document.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found")
		return
	}
	if errors.Is(err, document.ErrInvalid) {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if errors.Is(err, document.ErrConflict) {
		writeError(w, r, http.StatusConflict, "CONFLICT", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, doc)
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	err := s.documents.Delete(r.Context(), r.PathValue("id"), deviceID(r))
	if err == document.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete")
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleFavoriteDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.documents.SetFavorite(r.Context(), r.PathValue("id"), true, deviceID(r))
	if err == document.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, doc)
}

func (s *Server) handleUnfavoriteDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.documents.SetFavorite(r.Context(), r.PathValue("id"), false, deviceID(r))
	if err == document.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, doc)
}

func (s *Server) handlePutDocumentTags(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TagIDs []string `json:"tag_ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	doc, err := s.documents.SetTags(r.Context(), r.PathValue("id"), body.TagIDs, deviceID(r))
	if err == document.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Document not found")
		return
	}
	if err == document.ErrInvalid {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, doc)
}

func (s *Server) handleListVersions(w http.ResponseWriter, r *http.Request) {
	items, err := s.documents.ListVersions(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGetVersion(w http.ResponseWriter, r *http.Request) {
	no, _ := strconv.Atoi(r.PathValue("version_no"))
	v, err := s.documents.GetVersion(r.Context(), r.PathValue("id"), no)
	if err == document.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Version not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, v)
}

func deviceID(r *http.Request) string {
	if a, ok := authFrom(r); ok {
		return a.Device.ID
	}
	return ""
}
