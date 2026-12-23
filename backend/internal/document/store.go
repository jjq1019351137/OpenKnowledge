package document

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openknowledge/openknowledge/internal/activity"
	"github.com/openknowledge/openknowledge/internal/contentdetect"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrInvalid   = errors.New("invalid")
	ErrConflict  = errors.New("conflict")
)

var validTypes = map[string]bool{
	"markdown": true, "plain_text": true, "code": true,
	"image": true, "mindmap": true, "document": true, "mixed": true,
}

type Document struct {
	ID                   string   `json:"id"`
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
	TitleMark            int      `json:"title_mark"`   // 0–3
	ContentMark          int      `json:"content_mark"` // 0–3
	CreatedAt            string   `json:"created_at"`
	UpdatedAt            string   `json:"updated_at"`
	TagIDs               []string `json:"tag_ids,omitempty"`
}

type Version struct {
	ID                string  `json:"id"`
	DocumentID        string  `json:"document_id"`
	VersionNo         int     `json:"version_no"`
	Title             string  `json:"title"`
	Type              string  `json:"type"`
	RawContent        string  `json:"raw_content"`
	NormalizedContent string  `json:"normalized_content"`
	Summary           string  `json:"summary"`
	CreatedAt         string  `json:"created_at"`
	CreatedByDeviceID *string `json:"created_by_device_id"`
}

type CreateInput struct {
	Title                string
	Type                 string
	RawContent           string
	NormalizedContent    string
	Summary              string
	SourcePlatform       *string
	SourceConversationID *string
	SourceURL            *string
	SourceTime           *string
	IsFavorite           bool
	TitleMark            int
	ContentMark          int
	TagIDs               []string
	// ContentKind: auto|text|code — auto fences docker/curl/token islands for copy buttons.
	ContentKind string
}

// prepareContent runs auto fence detection unless ContentKind=text.
func prepareContent(in *CreateInput) {
	kind := strings.ToLower(strings.TrimSpace(in.ContentKind))
	if kind == "" {
		kind = "auto"
	}
	src := in.RawContent
	if strings.TrimSpace(src) == "" {
		src = in.NormalizedContent
	}
	if strings.TrimSpace(src) == "" {
		return
	}
	res := contentdetect.Normalize(src, kind)
	in.RawContent = res.Text
	in.NormalizedContent = res.Text
	if res.Kind == "code" && (in.Type == "" || in.Type == "markdown" || in.Type == "plain_text" || in.Type == "text") {
		in.Type = "code"
	} else if res.Kind == "text" && strings.Contains(res.Text, "```") && (in.Type == "markdown" || in.Type == "plain_text" || in.Type == "") {
		in.Type = "mixed"
	}
}

type UpdateInput struct {
	Title                *string
	Type                 *string
	RawContent           *string
	NormalizedContent    *string
	Summary              *string
	SourcePlatform       *string
	SourceConversationID *string
	SourceURL            *string
	SourceTime           *string
	IsFavorite           *bool
	TitleMark            *int
	ContentMark          *int
}

type ListFilter struct {
	Type           string
	IsFavorite     *bool
	TagID          string
	SourcePlatform string
	Query          string
	TitleMark      *int
	ContentMark    *int
	Page           int
	PageSize       int
	Sort           string // updated_at|created_at
	Order          string // asc|desc
}

type Store struct {
	db       *sql.DB
	activity *activity.Logger
	keepN    int
}

func NewStore(db *sql.DB, keepN int, act *activity.Logger) *Store {
	if keepN <= 0 {
		keepN = 50
	}
	return &Store{db: db, activity: act, keepN: keepN}
}

func clampMark(v int) (int, error) {
	if v < 0 || v > 3 {
		return 0, fmt.Errorf("%w: mark must be 0..3", ErrInvalid)
	}
	return v, nil
}

