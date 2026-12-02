// EPUB to canonical document conversion.
//
// An EPUB is a ZIP with a META-INF/container.xml pointer to an OPF package. The
// OPF manifest names every resource and the spine gives the reading order, so
// the exporter follows the spine instead of the archive order. A broken spine
// entry (missing manifest item or missing file) becomes a warning and the rest
// of the book still exports.
package engine

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"strings"

	"golang.org/x/net/html"

	"fileforge-desktop/internal/document"
)

const (
	// epubMaxDocumentBytes caps one XHTML document read from the archive.
	epubMaxDocumentBytes = 64 << 20
)

type epubSource struct {
	files map[string]*zip.File
}

// epubDocument opens an EPUB and converts every spine document in order.
func epubDocument(inputPath string) (*document.Document, []string, error) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return nil, nil, markdownError(MarkdownCodeEPUBInvalid, "the EPUB file could not be read.", err)
	}

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, markdownError(MarkdownCodeEPUBInvalid, "the EPUB is not a readable ZIP package.", err)
	}

	source := &epubSource{files: make(map[string]*zip.File, len(reader.File))}
	for _, file := range reader.File {
		source.files[normalizeEPUBPath(file.Name)] = file
	}

	opfPath, err := source.packagePath()
	if err != nil {
		return nil, nil, err
	}
	opf, err := source.readXML(opfPath, 4<<20)
	if err != nil {
		return nil, nil, err
	}
	pkg := parseEPUBPackage(opf)

	title := cleanTitle(pkg.Metadata.Title)

	warnings := make([]string, 0, 4)
	manifest := make(map[string]epubItem, len(pkg.Manifest.Items))
	for _, item := range pkg.Manifest.Items {
		manifest[strings.TrimSpace(item.ID)] = item
	}

	blocks := make([]document.Node, 0, 32)
	converted := 0
	for _, reference := range pkg.Spine.Items {
		idRef := strings.TrimSpace(reference.IDRef)
		item, ok := manifest[idRef]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("Spine item %q has no manifest entry and was skipped.", idRef))
			continue
		}
		if !isXHTMLMediaType(item.MediaType) {
			warnings = append(warnings, fmt.Sprintf("Spine item %q is not XHTML and was skipped.", idRef))
			continue
		}

		documentPath := resolveEPUBReference(opfPath, item.Href)
		content, err := source.read(documentPath, epubMaxDocumentBytes)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Spine item %q was not found in the archive and was skipped.", item.Href))
			continue
		}

		builder := newHTMLModelBuilder(source.imageLoader(documentPath))
		root, parseErr := html.Parse(bytes.NewReader(content))
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("Spine item %q is not readable XHTML and was skipped.", item.Href))
			continue
		}
		body := findElement(root, "body")
		if body == nil {
			body = root
		}
		blocks = append(blocks, builder.blocksOf(body, 0)...)
		warnings = append(warnings, builder.warnings...)
		converted++
	}

	if converted == 0 {
		if len(warnings) > 0 {
			return nil, warnings, markdownError(MarkdownCodeEPUBNothingToRead, "the EPUB spine holds no readable document.", nil)
		}
		return nil, warnings, markdownError(MarkdownCodeEPUBNothingToRead, "the EPUB spine is empty.", nil)
	}

	doc := &document.Document{
		Version:  document.CurrentVersion,
		Settings: document.Settings{Title: title},
		Content:  document.Node{Type: "doc", Content: blocks},
	}
	if err := doc.Validate(); err != nil {
		return nil, warnings, err
	}

	return doc, dedupeWarnings(warnings), nil
}

type epubContainer struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type epubPackage struct {
	Metadata struct {
		Title string `xml:"title"`
	} `xml:"metadata"`
	Manifest struct {
		Items []epubItem `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		Items []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type epubItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

func parseEPUBPackage(data []byte) epubPackage {
	var pkg epubPackage
	_ = xml.Unmarshal(data, &pkg)

	return pkg
}

func isXHTMLMediaType(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "application/xhtml+xml", "text/html", "application/xml", "text/xml":
		return true
	default:
		return false
	}
}

func normalizeEPUBPath(name string) string {
	return path.Clean("/" + strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "/"))
}

// packagePath reads META-INF/container.xml and returns the OPF path.
func (s *epubSource) packagePath() (string, error) {
	data, err := s.read("/META-INF/container.xml", 1<<20)
	if err != nil {
		return "", markdownError(MarkdownCodeEPUBInvalid, "the EPUB has no META-INF/container.xml.", err)
	}

	var container epubContainer
	if err := xml.Unmarshal(data, &container); err != nil {
		return "", markdownError(MarkdownCodeEPUBInvalid, "the EPUB container.xml is not valid XML.", err)
	}
	for _, rootfile := range container.Rootfiles {
		if fullPath := strings.TrimSpace(rootfile.FullPath); fullPath != "" {
			return normalizeEPUBPath(fullPath), nil
		}
	}

	return "", markdownError(MarkdownCodeEPUBInvalid, "the EPUB container.xml names no package document.", nil)
}

func (s *epubSource) read(name string, limit int64) ([]byte, error) {
	file, ok := s.files[normalizeEPUBPath(name)]
	if !ok {
		return nil, fmt.Errorf("epub: %s not found", name)
	}

	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	return io.ReadAll(io.LimitReader(reader, limit))
}

func (s *epubSource) readXML(name string, limit int64) ([]byte, error) {
	data, err := s.read(name, limit)
	if err != nil {
		return nil, markdownError(MarkdownCodeEPUBInvalid, "the EPUB package document was not found.", err)
	}

	return data, nil
}

// imageLoader resolves an image reference against the XHTML document that
// mentions it, then against the archive.
func (s *epubSource) imageLoader(documentPath string) htmlImageLoader {
	return func(src string) ([]byte, string) {
		if isRemoteReference(src) {
			return nil, "A remote image was not downloaded (no network call); the image was dropped."
		}
		if hasScheme(src) {
			return nil, "An image with an unsupported URL scheme was dropped."
		}

		reference := resolveEPUBReference(documentPath, stripReferenceSuffix(src))
		data, err := s.read(reference, htmlMaxImageBytes)
		if err != nil {
			return nil, fmt.Sprintf("The image %q was not found in the EPUB and was dropped.", src)
		}

		return data, ""
	}
}

// resolveEPUBReference resolves href against the containing document path while
// staying inside the archive root.
func resolveEPUBReference(containingPath, href string) string {
	href = strings.TrimSpace(href)
	if unescaped, err := url.PathUnescape(href); err == nil {
		href = unescaped
	}
	if strings.HasPrefix(href, "/") {
		return normalizeEPUBPath(href)
	}

	return normalizeEPUBPath(path.Join(path.Dir(containingPath), href))
}
