package export

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"strings"
)

func renderDOCX(doc IntermediateDocument) (RenderResult, error) {
	var body strings.Builder
	body.WriteString(xmlPara(doc.Title, true))
	for _, sec := range doc.Sections {
		body.WriteString(xmlPara(sec.Heading, true))
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "heading", "paragraph", "document_ref":
				t := blk.Text
				if blk.Type == "document_ref" {
					t = "source: " + blk.Title
				}
				body.WriteString(xmlPara(t, blk.Type == "heading"))
			case "code", "raw_markdown":
				t := blk.Code
				if t == "" {
					t = blk.Markdown
				}
				for _, line := range strings.Split(t, "\n") {
					body.WriteString(xmlPara(line, false))
				}
			case "list":
				for _, it := range blk.Items {
					body.WriteString(xmlPara("• "+it, false))
				}
			case "image":
				body.WriteString(xmlPara("[image] "+blk.RelativePath, false))
			}
		}
	}

	documentXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>%s<w:sectPr/></w:body>
</w:document>`, body.String())

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/document.xml": documentXML,
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			return RenderResult{}, err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return RenderResult{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return RenderResult{}, err
	}
	return RenderResult{
		FileName: "document.docx",
		MimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		Bytes:    buf.Bytes(),
	}, nil
}

func xmlPara(text string, bold bool) string {
	runProps := ""
	if bold {
		runProps = "<w:rPr><w:b/></w:rPr>"
	}
	return fmt.Sprintf(`<w:p><w:r>%s<w:t xml:space="preserve">%s</w:t></w:r></w:p>`, runProps, xmlEscape(text))
}

func xmlEscape(s string) string {
	return html.EscapeString(s)
}

func renderPPTX(doc IntermediateDocument) (RenderResult, error) {
	slides := make([]string, 0, len(doc.Sections)+1)
	slides = append(slides, pptxSlide(1, doc.Title, "OpenKnowledge Export"))
	for i, sec := range doc.Sections {
		var content strings.Builder
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "paragraph", "heading":
				content.WriteString(blk.Text)
				content.WriteString("\n")
			case "code":
				content.WriteString(blk.Code)
				content.WriteString("\n")
			case "raw_markdown":
				content.WriteString(blk.Markdown)
				content.WriteString("\n")
			}
		}
		text := strings.TrimSpace(content.String())
		if len([]rune(text)) > 500 {
			text = string([]rune(text)[:500]) + "…"
		}
		slides = append(slides, pptxSlide(i+2, sec.Heading, text))
	}

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)

	var contentTypes strings.Builder
	contentTypes.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>
`)
	var pres strings.Builder
	pres.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:presentation xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
 xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
  <p:sldIdLst>
`)
	var rels strings.Builder
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
`)
	for i := range slides {
		n := i + 1
		contentTypes.WriteString(fmt.Sprintf(
			`<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`+"\n", n))
		pres.WriteString(fmt.Sprintf(`<p:sldId id="%d" r:id="rId%d"/>`+"\n", 255+n, n))
		rels.WriteString(fmt.Sprintf(
			`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`+"\n", n, n))
		w, err := zw.Create(fmt.Sprintf("ppt/slides/slide%d.xml", n))
		if err != nil {
			return RenderResult{}, err
		}
		if _, err := w.Write([]byte(slides[i])); err != nil {
			return RenderResult{}, err
		}
	}
	contentTypes.WriteString("</Types>")
	pres.WriteString(`</p:sldIdLst></p:presentation>`)
	rels.WriteString("</Relationships>")

	files := map[string]string{
		"[Content_Types].xml":     contentTypes.String(),
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
</Relationships>`,
		"ppt/presentation.xml":    pres.String(),
		"ppt/_rels/presentation.xml.rels": rels.String(),
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			return RenderResult{}, err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return RenderResult{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return RenderResult{}, err
	}
	return RenderResult{
		FileName: "document.pptx",
		MimeType: "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		Bytes:    buf.Bytes(),
	}, nil
}

func pptxSlide(n int, title, body string) string {
	_ = n
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
 xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
  <p:cSld>
    <p:spTree>
      <p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>
      <p:grpSpPr/>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="2" name="Title"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
        <p:spPr/>
        <p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:t>%s</a:t></a:r></a:p></p:txBody>
      </p:sp>
      <p:sp>
        <p:nvSpPr><p:cNvPr id="3" name="Body"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>
        <p:spPr/>
        <p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:t>%s</a:t></a:r></a:p></p:txBody>
      </p:sp>
    </p:spTree>
  </p:cSld>
  <p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>
</p:sld>`, xmlEscape(title), xmlEscape(body))
}
