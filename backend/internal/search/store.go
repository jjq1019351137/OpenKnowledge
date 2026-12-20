package search

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/openknowledge/openknowledge/internal/document"
)

type Query struct {
	Query          string   `json:"query"`
	Scope          string   `json:"scope"` // title|hybrid|full (default full; hybrid≈本地向量重排)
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
	scope := strings.ToLower(strings.TrimSpace(q.Scope))
	switch scope {
	case "title", "hybrid", "full", "":
	default:
		scope = "full"
	}
	if scope == "" {
		scope = "full"
	}
	// Hybrid: local char-ngram vector ranking (no external model).
	if scope == "hybrid" && strings.TrimSpace(q.Query) != "" {
		return s.searchHybridVector(ctx, q)
	}
	// Title-only: prefer LIKE (中文友好) + optional FTS title column.
	if scope == "title" && strings.TrimSpace(q.Query) != "" {
		return s.searchTitle(ctx, q)
	}

	where := []string{"1=1"}
	args := []any{}
	queryText := strings.TrimSpace(q.Query)
	joinFTS := queryText != ""

	from := `FROM documents d`
	if joinFTS {
		// FTS body hit OR unique-title / id / title substring (CJK-safe; FTS alone often misses titles).
		where = append(where, `(
			d.id IN (SELECT document_id FROM documents_fts WHERE documents_fts MATCH ?)
			OR d.title = ?
			OR d.id = ?
			OR instr(d.title, ?) > 0
		)`)
		args = append(args, sanitizeFTSQuery(queryText), queryText, queryText, queryText)
	}

	appendFilterClauses(q, &where, &args)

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
			order = `CASE WHEN d.title = ? THEN 0 WHEN d.id = ? THEN 1 ELSE 2 END, d.updated_at DESC`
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
	args2 := append([]any{}, args...)
	if q.Sort == "relevance" && joinFTS {
		args2 = append(args2, queryText, queryText)
	}
	args2 = append(args2, q.PageSize, offset)
	rows, err := s.db.QueryContext(ctx, listSQL, args2...)
	if err != nil {
		return Result{}, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var items []document.Document
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return Result{}, err
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return Result{}, err
	}
	if items == nil {
		items = []document.Document{}
	}
	if err := s.attachTags(ctx, items); err != nil {
		return Result{}, err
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

func appendFilterClauses(q Query, where *[]string, args *[]any) {
	if len(q.Types) > 0 {
		ph := make([]string, len(q.Types))
		for i, t := range q.Types {
			ph[i] = "?"
			*args = append(*args, t)
		}
		*where = append(*where, `d.type IN (`+strings.Join(ph, ",")+`)`)
	}
	if q.IsFavorite != nil {
		v := 0
		if *q.IsFavorite {
			v = 1
		}
		*where = append(*where, `d.is_favorite = ?`)
		*args = append(*args, v)
	}
	if q.SourcePlatform != "" {
		*where = append(*where, `d.source_platform = ?`)
		*args = append(*args, q.SourcePlatform)
	}
	if q.CreatedFrom != "" {
		*where = append(*where, `d.created_at >= ?`)
		*args = append(*args, q.CreatedFrom)
	}
	if q.CreatedTo != "" {
		*where = append(*where, `d.created_at <= ?`)
		*args = append(*args, q.CreatedTo)
	}
	if len(q.TagIDs) > 0 {
		if q.TagMatch == "any" {
			ph := make([]string, len(q.TagIDs))
			for i, id := range q.TagIDs {
				ph[i] = "?"
				*args = append(*args, id)
			}
			*where = append(*where, `EXISTS (
				SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id AND dt.tag_id IN (`+strings.Join(ph, ",")+`)
			)`)
		} else {
			for _, id := range q.TagIDs {
				*where = append(*where, `EXISTS (
					SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id AND dt.tag_id = ?
				)`)
				*args = append(*args, id)
			}
		}
	}
}

func scanDoc(rows *sql.Rows) (document.Document, error) {
	var d document.Document
	var sp, sc, su, st sql.NullString
	var fav int
	if err := rows.Scan(&d.ID, &d.Title, &d.Type, &d.RawContent, &d.NormalizedContent, &d.Summary,
		&sp, &sc, &su, &st, &fav, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return d, err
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
	return d, nil
}

func (s *Store) attachTags(ctx context.Context, items []document.Document) error {
	for i := range items {
		trows, err := s.db.QueryContext(ctx, `SELECT tag_id FROM document_tags WHERE document_id = ?`, items[i].ID)
		if err != nil {
			return err
		}
		var ids []string
		for trows.Next() {
			var id string
			if err := trows.Scan(&id); err != nil {
				_ = trows.Close()
				return err
			}
			ids = append(ids, id)
		}
		_ = trows.Close()
		if ids == nil {
			ids = []string{}
		}
		items[i].TagIDs = ids
	}
	return nil
}

func paginate(items []document.Document, page, pageSize int) Result {
	total := len(items)
	offset := (page - 1) * pageSize
	if offset > total {
		offset = total
	}
	end := offset + pageSize
	if end > total {
		end = total
	}
	out := items[offset:end]
	if out == nil {
		out = []document.Document{}
	}
	pages := 0
	if total > 0 {
		pages = (total + pageSize - 1) / pageSize
	}
	return Result{
		Items: out,
		Pagination: map[string]any{
			"page":        page,
			"page_size":   pageSize,
			"total":       total,
			"total_pages": pages,
		},
	}
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// searchTitle: title is the business unique key — exact first, then substring / id.
// Uses instr + LIKE (not FTS) so CJK titles work reliably.
func (s *Store) searchTitle(ctx context.Context, q Query) (Result, error) {
	query := strings.TrimSpace(q.Query)
	like := "%" + escapeLike(query) + "%"

	titlePred := `(d.title = ? OR d.id = ? OR instr(d.title, ?) > 0 OR d.title LIKE ? ESCAPE '\')`
	where := []string{titlePred}
	args := []any{query, query, query, like}
	appendFilterClauses(q, &where, &args)
	wsql := strings.Join(where, " AND ")

	countSQL := `SELECT COUNT(1) FROM documents d WHERE ` + wsql
	var total int
	if err := s.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return Result{}, fmt.Errorf("count: %w", err)
	}

	// Exact unique-title / id hits first, then shorter titles, then recency.
	order := `CASE WHEN d.title = ? THEN 0 WHEN d.id = ? THEN 1 ELSE 2 END, LENGTH(d.title) ASC, d.updated_at DESC`
	orderArgs := []any{query, query}
	switch q.Sort {
	case "created_at":
		order = `CASE WHEN d.title = ? THEN 0 WHEN d.id = ? THEN 1 ELSE 2 END, d.created_at DESC`
	case "updated_at":
		order = `CASE WHEN d.title = ? THEN 0 WHEN d.id = ? THEN 1 ELSE 2 END, d.updated_at DESC`
	}

	offset := (q.Page - 1) * q.PageSize
	listSQL := fmt.Sprintf(`
SELECT d.id, d.title, d.type, d.raw_content, d.normalized_content, d.summary,
       d.source_platform, d.source_conversation_id, d.source_url, d.source_time,
       d.is_favorite, d.created_at, d.updated_at
FROM documents d
WHERE %s
ORDER BY %s
LIMIT ? OFFSET ?`, wsql, order)
	args2 := append(append(append([]any{}, args...), orderArgs...), q.PageSize, offset)
	rows, err := s.db.QueryContext(ctx, listSQL, args2...)
	if err != nil {
		return Result{}, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var items []document.Document
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return Result{}, err
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return Result{}, err
	}
	if items == nil {
		items = []document.Document{}
	}
	if err := s.attachTags(ctx, items); err != nil {
		return Result{}, err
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

type scoredDoc struct {
	doc   document.Document
	score float64
}

// searchHybridVector: local char-bigram cosine over title+body (no external embedding).
func (s *Store) searchHybridVector(ctx context.Context, q Query) (Result, error) {
	query := strings.TrimSpace(q.Query)
	qVec := charBigramVec(query)
	if len(qVec) == 0 {
		return paginate(nil, q.Page, q.PageSize), nil
	}

	where := []string{"1=1"}
	args := []any{}
	appendFilterClauses(q, &where, &args)
	wsql := strings.Join(where, " AND ")

	// Cap scan for desktop responsiveness; newest first.
	listSQL := fmt.Sprintf(`
SELECT d.id, d.title, d.type, d.raw_content, d.normalized_content, d.summary,
       d.source_platform, d.source_conversation_id, d.source_url, d.source_time,
       d.is_favorite, d.created_at, d.updated_at
FROM documents d
WHERE %s
ORDER BY d.updated_at DESC
LIMIT 2000`, wsql)
	rows, err := s.db.QueryContext(ctx, listSQL, args...)
	if err != nil {
		return Result{}, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var scored []scoredDoc
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return Result{}, err
		}
		body := d.NormalizedContent
		if body == "" {
			body = d.RawContent
		}
		if utf8.RuneCountInString(body) > 8000 {
			body = string([]rune(body)[:8000])
		}
		titleScore := cosine(qVec, charBigramVec(d.Title))
		bodyScore := cosine(qVec, charBigramVec(body))
		score := 0.45*titleScore + 0.55*bodyScore
		// Boost exact title substring.
		if strings.Contains(strings.ToLower(d.Title), strings.ToLower(query)) {
			score += 0.15
		}
		if score < 0.08 {
			continue
		}
		scored = append(scored, scoredDoc{doc: d, score: score})
	}
	if err := rows.Err(); err != nil {
		return Result{}, err
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].doc.UpdatedAt > scored[j].doc.UpdatedAt
		}
		return scored[i].score > scored[j].score
	})
	items := make([]document.Document, 0, len(scored))
	for _, sdoc := range scored {
		items = append(items, sdoc.doc)
	}
	res := paginate(items, q.Page, q.PageSize)
	if err := s.attachTags(ctx, res.Items); err != nil {
		return Result{}, err
	}
	return res, nil
}

func charBigramVec(s string) map[string]float64 {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	out := map[string]float64{}
	if len(runes) == 0 {
		return out
	}
	if len(runes) == 1 {
		out[string(runes[0])] = 1
		return out
	}
	for i := 0; i < len(runes)-1; i++ {
		out[string(runes[i:i+2])]++
	}
	return out
}

func cosine(a, b map[string]float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	var dot, na, nb float64
	for k, va := range a {
		na += va * va
		if vb, ok := b[k]; ok {
			dot += va * vb
		}
	}
	for _, vb := range b {
		nb += vb * vb
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}
