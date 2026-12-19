package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"path/filepath"
	"strings"
)

type RenderResult struct {
	FileName string
	MimeType string
	Bytes    []byte
	Extra    map[string][]byte // optional sidecar files (e.g. assets)
}

func Render(format string, doc IntermediateDocument) (RenderResult, error) {
	switch strings.ToLower(format) {
	case "markdown", "md":
		return renderMarkdown(doc), nil
	case "txt", "text":
		return renderTXT(doc), nil
	case "html":
		return renderHTML(doc), nil
	case "json":
		return renderJSON(doc)
	case "docx":
		return renderDOCX(doc)
	case "pdf":
		return renderPDF(doc)
	case "pptx":
		return renderPPTX(doc)
	default:
		return RenderResult{}, fmt.Errorf("unsupported format: %s", format)
	}
}

func renderJSON(doc IntermediateDocument) (RenderResult, error) {
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return RenderResult{}, err
	}
	return RenderResult{FileName: "document.json", MimeType: "application/json", Bytes: b}, nil
}

func renderMarkdown(doc IntermediateDocument) RenderResult {
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(doc.Title)
	b.WriteString("\n\n")
	for _, sec := range doc.Sections {
		b.WriteString(strings.Repeat("#", max(1, sec.Level)))
		b.WriteString(" ")
		b.WriteString(sec.Heading)
		b.WriteString("\n\n")
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "heading":
				b.WriteString(strings.Repeat("#", max(1, blk.Level)))
				b.WriteString(" ")
				b.WriteString(blk.Text)
				b.WriteString("\n\n")
			case "paragraph":
				b.WriteString(blk.Text)
				b.WriteString("\n\n")
			case "code":
				b.WriteString("```")
				b.WriteString(blk.Language)
				b.WriteString("\n")
				b.WriteString(blk.Code)
				if !strings.HasSuffix(blk.Code, "\n") {
					b.WriteString("\n")
				}
				b.WriteString("```\n\n")
			case "raw_markdown":
				b.WriteString(blk.Markdown)
				b.WriteString("\n\n")
			case "image":
				alt := blk.Alt
				if alt == "" {
					alt = filepath.Base(blk.RelativePath)
				}
				b.WriteString(fmt.Sprintf("![%s](assets/%s)\n\n", alt, filepath.Base(blk.RelativePath)))
			case "list":
				for i, it := range blk.Items {
					if blk.Ordered {
						b.WriteString(fmt.Sprintf("%d. %s\n", i+1, it))
					} else {
						b.WriteString("- ")
						b.WriteString(it)
						b.WriteString("\n")
					}
				}
				b.WriteString("\n")
			case "document_ref":
				b.WriteString(fmt.Sprintf("> source: %s (%s)\n\n", blk.Title, blk.DocumentID))
			case "table":
				if len(blk.Headers) > 0 {
					b.WriteString("| " + strings.Join(blk.Headers, " | ") + " |\n")
					sep := make([]string, len(blk.Headers))
					for i := range sep {
						sep[i] = "---"
					}
					b.WriteString("| " + strings.Join(sep, " | ") + " |\n")
				}
				for _, row := range blk.Rows {
					b.WriteString("| " + strings.Join(row, " | ") + " |\n")
				}
				b.WriteString("\n")
			}
		}
	}
	return RenderResult{FileName: "document.md", MimeType: "text/markdown; charset=utf-8", Bytes: []byte(b.String())}
}

func renderTXT(doc IntermediateDocument) RenderResult {
	var b strings.Builder
	b.WriteString(doc.Title)
	b.WriteString("\n")
	b.WriteString(strings.Repeat("=", len([]rune(doc.Title))))
	b.WriteString("\n\n")
	for _, sec := range doc.Sections {
		b.WriteString(sec.Heading)
		b.WriteString("\n")
		b.WriteString(strings.Repeat("-", len([]rune(sec.Heading))))
		b.WriteString("\n\n")
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "heading", "paragraph":
				b.WriteString(blk.Text)
				b.WriteString("\n\n")
			case "code":
				b.WriteString(blk.Code)
				b.WriteString("\n\n")
			case "raw_markdown":
				b.WriteString(blk.Markdown)
				b.WriteString("\n\n")
			case "list":
				for _, it := range blk.Items {
					b.WriteString("• ")
					b.WriteString(it)
					b.WriteString("\n")
				}
				b.WriteString("\n")
			case "image":
				b.WriteString("[image: ")
				b.WriteString(blk.RelativePath)
				b.WriteString("]\n\n")
			case "document_ref":
				b.WriteString("[source] ")
				b.WriteString(blk.Title)
				b.WriteString("\n\n")
			}
		}
	}
	return RenderResult{FileName: "document.txt", MimeType: "text/plain; charset=utf-8", Bytes: []byte(b.String())}
}