func (s *Store) Create(ctx context.Context, in CreateInput, deviceID string) (Document, error) {
	if strings.TrimSpace(in.Title) == "" {
		return Document{}, fmt.Errorf("%w: title required", ErrInvalid)
	}
	prepareContent(&in)
	if in.Type == "" {
		in.Type = "markdown"
	}
	if !validTypes[in.Type] {
		return Document{}, fmt.Errorf("%w: invalid type", ErrInvalid)
	}
	tm, err := clampMark(in.TitleMark)
	if err != nil {
		return Document{}, err
	}
	cm, err := clampMark(in.ContentMark)
	if err != nil {
		return Document{}, err
	}
	norm := in.NormalizedContent
	if norm == "" {
		norm = in.RawContent
	}
	now := time.Now().UTC().Format(time.RFC3339)
	doc := Document{
		ID:                   uuid.NewString(),
		Title:                strings.TrimSpace(in.Title),
		Type:                 in.Type,
		RawContent:           in.RawContent,
		NormalizedContent:    norm,
		Summary:              in.Summary,
		SourcePlatform:       in.SourcePlatform,
		SourceConversationID: in.SourceConversationID,
		SourceURL:            in.SourceURL,
		SourceTime:           in.SourceTime,
		IsFavorite:           in.IsFavorite,
		TitleMark:            tm,
		ContentMark:          cm,
		CreatedAt:            now,
		UpdatedAt:            now,
		TagIDs:               in.TagIDs,
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	defer func() { _ = tx.Rollback() }()

	fav := 0
	if doc.IsFavorite {
		fav = 1
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO documents(
  id, title, type, raw_content, normalized_content, summary,
  source_platform, source_conversation_id, source_url, source_time,
  is_favorite, title_mark, content_mark, created_at, updated_at
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		doc.ID, doc.Title, doc.Type, doc.RawContent, doc.NormalizedContent, doc.Summary,
		nullStr(doc.SourcePlatform), nullStr(doc.SourceConversationID), nullStr(doc.SourceURL), nullStr(doc.SourceTime),
		fav, doc.TitleMark, doc.ContentMark, doc.CreatedAt, doc.UpdatedAt); err != nil {
		if isUniqueTitleErr(err) {
			return Document{}, fmt.Errorf("%w: title already exists", ErrConflict)
		}
		return Document{}, err
	}
	if err := setTagsTx(ctx, tx, doc.ID, in.TagIDs); err != nil {
		return Document{}, err
	}
	if err := upsertFTSTx(ctx, tx, doc); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return Document{}, err
	}
	s.activity.Log(ctx, deviceID, "document.create", "document", doc.ID, map[string]any{"title": doc.Title})
	return s.Get(ctx, doc.ID)
}

// UpsertByTitle creates or updates by unique title (title is the business unique key).
func (s *Store) UpsertByTitle(ctx context.Context, in CreateInput, deviceID string) (Document, bool, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return Document{}, false, fmt.Errorf("%w: title required", ErrInvalid)
	}
	prepareContent(&in)
	existing, err := s.GetByTitle(ctx, title)
	if err == nil {
		upd := UpdateInput{
			Type:              &in.Type,
			RawContent:        &in.RawContent,
			NormalizedContent: &in.NormalizedContent,
			Summary:           &in.Summary,
			SourcePlatform:    in.SourcePlatform,
		}
		if in.NormalizedContent == "" {
			upd.NormalizedContent = &in.RawContent
		}
		// Only raise/set marks when caller sends >0 so plain upsert won't wipe marks.
		if in.TitleMark > 0 {
			upd.TitleMark = &in.TitleMark
		}
		if in.ContentMark > 0 {
			upd.ContentMark = &in.ContentMark
		}
		doc, err := s.Update(ctx, existing.ID, upd, deviceID)
		return doc, false, err
	}
	if !errors.Is(err, ErrNotFound) {
		return Document{}, false, err
	}
	doc, err := s.Create(ctx, in, deviceID)
	return doc, true, err
}

func (s *Store) GetByTitle(ctx context.Context, title string) (Document, error) {
	doc, err := scanDoc(s.db.QueryRowContext(ctx, docSelectSQL+` WHERE title = ?`, strings.TrimSpace(title)))
	if err != nil {
		return Document{}, err
	}
	tags, err := listTagIDs(ctx, s.db, doc.ID)
	if err != nil {
		return Document{}, err
	}
	doc.TagIDs = tags
	return doc, nil
}

func (s *Store) Get(ctx context.Context, id string) (Document, error) {
	doc, err := scanDoc(s.db.QueryRowContext(ctx, docSelectSQL+` WHERE id = ?`, id))
	if err != nil {
		return Document{}, err
	}
	tags, err := listTagIDs(ctx, s.db, id)
	if err != nil {
		return Document{}, err
	}
	doc.TagIDs = tags
	return doc, nil
}

const docSelectSQL = `
SELECT id, title, type, raw_content, normalized_content, summary,
       source_platform, source_conversation_id, source_url, source_time,
       is_favorite, title_mark, content_mark, created_at, updated_at
FROM documents`

