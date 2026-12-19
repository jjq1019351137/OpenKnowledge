package server

import (
	"net/http"

	"github.com/openknowledge/openknowledge/internal/tag"
)

func (s *Server) handleListTags(w http.ResponseWriter, r *http.Request) {
	items, err := s.tags.List(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleTagTree(w http.ResponseWriter, r *http.Request) {
	items, err := s.tags.Tree(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateTag(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string  `json:"name"`
		ParentID  *string `json:"parent_id"`
		SortOrder int     `json:"sort_order"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	t, err := s.tags.Create(r.Context(), body.Name, body.ParentID, body.SortOrder, deviceID(r))
	if err == tag.ErrInvalid || err == tag.ErrNotFound {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusCreated, t)
}

func (s *Server) handlePatchTag(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string `json:"name"`
		SortOrder *int   `json:"sort_order"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	t, err := s.tags.Update(r.Context(), r.PathValue("id"), body.Name, body.SortOrder, deviceID(r))
	if err == tag.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Tag not found")
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, t)
}

func (s *Server) handleDeleteTag(w http.ResponseWriter, r *http.Request) {
	err := s.tags.Delete(r.Context(), r.PathValue("id"), deviceID(r))
	if err == tag.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Tag not found")
		return
	}
	if err == tag.ErrConflict {
		writeError(w, r, http.StatusConflict, "CONFLICT", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleMoveTag(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NewParentID *string `json:"new_parent_id"`
		SortOrder   *int    `json:"sort_order"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid JSON")
		return
	}
	t, err := s.tags.Move(r.Context(), r.PathValue("id"), body.NewParentID, body.SortOrder, deviceID(r))
	if err == tag.ErrNotFound {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Tag not found")
		return
	}
	if err == tag.ErrInvalid {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, t)
}