func renderHTML(doc IntermediateDocument) RenderResult {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\"><head><meta charset=\"utf-8\">")
	b.WriteString("<title>")
	b.WriteString(html.EscapeString(doc.Title))
	b.WriteString("</title><style>body{font-family:sans-serif;max-width:860px;margin:24px auto;line-height:1.6}pre{background:#f6f8fa;padding:12px;overflow:auto}code{font-family:ui-monospace,monospace}</style></head><body>\n")
	b.WriteString("<h1>")
	b.WriteString(html.EscapeString(doc.Title))
	b.WriteString("</h1>\n")
	for _, sec := range doc.Sections {
		b.WriteString(fmt.Sprintf("<h%d>%s</h%d>\n", max(1, sec.Level), html.EscapeString(sec.Heading), max(1, sec.Level)))
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "heading":
				lv := max(1, blk.Level)
				b.WriteString(fmt.Sprintf("<h%d>%s</h%d>\n", lv, html.EscapeString(blk.Text), lv))
			case "paragraph":
				b.WriteString("<p>")
				b.WriteString(html.EscapeString(blk.Text))
				b.WriteString("</p>\n")
			case "code":
				b.WriteString("<pre><code>")
				b.WriteString(html.EscapeString(blk.Code))
				b.WriteString("</code></pre>\n")
			case "raw_markdown":
				b.WriteString("<pre>")
				b.WriteString(html.EscapeString(blk.Markdown))
				b.WriteString("</pre>\n")
			case "image":
				b.WriteString(fmt.Sprintf(`<p><img alt="%s" src="assets/%s"></p>\n`, html.EscapeString(blk.Alt), html.EscapeString(filepath.Base(blk.RelativePath))))
			case "list":
				tag := "ul"
				if blk.Ordered {
					tag = "ol"
				}
				b.WriteString("<" + tag + ">\n")
				for _, it := range blk.Items {
					b.WriteString("<li>")
					b.WriteString(html.EscapeString(it))
					b.WriteString("</li>\n")
				}
				b.WriteString("</" + tag + ">\n")
			case "document_ref":
				b.WriteString("<p><em>source: ")
				b.WriteString(html.EscapeString(blk.Title))
				b.WriteString("</em></p>\n")
			case "table":
				b.WriteString("<table border=\"1\" cellpadding=\"4\">")
				if len(blk.Headers) > 0 {
					b.WriteString("<tr>")
					for _, h := range blk.Headers {
						b.WriteString("<th>")
						b.WriteString(html.EscapeString(h))
						b.WriteString("</th>")
					}
					b.WriteString("</tr>")
				}
				for _, row := range blk.Rows {
					b.WriteString("<tr>")
					for _, c := range row {
						b.WriteString("<td>")
						b.WriteString(html.EscapeString(c))
						b.WriteString("</td>")
					}
					b.WriteString("</tr>")
				}
				b.WriteString("</table>\n")
			}
		}
	}
	b.WriteString("</body></html>")
	return RenderResult{FileName: "document.html", MimeType: "text/html; charset=utf-8", Bytes: []byte(b.String())}
}

func plainTextOf(doc IntermediateDocument) string {
	var buf bytes.Buffer
	buf.WriteString(doc.Title)
	buf.WriteString("\n\n")
	for _, sec := range doc.Sections {
		buf.WriteString(sec.Heading)
		buf.WriteString("\n")
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "heading", "paragraph":
				buf.WriteString(blk.Text)
				buf.WriteString("\n")
			case "code":
				buf.WriteString(blk.Code)
				buf.WriteString("\n")
			case "raw_markdown":
				buf.WriteString(blk.Markdown)
				buf.WriteString("\n")
			}
		}
		buf.WriteString("\n")
	}
	return buf.String()
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
