package document

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	docx "github.com/mmonterroca/docxgo/v2"
)

// docxSectionXML mirrors the parts of w:sectPr the exporter is responsible
// for. encoding/xml matches by local name, so the w: prefix needs no mapping.
type docxSectionXML struct {
	PageSize struct {
		Width  int    `xml:"w,attr"`
		Height int    `xml:"h,attr"`
		Orient string `xml:"orient,attr"`
	} `xml:"pgSz"`
	PageMargins struct {
		Top    int `xml:"top,attr"`
		Right  int `xml:"right,attr"`
		Bottom int `xml:"bottom,attr"`
		Left   int `xml:"left,attr"`
	} `xml:"pgMar"`
}

type docxDocumentXML struct {
	Body struct {
		Paragraphs []struct{}     `xml:"p"`
		Tables     []struct{}     `xml:"tbl"`
		Section    docxSectionXML `xml:"sectPr"`
	} `xml:"body"`
}

// openDOCX reads every part of the archive. Reading each entry to EOF is the
// Go equivalent of `unzip -t`: it decompresses the stream and verifies the
// CRC recorded in the central directory.
func openDOCX(t *testing.T, data []byte) map[string][]byte {
	t.Helper()

	if len(data) == 0 {
		t.Fatal("docx export returned no bytes")
	}

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open docx archive: %v", err)
	}

	parts := make(map[string][]byte, len(reader.File))
	for _, file := range reader.File {
		handle, err := file.Open()
		if err != nil {
			t.Fatalf("open part %s: %v", file.Name, err)
		}
		content, err := io.ReadAll(handle)
		handle.Close()
		if err != nil {
			t.Fatalf("read part %s (corrupt archive): %v", file.Name, err)
		}
		parts[file.Name] = content
	}

	return parts
}

func docxPart(t *testing.T, parts map[string][]byte, name string) string {
	t.Helper()

	content, ok := parts[name]
	if !ok {
		names := make([]string, 0, len(parts))
		for partName := range parts {
			names = append(names, partName)
		}
		t.Fatalf("archive is missing %s; it has %v", name, names)
	}
	return string(content)
}

func parseSectionXML(t *testing.T, documentXML string) docxSectionXML {
	t.Helper()

	var parsed docxDocumentXML
	if err := xml.Unmarshal([]byte(documentXML), &parsed); err != nil {
		t.Fatalf("decode document.xml: %v", err)
	}
	return parsed.Body.Section
}