func (s *Store) List(ctx context.Context, f ListFilter) ([]Document, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}
	sortCol := "updated_at"
	if f.Sort == "created_at" {
		sortCol = "created_at"
	}
	order := "DESC"
	if strings.EqualFold(f.Order, "asc") {
		order = "ASC"
	}

	where := []string{"1=1"}
	args := []any{}
	if f.Type != "" {
		where = append(where, "d.type = ?")
		args = append(args, f.Type)
	}
	if f.IsFavorite != nil {
		v := 0
		if *f.IsFavorite {
			v = 1
		}
		where = append(where, "d.is_favorite = ?")
		args = append(args, v)
	}
	if f.SourcePlatform != "" {
		where = append(where, "d.source_platform = ?")
		args = append(args, f.SourcePlatform)
	}
	if f.TagID != "" {
		where = append(where, `EXISTS (
			SELECT 1 FROM document_tags dt WHERE dt.document_id = d.id AND dt.tag_id = ?
		)`)
		args = append(args, f.TagID)
	}
	if strings.TrimSpace(f.Query) != "" {
		where = append(where, `(d.title LIKE ? OR d.normalized_content LIKE ? OR d.raw_content LIKE ?)`)
		q := "%" + f.Query + "%"
		args = append(args, q, q, q)
	}
	if f.TitleMark != nil {
		where = append(where, "d.title_mark = ?")
		args = append(args, *f.TitleMark)
	}
	if f.ContentMark != nil {
		where = append(where, "d.content_mark = ?")
		args = append(args, *f.ContentMark)
	}
	wsql := strings.Join(where, " AND ")

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM documents d WHERE `+wsql, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	q := fmt.Sprintf(`
SELECT d.id, d.title, d.type, d.raw_content, d.normalized_content, d.summary,
       d.source_platform, d.source_conversation_id, d.source_url, d.source_time,
       d.is_favorite, d.title_mark, d.content_mark, d.created_at, d.updated_at
FROM documents d
WHERE %s
ORDER BY d.%s %s
LIMIT ? OFFSET ?`, wsql, sortCol, order)
	args2 := append(append([]any{}, args...), f.PageSize, offset)
	rows, err := s.db.QueryContext(ctx, q, args2...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []Document
	for rows.Next() {
		doc, err := scanDocRows(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, doc)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range items {
		tags, err := listTagIDs(ctx, s.db, items[i].ID)
		if err != nil {
			return nil, 0, err
		}
		items[i].TagIDs = tags
	}
	if items == nil {
		items = []Document{}
	}
	return items, total, nil
}

func (s *Store) Update(ctx context.Context, id string, in UpdateInput, deviceID string) (Document, error) {
	cur, err := s.Get(ctx, id)
	if err != nil {
		return Document{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := snapshotVersionTx(ctx, tx, cur, deviceID); err != nil {
		return Document{}, err
	}

	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" {
			return Document{}, fmt.Errorf("%w: title required", ErrInvalid)
		}
		cur.Title = *in.Title
	}
	if in.Type != nil {
		if !validTypes[*in.Type] {
			return Document{}, fmt.Errorf("%w: invalid type", ErrInvalid)
		}
		cur.Type = *in.Type
	}
	if in.RawContent != nil || in.NormalizedContent != nil {
		tmp := CreateInput{
			Type:              cur.Type,
			RawContent:        cur.RawContent,
			NormalizedContent: cur.NormalizedContent,
			ContentKind:       "auto",
		}
		if in.RawContent != nil {
			tmp.RawContent = *in.RawContent
		}
		if in.NormalizedContent != nil {
			tmp.NormalizedContent = *in.NormalizedContent
		} else if in.RawContent != nil {
			tmp.NormalizedContent = *in.RawContent
		}
		if in.Type != nil {
			tmp.Type = *in.Type
		}
		prepareContent(&tmp)
		cur.RawContent = tmp.RawContent
		cur.NormalizedContent = tmp.NormalizedContent
		if validTypes[tmp.Type] {
			cur.Type = tmp.Type
		}
	}
	if in.Summary != nil {
		cur.Summary = *in.Summary
	}
	if in.SourcePlatform != nil {
		cur.SourcePlatform = in.SourcePlatform
	}
	if in.SourceConversationID != nil {
		cur.SourceConversationID = in.SourceConversationID
	}
	if in.SourceURL != nil {
		cur.SourceURL = in.SourceURL
	}
	if in.SourceTime != nil {
		cur.SourceTime = in.SourceTime
	}
	if in.IsFavorite != nil {
		cur.IsFavorite = *in.IsFavorite
	}
	if in.TitleMark != nil {
		tm, err := clampMark(*in.TitleMark)
		if err != nil {
			return Document{}, err
		}
		cur.TitleMark = tm
	}
	if in.ContentMark != nil {
		cm, err := clampMark(*in.ContentMark)
		if err != nil {
			return Document{}, err
		}
		cur.ContentMark = cm
	}
	cur.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	fav := 0
	if cur.IsFavorite {
		fav = 1
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE documents SET
  title=?, type=?, raw_content=?, normalized_content=?, summary=?,
  source_platform=?, source_conversation_id=?, source_url=?, source_time=?,
  is_favorite=?, title_mark=?, content_mark=?, updated_at=?
WHERE id=?`,
		cur.Title, cur.Type, cur.RawContent, cur.NormalizedContent, cur.Summary,
		nullStr(cur.SourcePlatform), nullStr(cur.SourceConversationID), nullStr(cur.SourceURL), nullStr(cur.SourceTime),
		fav, cur.TitleMark, cur.ContentMark, cur.UpdatedAt, id); err != nil {
		if isUniqueTitleErr(err) {
			return Document{}, fmt.Errorf("%w: title already exists", ErrConflict)
		}
		return Document{}, err
	}
	if err := upsertFTSTx(ctx, tx, cur); err != nil {
		return Document{}, err
	}
	if err := pruneVersionsTx(ctx, tx, id, s.keepN); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return Document{}, err
	}
	s.activity.Log(ctx, deviceID, "document.update", "document", id, nil)
	return s.Get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id, deviceID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM documents_fts WHERE document_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM documents WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.activity.Log(ctx, deviceID, "document.delete", "document", id, nil)
	return nil
}

