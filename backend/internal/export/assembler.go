package export

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	reFence = regexp.MustCompile("(?s)```([a-zA-Z0-9_+-]*)\\n(.*?)```")
	reHead  = regexp.MustCompile(`(?m)^(#{1,6})\s+(.+)$`)
)

type Assembler struct {
	db *sql.DB
}

func NewAssembler(db *sql.DB) *Assembler {
	return &Assembler{db: db}
}

type AssembleInput struct {
	Title        string
	CollectionID *string
	Items        []AssembleItem
}

type AssembleItem struct {
	DocumentID   string
	ChapterTitle string
	Included     bool
	SortOrder    int
}

func (a *Assembler) Assemble(ctx context.Context, in AssembleInput) (IntermediateDocument, error) {
	doc := IntermediateDocument{
		Version:            "1.0",
		Title:              in.Title,
		Locale:             "zh-CN",
		CreatedAt:          time.Now().UTC().Format(time.RFC3339),
		SourceCollectionID: in.CollectionID,
		Sections:           []Section{},
		Assets:             []Asset{},
	}
	if doc.Title == "" {
		doc.Title = "组合文档"
	}

	for _, item := range in.Items {
		if !item.Included {
			continue
		}
		var title, typ, raw, norm string
		err := a.db.QueryRowContext(ctx, `
SELECT title, type, raw_content, normalized_content FROM documents WHERE id = ?`, item.DocumentID).
			Scan(&title, &typ, &raw, &norm)
		if err == sql.ErrNoRows {
			return IntermediateDocument{}, fmt.Errorf("document not found: %s", item.DocumentID)
		}
		if err != nil {
			return IntermediateDocument{}, err
		}
		body := norm
		if strings.TrimSpace(body) == "" {
			body = raw
		}
		heading := item.ChapterTitle
		if heading == "" {
			heading = title
		}
		sec := Section{
			ID:      "sec-" + uuid.NewString()[:8],
			Heading: heading,
			Level:   1,
			Blocks: []Block{
				{Type: "document_ref", DocumentID: item.DocumentID, Title: title},
			},
		}
		sec.Blocks = append(sec.Blocks, parseContent(body, typ)...)

		rows, err := a.db.QueryContext(ctx, `
SELECT id, relative_path, COALESCE(mime_type,''), content_hash, file_name
FROM attachments WHERE document_id = ?`, item.DocumentID)
		if err != nil {
			return IntermediateDocument{}, err
		}
		for rows.Next() {
			var id, rel, mime, hash, name string
			if err := rows.Scan(&id, &rel, &mime, &hash, &name); err != nil {
				_ = rows.Close()
				return IntermediateDocument{}, err
			}
			doc.Assets = append(doc.Assets, Asset{
				AttachmentID: id, RelativePath: rel, MimeType: mime, ContentHash: hash,
			})
			if strings.HasPrefix(mime, "image/") || looksImage(rel) {
				sec.Blocks = append(sec.Blocks, Block{
					Type: "image", Alt: name, AttachmentID: id, RelativePath: rel, MimeType: mime,
				})
			}
		}
		_ = rows.Close()
		doc.Sections = append(doc.Sections, sec)
	}
	return doc, nil
}

func parseContent(body, typ string) []Block {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if typ == "code" {
		return []Block{{Type: "code", Language: "", Code: body}}
	}
	if typ == "plain_text" {
		return []Block{{Type: "paragraph", Text: body}}
	}
	// Prefer structured parse; keep leftover as raw_markdown.
	var blocks []Block
	rest := body
	for {
		loc := reFence.FindStringSubmatchIndex(rest)
		if loc == nil {
			break
		}
		before := rest[:loc[0]]
		blocks = append(blocks, parseMarkdownChunk(before)...)
		lang := rest[loc[2]:loc[3]]
		code := rest[loc[4]:loc[5]]
		blocks = append(blocks, Block{Type: "code", Language: lang, Code: code})
		rest = rest[loc[1]:]
	}
	blocks = append(blocks, parseMarkdownChunk(rest)...)
	if len(blocks) == 0 && strings.TrimSpace(body) != "" {
		blocks = append(blocks, Block{Type: "raw_markdown", Markdown: body})
	}
	return blocks
}

func parseMarkdownChunk(s string) []Block {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var blocks []Block
	lines := strings.Split(s, "\n")
	var para []string
	flush := func() {
		if len(para) == 0 {
			return
		}
		blocks = append(blocks, Block{Type: "paragraph", Text: strings.Join(para, "\n")})
		para = nil
	}
	for _, line := range lines {
		if m := reHead.FindStringSubmatch(line); m != nil {
			flush()
			blocks = append(blocks, Block{Type: "heading", Level: len(m[1]), Text: m[2]})
			continue
		}
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		para = append(para, line)
	}
	flush()
	return blocks
}

func looksImage(path string) bool {
	l := strings.ToLower(path)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg"} {
		if strings.HasSuffix(l, ext) {
			return true
		}
	}
	return false
}
