package export

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/signintech/gopdf"
)

// renderPDF renders via gopdf. Prefers a system CJK TTF (or OK_PDF_FONT_PATH).
func renderPDF(doc IntermediateDocument) (RenderResult, error) {
	pdf := gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	pdf.AddPage()

	fontPath, err := resolvePDFFont()
	if err != nil {
		return RenderResult{}, err
	}
	if err := pdf.AddTTFFont("body", fontPath); err != nil {
		return RenderResult{}, fmt.Errorf("load font %s: %w", fontPath, err)
	}
	if err := pdf.SetFont("body", "", 12); err != nil {
		return RenderResult{}, err
	}

	left, top, width, lineH := 40.0, 40.0, 515.0, 18.0
	y := top
	writeWrapped := func(text string, size float64) error {
		if err := pdf.SetFont("body", "", size); err != nil {
			return err
		}
		for _, para := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
			lines, err := pdf.SplitText(para, width)
			if err != nil {
				// SplitText may fail on empty; write empty line.
				lines = []string{""}
			}
			if para == "" {
				lines = []string{""}
			}
			for _, line := range lines {
				if y > 800 {
					pdf.AddPage()
					y = top
				}
				pdf.SetX(left)
				pdf.SetY(y)
				if err := pdf.Cell(nil, line); err != nil {
					return err
				}
				y += lineH
			}
		}
		y += 4
		return nil
	}

	if err := writeWrapped(doc.Title, 18); err != nil {
		return RenderResult{}, err
	}
	y += 6
	for _, sec := range doc.Sections {
		if err := writeWrapped(sec.Heading, 14); err != nil {
			return RenderResult{}, err
		}
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "heading":
				if err := writeWrapped(blk.Text, 13); err != nil {
					return RenderResult{}, err
				}
			case "paragraph", "document_ref":
				t := blk.Text
				if blk.Type == "document_ref" {
					t = "source: " + blk.Title
				}
				if err := writeWrapped(t, 11); err != nil {
					return RenderResult{}, err
				}
			case "code", "raw_markdown":
				t := blk.Code
				if t == "" {
					t = blk.Markdown
				}
				if err := writeWrapped(t, 10); err != nil {
					return RenderResult{}, err
				}
			case "list":
				for _, it := range blk.Items {
					if err := writeWrapped("• "+it, 11); err != nil {
						return RenderResult{}, err
					}
				}
			case "image":
				if err := writeWrapped("[image] "+blk.RelativePath, 11); err != nil {
					return RenderResult{}, err
				}
			case "table":
				if len(blk.Headers) > 0 {
					if err := writeWrapped(strings.Join(blk.Headers, " | "), 11); err != nil {
						return RenderResult{}, err
					}
				}
				for _, row := range blk.Rows {
					if err := writeWrapped(strings.Join(row, " | "), 11); err != nil {
						return RenderResult{}, err
					}
				}
			}
		}
	}

	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return RenderResult{}, err
	}
	return RenderResult{
		FileName: "document.pdf",
		MimeType: "application/pdf",
		Bytes:    buf.Bytes(),
	}, nil
}

func resolvePDFFont() (string, error) {
	if p := os.Getenv("OK_PDF_FONT_PATH"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("OK_PDF_FONT_PATH not found: %s", p)
	}
	candidates := pdfFontCandidates()
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("no CJK TTF found; set OK_PDF_FONT_PATH to a .ttf font file")
}

func pdfFontCandidates() []string {
	switch runtime.GOOS {
	case "windows":
		root := os.Getenv("WINDIR")
		if root == "" {
			root = `C:\Windows`
		}
		fonts := filepath.Join(root, "Fonts")
		return []string{
			filepath.Join(fonts, "simhei.ttf"),
			filepath.Join(fonts, "simkai.ttf"),
			filepath.Join(fonts, "Deng.ttf"),
			filepath.Join(fonts, "msyh.ttf"),
		}
	case "darwin":
		return []string{
			"/System/Library/Fonts/PingFang.ttc",
			"/Library/Fonts/Arial Unicode.ttf",
			"/System/Library/Fonts/STHeiti Light.ttc",
		}
	default: // linux
		return []string{
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			"/usr/share/fonts/truetype/arphic/uming.ttc",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		}
	}
}
