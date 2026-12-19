package search

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/openknowledge/openknowledge/internal/document"
)

type Query struct {
	Query          string   `json:"query"`
	TagIDs         []string `json:"tag_ids"`
	TagMatch       string   `json:"tag_match"` // all|any
	Types          []string `json:"types"`
	IsFavorite     *bool    `json:"is_favorite"`
	SourcePlatform string   `json:"source_platform"`
	CreatedFrom    string   `json:"created_from"`
	CreatedTo      string   `json:"created_to"`
	Sort           string   `json:"sort"` // relevance|updated_at|created_at
	Page           int      `json:"page"`
	PageSize       int      `json:"page_size"`
}

type Result struct {
	Items      []document.Document `json:"items"`
	Pagination map[string]any      `json:"pagination"`
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Search(ctx context.Context, q Query) (Result, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 || q.PageSize > 100 {
		q.PageSize = 20
	}
	if q.TagMatch == "" {
		q.TagMatch = "all"
	}

	where := []string{"1=1"}
	args := []any{}
	joinFTS := strings.TrimSpace(q.Query) != ""

	from := `FROM documents d`
	if joinFTS {
		from = `FROM documents_fts JOIN documents d ON d.id = documents_fts.document_id`
		where = append(where, `documents_fts MATCH ?`)
		args = append(args, sanitizeFTSQuery(q.Query))
	}

	if len(q.Types) > 0 {
		ph := make([]string, len(q.Types))
		for i, t := range q.Types {
			ph[i] = "?"
			args = append(args, t)
		}
		where = append(where, `d.type IN (`+strings.Join(ph, ",")+`)`)
	}
	if q.IsFavorite != nil {
		v := 0
		if *q.IsFavorite {
			v = 1
		}
		where = append(where, `d.is_favorite = ?`)
		args = append(args, v)
	}
	if q.SourcePlatform != "" {
		where = append(where, `d.source_platform = ?`)
		args = append(args, q.SourcePlatform)
	}
	if q.CreatedFrom != "" {
		where = append(where, `d.created_at >= ?`)
		args = append(args, q.CreatedFrom)
	}
	if q.CreatedTo != "" {
		where = append(where, `d.created_at <= ?`)
		args = append(args, q.CreatedTo)
	}
	if len(q.TagIDs) > 0 {
		if q.TagMatch == "any" {
			ph := make([]string, len(q.TagIDs))
			for i, id := range q.TagIDs {
				ph[i] = "?"
				args = append(args, id)
			}
			where = append(where, `EXISTS (
				SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id AND dt.tag_id IN (`+strings.Join(ph, ",")+`)
			)`)
		} else {
			for _, id := range q.TagIDs {
				where = append(where, `EXISTS (
					SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id AND dt.tag_id = ?
				)`)
				args = append(args, id)
			}
		}
	}

	wsql := strings.Join(where, " AND ")
	countSQL := `SELECT COUNT(1) ` + from + ` WHERE ` + wsql
	var total int
	if err := s.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return Result{}, fmt.Errorf("count: %w", err)
	}

	order := `d.updated_at DESC`
	switch q.Sort {
	case "created_at":
		order = `d.created_at DESC`
	case "relevance":
		if joinFTS {
			order = `bm25(documents_fts) ASC, d.updated_at DESC`
		}
	case "updated_at", "":
		order = `d.updated_at DESC`
	}

	offset := (q.Page - 1) * q.PageSize
	listSQL := fmt.Sprintf(`
SELECT d.id, d.title, d.type, d.raw_content, d.normalized_content, d.summary,
       d.source_platform, d.source_conversation_id, d.source_url, d.source_time,
       d.is_favorite, d.created_at, d.updated_at
%s
WHERE %s
ORDER BY %s
LIMIT ? OFFSET ?`, from, wsql, order)
	args2 := append(append([]any{}, args...), q.PageSize, offset)
	rows, err := s.db.QueryContext(ctx, listSQL, args2...)
	if err != nil {
		return Result{}, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var items []document.Document
	for rows.Next() {
		var d document.Document
		var sp, sc, su, st sql.NullString
		var fav int
		if err := rows.Scan(&d.ID, &d.Title, &d.Type, &d.RawContent, &d.NormalizedContent, &d.Summary,
			&sp, &sc, &su, &st, &fav, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return Result{}, err
		}
		d.IsFavorite = fav == 1
		if sp.Valid {
			d.SourcePlatform = &sp.String
		}
		if sc.Valid {
			d.SourceConversationID = &sc.String
		}
		if su.Valid {
			d.SourceURL = &su.String
		}
		if st.Valid {
			d.SourceTime = &st.String
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return Result{}, err
	}
	if items == nil {
		items = []document.Document{}
	}

	// attach tag ids
	for i := range items {
		trows, err := s.db.QueryContext(ctx, `SELECT tag_id FROM document_tags WHERE document_id = ?`, items[i].ID)
		if err != nil {
			return Result{}, err
		}
		var ids []string
		for trows.Next() {
			var id string
			if err := trows.Scan(&id); err != nil {
				_ = trows.Close()
				return Result{}, err
			}
			ids = append(ids, id)
		}
		_ = trows.Close()
		if ids == nil {
			ids = []string{}
		}
		items[i].TagIDs = ids
	}

	pages := 0
	if total > 0 {
		pages = (total + q.PageSize - 1) / q.PageSize
	}
	return Result{
		Items: items,
		Pagination: map[string]any{
			"page":        q.Page,
			"page_size":   q.PageSize,
			"total":       total,
			"total_pages": pages,
		},
	}, nil
}

func sanitizeFTSQuery(q string) string {
	q = strings.TrimSpace(q)
	q = strings.ReplaceAll(q, `"`, `""`)
	parts := strings.Fields(q)
	if len(parts) == 0 {
		return `""`
	}
	for i, p := range parts {
		parts[i] = `"` + p + `"`
	}
	return strings.Join(parts, " ")
}
