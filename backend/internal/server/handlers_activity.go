package server

import (
	"net/http"
	"strconv"

	"github.com/openknowledge/openknowledge/internal/activity"
)

func (s *Server) handleActivityHeatmap(w http.ResponseWriter, r *http.Request) {
	year := activity.ParseYear(r.URL.Query().Get("year"))
	res, err := s.activityStats.Heatmap(r.Context(), year)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, res)
}

func (s *Server) handleActivitySummary(w http.ResponseWriter, r *http.Request) {
	res, err := s.activityStats.Summary(r.Context(), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeJSON(w, r, http.StatusOK, res)
}

func (s *Server) handleActivityLogs(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	items, total, err := s.activityStats.ListLogs(r.Context(), page, size, r.URL.Query().Get("action"))
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	if page < 1 {
		page = 1
	}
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
