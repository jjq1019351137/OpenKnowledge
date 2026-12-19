package export

// IntermediateDocument is the unified AST shared by all format exporters.
type IntermediateDocument struct {
	Version            string    `json:"version"`
	Title              string    `json:"title"`
	Locale             string    `json:"locale"`
	CreatedAt          string    `json:"created_at"`
	SourceCollectionID *string   `json:"source_collection_id"`
	Sections           []Section `json:"sections"`
	Assets             []Asset   `json:"assets"`
}

type Section struct {
	ID      string  `json:"id"`
	Heading string  `json:"heading"`
	Level   int     `json:"level"`
	Blocks  []Block `json:"blocks"`
}

type Block struct {
	Type         string     `json:"type"`
	Text         string     `json:"text,omitempty"`
	Level        int        `json:"level,omitempty"`
	Language     string     `json:"language,omitempty"`
	Code         string     `json:"code,omitempty"`
	Headers      []string   `json:"headers,omitempty"`
	Rows         [][]string `json:"rows,omitempty"`
	Alt          string     `json:"alt,omitempty"`
	AttachmentID string     `json:"attachment_id,omitempty"`
	RelativePath string     `json:"relative_path,omitempty"`
	MimeType     string     `json:"mime_type,omitempty"`
	Ordered      bool       `json:"ordered,omitempty"`
	Items        []string   `json:"items,omitempty"`
	Markdown     string     `json:"markdown,omitempty"`
	DocumentID   string     `json:"document_id,omitempty"`
	Title        string     `json:"title,omitempty"`
}

type Asset struct {
	AttachmentID string `json:"attachment_id"`
	RelativePath string `json:"relative_path"`
	MimeType     string `json:"mime_type"`
	ContentHash  string `json:"content_hash"`
}
