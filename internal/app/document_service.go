package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"fileforge-desktop/internal/document"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/platform/mimetype"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	// documentReadLimitBytes caps the document the editor will open. A document
	// embeds its images, so the ceiling is generous but still bounded.
	documentReadLimitBytes = 20 << 20
	// documentImageLimitBytes caps one picked image, matching the model's
	// per-image limit so anything the picker accepts also validates.
	documentImageLimitBytes = 10 << 20
	// documentFileMode is the permission of every file the service writes.
	documentFileMode = 0o644

	documentExtension = ".ffdoc"
)

// documentExportExtensions maps the accepted export format to its extension.
var documentExportExtensions = map[string]string{
	"md":   ".md",
	"docx": ".docx",
	"pdf":  ".pdf",
}

// documentOpenDialog asks for one file and returns an empty path when the user
// cancels. It is a function so tests never open a native dialog.
type documentOpenDialog func(title string, filters []application.FileFilter) (string, error)

// documentSaveDialog asks where to write one file and returns an empty path
// when the user cancels.
type documentSaveDialog func(title, defaultFilename string, filters []application.FileFilter) (string, error)

// documentServiceDeps collects the optional dialog overrides. A nil field falls
// back to the production native dialog.
type documentServiceDeps struct {
	openFile documentOpenDialog
	saveFile documentSaveDialog
}

// DocumentService exposes the document editor's file operations: open, save,
// export to Markdown, DOCX or PDF, and picking an image to embed.
type DocumentService struct {
	openFile documentOpenDialog
	saveFile documentSaveDialog
}

// NewDocumentService builds the service with the native dialogs.
func NewDocumentService() *DocumentService {
	return newDocumentService(documentServiceDeps{})
}

// newDocumentService builds the service from overridable deps.
func newDocumentService(deps documentServiceDeps) *DocumentService {
	if deps.openFile == nil {
		deps.openFile = promptDocumentOpen
	}
	if deps.saveFile == nil {
		deps.saveFile = promptDocumentSave
	}

	return &DocumentService{openFile: deps.openFile, saveFile: deps.saveFile}
}

// OpenDocument asks for a .ffdoc file, parses it and returns the normalized
// JSON so the editor receives every setting with its default already applied.
// A cancelled dialog is a neutral response, not an error.
func (s *DocumentService) OpenDocument() models.DocumentOpenResponse {
	path, dialogErr := s.openFile("Open a document", []application.FileFilter{
		{DisplayName: "FileForge documents (*.ffdoc)", Pattern: "*" + documentExtension},
		{DisplayName: "JSON documents (*.json)", Pattern: "*.json"},
	})
	if dialogErr != nil {
		log.Printf("app.document.open.dialog.failed err=%v", dialogErr)
		return models.DocumentOpenResponse{Message: "The open dialog could not be shown."}
	}

	path = strings.TrimSpace(path)
	if path == "" {
		return models.DocumentOpenResponse{Canceled: true, Message: "Document open canceled."}
	}

	info, statErr := os.Stat(path)
	if statErr != nil || info.IsDir() {
		log.Printf("app.document.open.stat.failed path=%q err=%v", path, statErr)
		return models.DocumentOpenResponse{Message: "The document is no longer available."}
	}
	if info.Size() > documentReadLimitBytes {
		return models.DocumentOpenResponse{
			Message: fmt.Sprintf("This document is %s; the limit is %s.", megabytes(info.Size()), megabytes(documentReadLimitBytes)),
		}
	}

	data, readErr := readDocumentFile(path, documentReadLimitBytes)
	if readErr != nil {
		log.Printf("app.document.open.read.failed path=%q err=%v", path, readErr)
		return models.DocumentOpenResponse{Message: "The document could not be read."}
	}

	doc, parseErr := document.Parse(data)
	if parseErr != nil {
		log.Printf("app.document.open.parse.failed path=%q err=%v", path, parseErr)
		return models.DocumentOpenResponse{Message: "This file is not a valid FileForge document."}
	}

	normalized, marshalErr := json.Marshal(doc)
	if marshalErr != nil {
		log.Printf("app.document.open.marshal.failed path=%q err=%v", path, marshalErr)
		return models.DocumentOpenResponse{Message: "The document could not be opened."}
	}

	return models.DocumentOpenResponse{
		Success: true,
		Message: "Document opened.",
		Path:    absoluteDocumentPath(path),
		Content: string(normalized),
	}
}