func (s *Store) SetFavorite(ctx context.Context, id string, fav bool, deviceID string) (Document, error) {
	v := 0
	if fav {
		v = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `UPDATE documents SET is_favorite=?, updated_at=? WHERE id=?`, v, now, id)
	if err != nil {
		return Document{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return Document{}, ErrNotFound
	}
	action := "document.unfavorite"
	if fav {
		action = "document.favorite"
	}
	s.activity.Log(ctx, deviceID, action, "document", id, nil)
	return s.Get(ctx, id)
}

func (s *Store) SetTags(ctx context.Context, id string, tagIDs []string, deviceID string) (Document, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return Document{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := setTagsTx(ctx, tx, id, tagIDs); err != nil {
		return Document{}, err
	}
	doc, err := scanDoc(tx.QueryRowContext(ctx, docSelectSQL+` WHERE id = ?`, id))
	if err != nil {
		return Document{}, err
	}
	doc.TagIDs = tagIDs
	if err := upsertFTSTx(ctx, tx, doc); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return Document{}, err
	}
	s.activity.Log(ctx, deviceID, "document.tags", "document", id, map[string]any{"tag_ids": tagIDs})
	return s.Get(ctx, id)
}

func (s *Store) ListVersions(ctx context.Context, documentID string) ([]Version, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, document_id, version_no, title, type, raw_content, normalized_content, summary, created_at, created_by_device_id
FROM document_versions WHERE document_id = ? ORDER BY version_no DESC`, documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Version
	for rows.Next() {
		var v Version
		var dev sql.NullString
		if err := rows.Scan(&v.ID, &v.DocumentID, &v.VersionNo, &v.Title, &v.Type, &v.RawContent, &v.NormalizedContent, &v.Summary, &v.CreatedAt, &dev); err != nil {
			return nil, err
		}
		if dev.Valid {
			v.CreatedByDeviceID = &dev.String
		}
		out = append(out, v)
	}
	if out == nil {
		out = []Version{}
	}
	return out, rows.Err()
}

func (s *Store) GetVersion(ctx context.Context, documentID string, versionNo int) (Version, error) {
	var v Version
	var dev sql.NullString
	err := s.db.QueryRowContext(ctx, `
SELECT id, document_id, version_no, title, type, raw_content, normalized_content, summary, created_at, created_by_device_id
FROM document_versions WHERE document_id = ? AND version_no = ?`, documentID, versionNo).
		Scan(&v.ID, &v.DocumentID, &v.VersionNo, &v.Title, &v.Type, &v.RawContent, &v.NormalizedContent, &v.Summary, &v.CreatedAt, &dev)
	if errors.Is(err, sql.ErrNoRows) {
		return Version{}, ErrNotFound
	}
	if err != nil {
		return Version{}, err
	}
	if dev.Valid {
		v.CreatedByDeviceID = &dev.String
	}
	return v, nil
}

func snapshotVersionTx(ctx context.Context, tx *sql.Tx, cur Document, deviceID string) error {
	var maxNo sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT MAX(version_no) FROM document_versions WHERE document_id = ?`, cur.ID).Scan(&maxNo); err != nil {
		return err
	}
	next := 1
	if maxNo.Valid {
		next = int(maxNo.Int64) + 1
	}
	var dev any
	if deviceID != "" {
		dev = deviceID
	}
	_, err := tx.ExecContext(ctx, `
INSERT INTO document_versions(id, document_id, version_no, title, type, raw_content, normalized_content, summary, created_at, created_by_device_id)
VALUES(?,?,?,?,?,?,?,?,?,?)`,
		uuid.NewString(), cur.ID, next, cur.Title, cur.Type, cur.RawContent, cur.NormalizedContent, cur.Summary,
		time.Now().UTC().Format(time.RFC3339), dev)
	return err
}