func TestDOCXFullFixture(t *testing.T) {
	data, err := os.ReadFile(path.Join("testdata", "full.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	document, err := Parse(data)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	built, err := document.buildDOCX()
	if err != nil {
		t.Fatalf("build docx: %v", err)
	}
	if err := built.Validate(); err != nil {
		t.Fatalf("docx document validation: %v", err)
	}

	output, err := document.DOCX()
	if err != nil {
		t.Fatalf("docx export: %v", err)
	}
	parts := openDOCX(t, output)

	for _, name := range []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"word/document.xml",
		"word/styles.xml",
		"word/header1.xml",
		"word/footer1.xml",
	} {
		docxPart(t, parts, name)
	}

	documentXML := docxPart(t, parts, "word/document.xml")
	relsXML := docxPart(t, parts, "word/_rels/document.xml.rels")
	stylesXML := docxPart(t, parts, "word/styles.xml")
	footerXML := docxPart(t, parts, "word/footer1.xml")
	headerXML := docxPart(t, parts, "word/header1.xml")

	t.Run("blocks", func(t *testing.T) {
		for _, want := range []string{
			"<w:tbl>",
			`<w:br w:type="page">`,
			"Quarterly report",
			"Bold",
			"after the break",
			"First bullet",
			"[1]",
			"Notes",
			"1. Budget figures are estimates.",
			"Third step",
			"Fourth step",
			"☒ ",
			"☐ ",
			"Quoted first paragraph.",
			"fmt.Println",
			"Revenue",
			"Total",
			`w:gridSpan w:val="2"`,
			`w:vMerge w:val="restart"`,
			"<w:tblHeader>",
			`w:fill="E7EBF0"`,
			`w:fill="F2F2F2"`,
			`<w:br w:type="textWrapping">`,
			`<w:ind w:left="720" w:hanging="360">`,
			`<w:ind w:left="1440" w:hanging="360">`,
			`<w:jc w:val="right">`,
			`<w:jc w:val="center">`,
			`<w:i w:val="true">`,
			`<w:color w:val="595959">`,
		} {
			if !strings.Contains(documentXML, want) {
				t.Errorf("word/document.xml is missing %q", want)
			}
		}
	})

	t.Run("heading_styles", func(t *testing.T) {
		for _, level := range []int{1, 2, 3} {
			want := `<w:pStyle w:val="Heading` + string(rune('0'+level)) + `">`
			if !strings.Contains(documentXML, want) {
				t.Errorf("word/document.xml is missing %q", want)
			}
		}
	})

	t.Run("hyperlink", func(t *testing.T) {
		match := regexp.MustCompile(`<w:hyperlink r:id="([^"]+)">`).FindStringSubmatch(documentXML)
		if match == nil {
			t.Fatal("word/document.xml has no hyperlink relationship")
		}
		relationship := match[1]
		if !strings.Contains(relsXML, `Id="`+relationship+`"`) {
			t.Errorf("document relationships do not declare %s", relationship)
		}
		if !strings.Contains(relsXML, `Target="https://example.com/docs" TargetMode="External"`) {
			t.Error("document relationships are missing the link target")
		}
		if !strings.Contains(documentXML, `<w:color w:val="0563C1">`) {
			t.Error("hyperlink run is not styled blue")
		}
	})

	t.Run("styles", func(t *testing.T) {
		for _, want := range []string{
			`w:styleId="Heading1"`,
			`w:styleId="Heading2"`,
			`w:styleId="Heading3"`,
			`w:styleId="ListBullet"`,
			`w:styleId="ListNumber"`,
			`<w:rFonts w:ascii="Noto Serif" w:hAnsi="Noto Serif">`,
			`<w:sz w:val="24">`,
		} {
			if !strings.Contains(stylesXML, want) {
				t.Errorf("word/styles.xml is missing %q", want)
			}
		}
	})

	t.Run("media", func(t *testing.T) {
		want, err := os.ReadFile(path.Join("testdata", "pixel.png"))
		if err != nil {
			t.Fatalf("read image fixture: %v", err)
		}

		found := false
		for name, content := range parts {
			if strings.HasPrefix(name, "word/media/") {
				found = true
				if len(content) == 0 {
					t.Errorf("media part %s is empty", name)
				}
				if !bytes.Equal(content, want) {
					t.Errorf("media part %s does not contain the fixture image", name)
				}
			}
		}
		if !found {
			t.Error("archive has no word/media entry")
		}
	})

	t.Run("header_and_footer", func(t *testing.T) {
		if !strings.Contains(headerXML, "Confidential") {
			t.Error("word/header1.xml does not contain the header text")
		}
		for _, want := range []string{
			`w:instrText xml:space="preserve">PAGE<`,
			`w:instrText xml:space="preserve">NUMPAGES<`,
			"Quarterly report",
		} {
			if !strings.Contains(footerXML, want) {
				t.Errorf("word/footer1.xml is missing %q:\n%s", want, footerXML)
			}
		}
	})

	t.Run("section", func(t *testing.T) {
		section := parseSectionXML(t, documentXML)
		if section.PageSize.Width != 15840 || section.PageSize.Height != 12240 {
			t.Errorf("page size = %dx%d, want 15840x12240 (Letter landscape)",
				section.PageSize.Width, section.PageSize.Height)
		}
		if section.PageSize.Orient != "landscape" {
			t.Errorf("page orientation = %q, want landscape", section.PageSize.Orient)
		}
		assertTwips(t, "margin top", section.PageMargins.Top, 18)
		assertTwips(t, "margin right", section.PageMargins.Right, 14)
		assertTwips(t, "margin bottom", section.PageMargins.Bottom, 16)
		assertTwips(t, "margin left", section.PageMargins.Left, 12)
	})
}

func TestDOCXEmptyDocument(t *testing.T) {
	output, err := emptyDoc().DOCX()
	if err != nil {
		t.Fatalf("docx export: %v", err)
	}

	parts := openDOCX(t, output)
	documentXML := docxPart(t, parts, "word/document.xml")

	var parsed docxDocumentXML
	if err := xml.Unmarshal([]byte(documentXML), &parsed); err != nil {
		t.Fatalf("decode document.xml: %v", err)
	}
	if len(parsed.Body.Paragraphs) == 0 {
		t.Error("empty document has no paragraph in its body")
	}

	if _, ok := parts["word/header1.xml"]; ok {
		t.Error("empty document unexpectedly defines a header")
	}
	if _, ok := parts["word/footer1.xml"]; ok {
		t.Error("empty document unexpectedly defines a footer")
	}

	reopened, err := docx.OpenDocumentFromBytes(output)
	if err != nil {
		t.Fatalf("reopen empty docx: %v", err)
	}
	if err := reopened.Validate(); err != nil {
		t.Errorf("reopened empty docx validation: %v", err)
	}
}

func TestDOCXPageSettings(t *testing.T) {
	tests := []struct {
		name     string
		settings Settings
		width    int
		height   int
		orient   string
		margins  Margins
	}{
		{
			name: "letter_landscape_12mm",
			settings: Settings{
				PageSize:    "letter",
				Orientation: "landscape",
				MarginsMM:   Margins{Top: 12, Right: 12, Bottom: 12, Left: 12},
			},
			width:   15840,
			height:  12240,
			orient:  "landscape",
			margins: Margins{Top: 12, Right: 12, Bottom: 12, Left: 12},
		},
		{
			name:     "a4_portrait_defaults",
			settings: Settings{},
			width:    11906,
			height:   16838,
			orient:   "",
			margins:  DefaultMargins,
		},
		{
			name: "legal_portrait",
			settings: Settings{
				PageSize:  "legal",
				MarginsMM: Margins{Top: 25.4, Right: 25.4, Bottom: 25.4, Left: 25.4},
			},
			width:   12240,
			height:  20160,
			orient:  "",
			margins: Margins{Top: 25.4, Right: 25.4, Bottom: 25.4, Left: 25.4},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			document := &Document{
				Version:  CurrentVersion,
				Settings: tt.settings,
				Content:  Node{Type: "doc", Content: []Node{para(txt("Body"))}},
			}

			output, err := document.DOCX()
			if err != nil {
				t.Fatalf("docx export: %v", err)
			}
			parts := openDOCX(t, output)
			section := parseSectionXML(t, docxPart(t, parts, "word/document.xml"))

			if section.PageSize.Width != tt.width || section.PageSize.Height != tt.height {
				t.Errorf("page size = %dx%d, want %dx%d",
					section.PageSize.Width, section.PageSize.Height, tt.width, tt.height)
			}
			if section.PageSize.Orient != tt.orient {
				t.Errorf("page orientation = %q, want %q", section.PageSize.Orient, tt.orient)
			}
			assertTwips(t, "margin top", section.PageMargins.Top, tt.margins.Top)
			assertTwips(t, "margin right", section.PageMargins.Right, tt.margins.Right)
			assertTwips(t, "margin bottom", section.PageMargins.Bottom, tt.margins.Bottom)
			assertTwips(t, "margin left", section.PageMargins.Left, tt.margins.Left)
		})
	}
}