// ImportMarkdown asks for a Markdown file, converts it to the canonical model
// and returns the normalized JSON. Relative image paths resolve against the
// file's own directory. Warnings describe everything the conversion could not
// represent; they never fail the import.
func (s *DocumentService) ImportMarkdown() models.DocumentOpenResponse {
	return s.importDocument(
		"Import a Markdown document",
		[]application.FileFilter{
			{DisplayName: "Markdown documents (*.md, *.markdown)", Pattern: "*.md;*.markdown"},
		},
		func(data []byte, baseDir string) (*document.Document, []string, error) {
			return document.ImportMarkdown(data, document.ImportOptions{BaseDir: baseDir})
		},
		"This file is not a valid Markdown document.",
	)
}

// ImportDOCX asks for a Word package, converts it to the canonical model and
// returns the normalized JSON. Warnings describe everything the conversion
// could not represent; they never fail the import.
func (s *DocumentService) ImportDOCX() models.DocumentOpenResponse {
	return s.importDocument(
		"Import a DOCX document",
		[]application.FileFilter{
			{DisplayName: "Word documents (*.docx)", Pattern: "*.docx"},
		},
		func(data []byte, _ string) (*document.Document, []string, error) {
			return document.ImportDOCX(data)
		},
		"This file is not a valid DOCX document.",
	)
}

// importDocument is the shared body of the two import dialogs: pick a file,
// read it with the same cap as an editor document, convert it and return the
// normalized JSON. A cancelled dialog is a neutral response, not an error.
func (s *DocumentService) importDocument(
	title string,
	filters []application.FileFilter,
	importer func(data []byte, baseDir string) (*document.Document, []string, error),
	invalidMessage string,
) models.DocumentOpenResponse {
	path, dialogErr := s.openFile(title, filters)
	if dialogErr != nil {
		log.Printf("app.document.import.dialog.failed err=%v", dialogErr)
		return models.DocumentOpenResponse{Message: "The import dialog could not be shown."}
	}

	path = strings.TrimSpace(path)
	if path == "" {
		return models.DocumentOpenResponse{Canceled: true, Message: "Import canceled.", Warnings: []string{}}
	}

	info, statErr := os.Stat(path)
	if statErr != nil || info.IsDir() {
		log.Printf("app.document.import.stat.failed path=%q err=%v", path, statErr)
		return models.DocumentOpenResponse{Message: "The document is no longer available.", Warnings: []string{}}
	}
	if info.Size() > documentReadLimitBytes {
		return models.DocumentOpenResponse{
			Message:  fmt.Sprintf("This document is %s; the limit is %s.", megabytes(info.Size()), megabytes(documentReadLimitBytes)),
			Warnings: []string{},
		}
	}

	data, readErr := readDocumentFile(path, documentReadLimitBytes)
	if readErr != nil {
		log.Printf("app.document.import.read.failed path=%q err=%v", path, readErr)
		return models.DocumentOpenResponse{Message: "The document could not be read.", Warnings: []string{}}
	}

	doc, warnings, importErr := importer(data, filepath.Dir(path))
	if importErr != nil {
		log.Printf("app.document.import.convert.failed path=%q err=%v", path, importErr)
		return models.DocumentOpenResponse{Message: invalidMessage, Warnings: []string{}}
	}
	if warnings == nil {
		warnings = []string{}
	}

	normalized, marshalErr := json.Marshal(doc)
	if marshalErr != nil {
		log.Printf("app.document.import.marshal.failed path=%q err=%v", path, marshalErr)
		return models.DocumentOpenResponse{Message: "The document could not be imported.", Warnings: []string{}}
	}

	message := "Document imported."
	if len(warnings) == 1 {
		message = "Document imported with 1 warning."
	} else if len(warnings) > 1 {
		message = fmt.Sprintf("Document imported with %d warnings.", len(warnings))
	}

	return models.DocumentOpenResponse{
		Success:  true,
		Message:  message,
		Path:     absoluteDocumentPath(path),
		Content:  string(normalized),
		Warnings: warnings,
	}
}