func pruneVersionsTx(ctx context.Context, tx *sql.Tx, documentID string, keepN int) error {
	_, err := tx.ExecContext(ctx, `
DELETE FROM document_versions
WHERE document_id = ?
  AND version_no NOT IN (
    SELECT version_no FROM document_versions
    WHERE document_id = ?
    ORDER BY version_no DESC
    LIMIT ?
  )`, documentID, documentID, keepN)
	return err
}

func setTagsTx(ctx context.Context, tx *sql.Tx, documentID string, tagIDs []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM document_tags WHERE document_id = ?`, documentID); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	seen := map[string]bool{}
	for _, tid := range tagIDs {
		if tid == "" || seen[tid] {
			continue
		}
		seen[tid] = true
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM tags WHERE id = ?`, tid).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return fmt.Errorf("%w: tag not found: %s", ErrInvalid, tid)
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO document_tags(document_id, tag_id, created_at) VALUES(?,?,?)`, documentID, tid, now); err != nil {
			return err
		}
	}
	return nil
}

func upsertFTSTx(ctx context.Context, tx *sql.Tx, doc Document) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM documents_fts WHERE document_id = ?`, doc.ID); err != nil {
		return err
	}
	tagNames := ""
	if len(doc.TagIDs) > 0 {
		placeholders := make([]string, len(doc.TagIDs))
		args := make([]any, len(doc.TagIDs))
		for i, id := range doc.TagIDs {
			placeholders[i] = "?"
			args[i] = id
		}
		rows, err := tx.QueryContext(ctx, `SELECT name FROM tags WHERE id IN (`+strings.Join(placeholders, ",")+`)`, args...)
		if err != nil {
			return err
		}
		var names []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				_ = rows.Close()
				return err
			}
			names = append(names, n)
		}
		_ = rows.Close()
		tagNames = strings.Join(names, " ")
	}
	var attNames string
	rows, err := tx.QueryContext(ctx, `SELECT file_name FROM attachments WHERE document_id = ?`, doc.ID)
	if err == nil {
		var names []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err == nil {
				names = append(names, n)
			}
		}
		_ = rows.Close()
		attNames = strings.Join(names, " ")
	}
	platform := ""
	if doc.SourcePlatform != nil {
		platform = *doc.SourcePlatform
	}
	body := doc.NormalizedContent
	code := ""
	if doc.Type == "code" {
		code = doc.RawContent
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO documents_fts(document_id, title, body, code, tags, attachment_names, source_platform)
VALUES(?,?,?,?,?,?,?)`,
		doc.ID, doc.Title, body, code, tagNames, attNames, platform)
	return err
}

func listTagIDs(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, documentID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT tag_id FROM document_tags WHERE document_id = ?`, documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDoc(row rowScanner) (Document, error) {
	var d Document
	var sp, sc, su, st sql.NullString
	var fav int
	err := row.Scan(&d.ID, &d.Title, &d.Type, &d.RawContent, &d.NormalizedContent, &d.Summary,
		&sp, &sc, &su, &st, &fav, &d.TitleMark, &d.ContentMark, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, err
	}
	d.IsFavorite = fav == 1
	d.SourcePlatform = nullPtr(sp)
	d.SourceConversationID = nullPtr(sc)
	d.SourceURL = nullPtr(su)
	d.SourceTime = nullPtr(st)
	return d, nil
}

func isUniqueTitleErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") && strings.Contains(msg, "title")
}

func scanDocRows(rows *sql.Rows) (Document, error) {
	return scanDoc(rows)
}

func nullStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func nullPtr(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	v := s.String
	return &v
}