func TestDOCXGenerationsValidate(t *testing.T) {
	data, err := os.ReadFile(path.Join("testdata", "full.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	document, err := Parse(data)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	for attempt := 1; attempt <= 2; attempt++ {
		output, err := document.DOCX()
		if err != nil {
			t.Fatalf("generation %d: docx export: %v", attempt, err)
		}
		openDOCX(t, output)

		reopened, err := docx.OpenDocumentFromBytes(output)
		if err != nil {
			t.Fatalf("generation %d: reopen docx: %v", attempt, err)
		}
		if err := reopened.Validate(); err != nil {
			t.Fatalf("generation %d: validation: %v", attempt, err)
		}
	}
}

func TestDOCXWebPImageIsEmbedded(t *testing.T) {
	// A 1x1 lossy WebP image. docxgo cannot embed WebP, so the exporter has
	// to transcode it to PNG.
	const webpDataURL = "data:image/webp;base64,UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA="

	document := emptyDoc(Node{Type: "image", Attrs: map[string]any{
		"src": webpDataURL,
		"alt": "Tiny webp",
	}})

	output, err := document.DOCX()
	if err != nil {
		t.Fatalf("docx export: %v", err)
	}
	parts := openDOCX(t, output)

	found := false
	for name, content := range parts {
		if strings.HasPrefix(name, "word/media/") {
			found = true
			if !strings.HasSuffix(name, ".png") {
				t.Errorf("media part %s is not a PNG", name)
			}
			if len(content) == 0 {
				t.Errorf("media part %s is empty", name)
			}
		}
	}
	if !found {
		t.Error("archive has no word/media entry")
	}
	if !strings.Contains(docxPart(t, parts, "word/document.xml"), `descr="Tiny webp"`) {
		t.Error("image description does not carry the alt text")
	}
}

func TestDOCXRejectsInvalidDocument(t *testing.T) {
	document := emptyDoc(Node{Type: "mystery"})
	if _, err := document.DOCX(); err == nil {
		t.Fatal("expected a validation error, got nil")
	} else if !strings.Contains(err.Error(), `unsupported node type "mystery"`) {
		t.Fatalf("error = %q", err)
	}
}

// assertTwips compares a serialized margin with the expected millimetres,
// tolerating one twip of rounding. The conversion is spelled out here instead
// of reusing the exporter's helper so the test cannot agree with a broken one.
func assertTwips(t *testing.T, name string, got int, wantMM float64) {
	t.Helper()

	want := int(math.Round(wantMM * 1440 / 25.4))
	if got < want-1 || got > want+1 {
		t.Errorf("%s = %d twips, want %d (%v mm)", name, got, want, wantMM)
	}
}