// SaveDocument validates the document and writes it atomically. An empty Path
// opens the save dialog with the document title as the default name.
func (s *DocumentService) SaveDocument(req models.DocumentSaveRequest) models.DocumentSaveResponse {
	doc, parseErr := document.Parse([]byte(req.Content))
	if parseErr != nil {
		log.Printf("app.document.save.invalid err=%v", parseErr)
		return models.DocumentSaveResponse{Message: "The document has invalid content and was not saved."}
	}

	path := strings.TrimSpace(req.Path)
	if path == "" {
		chosen, dialogErr := s.saveFile(
			"Save document",
			documentFilename(doc.Settings.Title, documentExtension),
			[]application.FileFilter{{DisplayName: "FileForge documents (*.ffdoc)", Pattern: "*" + documentExtension}},
		)
		if dialogErr != nil {
			log.Printf("app.document.save.dialog.failed err=%v", dialogErr)
			return models.DocumentSaveResponse{Message: "The save dialog could not be shown."}
		}
		path = strings.TrimSpace(chosen)
		if path == "" {
			return models.DocumentSaveResponse{Canceled: true, Message: "Save canceled."}
		}
	}

	path = withDocumentExtension(path, documentExtension)

	// Store the normalized document so the file on disk always carries the
	// defaults the editor and every exporter rely on.
	data, marshalErr := json.Marshal(doc)
	if marshalErr != nil {
		log.Printf("app.document.save.marshal.failed err=%v", marshalErr)
		return models.DocumentSaveResponse{Message: "The document could not be saved."}
	}

	if writeErr := fsx.WriteAtomic(path, data, documentFileMode); writeErr != nil {
		log.Printf("app.document.save.write.failed err=%v", writeErr)
		return models.DocumentSaveResponse{Message: "The document could not be saved."}
	}

	return models.DocumentSaveResponse{
		Success: true,
		Message: "Document saved.",
		Path:    absoluteDocumentPath(path),
	}
}

