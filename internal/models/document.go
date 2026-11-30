package models

// DocumentOpenResponse carries the normalized JSON of a document the user picked
// in the native open dialog. Canceled is true when they dismissed the dialog.
// Content is the JSON to hand to the editor, never the raw file bytes. Warnings
// lists what an import could not represent; it is empty for a .ffdoc open.
type DocumentOpenResponse struct {
	Success  bool     `json:"success"`
	Canceled bool     `json:"canceled"`
	Message  string   `json:"message"`
	Path     string   `json:"path"`
	Content  string   `json:"content"`
	Warnings []string `json:"warnings,omitempty"`
}

// DocumentSaveRequest is one document body and its destination. An empty Path
// asks the backend to open the native save dialog.
type DocumentSaveRequest struct {
	Content string `json:"content"`
	Path    string `json:"path"`
}

// DocumentSaveResponse reports where the document was written. Path is empty
// when the write did not happen.
type DocumentSaveResponse struct {
	Success  bool   `json:"success"`
	Canceled bool   `json:"canceled"`
	Message  string `json:"message"`
	Path     string `json:"path"`
}

// DocumentExportRequest asks for one export. Format is "md", "docx" or "pdf".
// An empty OutputPath opens the native save dialog with the matching filter.
type DocumentExportRequest struct {
	Content    string `json:"content"`
	Format     string `json:"format"`
	OutputPath string `json:"outputPath"`
	Title      string `json:"title"`
}

// DocumentExportResponse reports the exported file. AssetsDir is set only when
// the Markdown export wrote images next to the document.
type DocumentExportResponse struct {
	Success   bool   `json:"success"`
	Canceled  bool   `json:"canceled"`
	Message   string `json:"message"`
	Path      string `json:"path"`
	AssetsDir string `json:"assetsDir"`
}

// DocumentImageResponse is one picked image ready to embed as a data URL. Width
// and Height are zero when the backend cannot decode the format (WebP).
type DocumentImageResponse struct {
	Success   bool   `json:"success"`
	Canceled  bool   `json:"canceled"`
	Message   string `json:"message"`
	DataURL   string `json:"dataUrl"`
	Name      string `json:"name"`
	MimeType  string `json:"mimeType"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	SizeBytes int64  `json:"sizeBytes"`
}
