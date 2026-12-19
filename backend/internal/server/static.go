package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (s *Server) spaHandler(next http.Handler) http.Handler {
	root := strings.TrimSpace(s.cfg.StaticDir)
	if root == "" {
		return next
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return next
	}
	index := filepath.Join(root, "index.html")
	if _, err := os.Stat(index); err != nil {
		return next
	}
	root = filepath.Clean(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, "/")
		if rel != "" {
			full := filepath.Join(root, filepath.Clean(rel))
			if safeUnderRoot(root, full) {
				if fi, err := os.Stat(full); err == nil && !fi.IsDir() {
					http.ServeFile(w, r, full)
					return
				}
			}
		}
		http.ServeFile(w, r, index)
	})
}

func safeUnderRoot(root, full string) bool {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