// ExportDocument renders the document in the requested format and writes it
// atomically. The Markdown export writes embedded images next to the file and
// reports the assets directory it created.
func (s *DocumentService) ExportDocument(req models.DocumentExportRequest) models.DocumentExportResponse {
	format := strings.ToLower(strings.TrimSpace(req.Format))
	extension, ok := documentExportExtensions[format]
	if !ok {
		return models.DocumentExportResponse{Message: "Export format must be md, docx or pdf."}
	}

	doc, parseErr := document.Parse([]byte(req.Content))
	if parseErr != nil {
		log.Printf("app.document.export.invalid format=%s err=%v", format, parseErr)
		return models.DocumentExportResponse{Message: "The document has invalid content and was not exported."}
	}

	path := strings.TrimSpace(req.OutputPath)
	if path == "" {
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = doc.Settings.Title
		}
		chosen, dialogErr := s.saveFile(
			"Export document as "+strings.ToUpper(format),
			documentFilename(title, extension),
			[]application.FileFilter{{DisplayName: strings.ToUpper(format) + " files (*" + extension + ")", Pattern: "*" + extension}},
		)
		if dialogErr != nil {
			log.Printf("app.document.export.dialog.failed format=%s err=%v", format, dialogErr)
			return models.DocumentExportResponse{Message: "The save dialog could not be shown."}
		}
		path = strings.TrimSpace(chosen)
		if path == "" {
			return models.DocumentExportResponse{Canceled: true, Message: "Export canceled."}
		}
	}

	finalPath, extensionOK := pathWithDocumentExtension(path, extension)
	if !extensionOK {
		return models.DocumentExportResponse{
			Message: fmt.Sprintf("Use a %s file name for the %s export.", extension, strings.ToUpper(format)),
		}
	}

	assetsDir := ""
	var data []byte
	var exportErr error

	switch format {
	case "md":
		if documentHasImages(doc) {
			assetsDir = documentAssetsDir(finalPath)
		}
		data, exportErr = doc.Markdown(document.MarkdownOptions{AssetsDir: assetsDir})
	case "docx":
		data, exportErr = doc.DOCX()
	case "pdf":
		data, exportErr = doc.PDF()
	}
	if exportErr != nil {
		log.Printf("app.document.export.render.failed format=%s err=%v", format, exportErr)
		return models.DocumentExportResponse{Message: "The document could not be exported."}
	}

	if writeErr := fsx.WriteAtomic(finalPath, data, documentFileMode); writeErr != nil {
		log.Printf("app.document.export.write.failed format=%s err=%v", format, writeErr)
		return models.DocumentExportResponse{Message: "The exported file could not be written."}
	}

	response := models.DocumentExportResponse{
		Success: true,
		Message: "Document exported.",
		Path:    absoluteDocumentPath(finalPath),
	}
	if assetsDir != "" {
		response.AssetsDir = absoluteDocumentPath(assetsDir)
	}

	return response
}

// PickImage asks for one image and returns it as a data URL ready to embed in
// the document. The MIME type comes from the bytes, not from the extension.
func (s *DocumentService) PickImage() models.DocumentImageResponse {
	path, dialogErr := s.openFile("Choose an image", []application.FileFilter{
		{DisplayName: "Images (*.png, *.jpg, *.jpeg, *.gif, *.webp)", Pattern: "*.png;*.jpg;*.jpeg;*.gif;*.webp"},
	})
	if dialogErr != nil {
		log.Printf("app.document.image.dialog.failed err=%v", dialogErr)
		return models.DocumentImageResponse{Message: "The image dialog could not be shown."}
	}

	path = strings.TrimSpace(path)
	if path == "" {
		return models.DocumentImageResponse{Canceled: true, Message: "Image selection canceled."}
	}

	info, statErr := os.Stat(path)
	if statErr != nil || info.IsDir() {
		log.Printf("app.document.image.stat.failed path=%q err=%v", path, statErr)
		return models.DocumentImageResponse{Message: "The image is no longer available."}
	}
	if info.Size() > documentImageLimitBytes {
		return models.DocumentImageResponse{
			Message: fmt.Sprintf("This image is %s; the limit is %s.", megabytes(info.Size()), megabytes(documentImageLimitBytes)),
		}
	}

	data, readErr := readDocumentFile(path, documentImageLimitBytes)
	if readErr != nil {
		log.Printf("app.document.image.read.failed path=%q err=%v", path, readErr)
		return models.DocumentImageResponse{Message: "The image could not be read."}
	}

	mime := mimetype.Detect(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		log.Printf("app.document.image.unsupported path=%q mime=%q", path, mime)
		return models.DocumentImageResponse{Message: "Choose a PNG, JPEG, GIF or WebP image."}
	}

	width, height := 0, 0
	// The standard library has no WebP decoder, so a WebP image reports its
	// size as unknown instead of failing the pick.
	if mime != "image/webp" {
		config, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if decodeErr != nil {
			log.Printf("app.document.image.decode.failed path=%q mime=%q err=%v", path, mime, decodeErr)
			return models.DocumentImageResponse{Message: "The selected file is not a readable image."}
		}
		width, height = config.Width, config.Height
	}

	return models.DocumentImageResponse{
		Success:   true,
		Message:   "Image loaded.",
		DataURL:   "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data),
		Name:      filepath.Base(path),
		MimeType:  mime,
		Width:     width,
		Height:    height,
		SizeBytes: int64(len(data)),
	}
}

// promptDocumentOpen is the production open dialog.
func promptDocumentOpen(title string, filters []application.FileFilter) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("dialogs are only available in the desktop app")
	}

	dialog := app.Dialog.OpenFile()
	dialog.SetOptions(&application.OpenFileDialogOptions{
		Title:                title,
		CanChooseFiles:       true,
		CanChooseDirectories: false,
		ResolvesAliases:      true,
		Filters:              filters,
	})

	return dialog.PromptForSingleSelection()
}

// promptDocumentSave is the production save dialog.
func promptDocumentSave(title, defaultFilename string, filters []application.FileFilter) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("dialogs are only available in the desktop app")
	}

	dialog := app.Dialog.SaveFile()
	dialog.SetOptions(&application.SaveFileDialogOptions{
		Title:                title,
		Filename:             strings.TrimSpace(defaultFilename),
		CanCreateDirectories: true,
		Filters:              filters,
	})

	return dialog.PromptForSingleSelection()
}

// readDocumentFile reads at most limit bytes and reports a file that grew past
// the cap as an error instead of returning a truncated body.
func readDocumentFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("file exceeds the size limit")
	}

	return data, nil
}

// documentFilename derives a safe default file name from a document title.
func documentFilename(title, extension string) string {
	name := sanitizeDocumentName(title)
	if name == "" {
		name = "document"
	}

	return name + extension
}

// sanitizeDocumentName turns a title into a file name stem: path separators and
// reserved characters become spaces, whitespace runs collapse, and the result
// is capped so the dialog stays readable.
func sanitizeDocumentName(title string) string {
	var builder strings.Builder
	lastSpace := false

	for _, r := range strings.TrimSpace(title) {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			r = ' '
		}
		if unicode.IsSpace(r) {
			if !lastSpace && builder.Len() > 0 {
				builder.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		builder.WriteRune(r)
		lastSpace = false
	}

	name := strings.Trim(builder.String(), " .-")
	if runes := []rune(name); len(runes) > 80 {
		name = strings.TrimRight(string(runes[:80]), " .-")
	}

	return name
}

// withDocumentExtension appends extension when the path has none and replaces a
// different one, so a saved document always ends in .ffdoc.
func withDocumentExtension(path, extension string) string {
	current := filepath.Ext(path)
	if strings.EqualFold(current, extension) {
		return path
	}
	if current == "" {
		return path + extension
	}

	return strings.TrimSuffix(path, current) + extension
}

// pathWithDocumentExtension appends extension when the path has none and
// reports a mismatched extension so an export never silently renames the file.
func pathWithDocumentExtension(path, extension string) (string, bool) {
	current := filepath.Ext(path)
	switch {
	case strings.EqualFold(current, extension):
		return path, true
	case current == "":
		return path + extension, true
	default:
		return path, false
	}
}

// documentAssetsDir is the directory the Markdown export writes embedded images
// into: <dir>/<stem>_assets next to the exported file.
func documentAssetsDir(path string) string {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

	return filepath.Join(filepath.Dir(path), stem+"_assets")
}

// documentHasImages reports whether any block embeds an image, which decides
// whether the Markdown export needs an assets directory.
func documentHasImages(doc *document.Document) bool {
	var walk func(nodes []document.Node) bool
	walk = func(nodes []document.Node) bool {
		for _, node := range nodes {
			if node.Type == "image" || walk(node.Content) {
				return true
			}
		}

		return false
	}

	return walk(doc.Content.Content)
}

// absoluteDocumentPath returns the path the response reports. The UI shows the
// file it just wrote, so an absolute path is what it needs; a resolution error
// keeps the original path rather than inventing one.
func absoluteDocumentPath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}

	return absolute
}

// megabytes renders a byte count for a user-facing size message.
func megabytes(bytes int64) string {
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
}
