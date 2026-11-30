package document

import (
	"strings"
	"testing"

	docx "github.com/mmonterroca/docxgo/v2"
)

func phase2Doc() *Document {
	return &Document{
		Version: CurrentVersion,
		Settings: Settings{
			Title:            "Phase 2 report",
			HeaderText:       "Running header",
			FooterText:       "Page {page} of {pages}",
			SectionNumbering: true,
			TableOfContents:  TOCSettings{Enabled: true, Title: "Contents", MaxLevel: 3},
			Cover: CoverSettings{
				Enabled:  true,
				Title:    "Annual Report",
				Subtitle: "Fiscal year 2026",
				Author:   "Jane Doe",
				Date:     "2026-01-15",
			},
		},
		Content: Node{Type: "doc", Content: []Node{
			heading(1, "Introduction"),
			heading(2, "Background"),
			heading(3, "History"),
			para(txt("First body"), txt(" reference", footnote("First note."))),
			styledParagraph("lead", txt("Lead paragraph.")),
			styledParagraph("caption", txt("Figure 1: caption.")),
			heading(1, "Method"),
			heading(2, "Data"),
			para(txt("Second body"), txt(" reference", footnote("Second note."))),
		}},
	}
}

func TestDOCXPhase2Export(t *testing.T) {
	document := phase2Doc()

	built, err := document.buildDOCX()
	if err != nil {
		t.Fatalf("build docx: %v", err)
	}
	if err := built.Validate(); err != nil {
		t.Fatalf("built docx validation: %v", err)
	}

	output, err := document.DOCX()
	if err != nil {
		t.Fatalf("docx export: %v", err)
	}
	parts := openDOCX(t, output)

	documentXML := docxPart(t, parts, "word/document.xml")
	stylesXML := docxPart(t, parts, "word/styles.xml")
	headerXML := docxPart(t, parts, "word/header1.xml")
	footerXML := docxPart(t, parts, "word/footer1.xml")

	t.Run("table_of_contents", func(t *testing.T) {
		if !strings.Contains(documentXML, `<w:pStyle w:val="TOCHeading">`) {
			t.Error("document.xml does not style the TOC title")
		}
		if !strings.Contains(documentXML, "Contents") {
			t.Error("document.xml is missing the TOC title text")
		}
		for _, want := range []string{
			`w:fldCharType="begin"`,
			// The serializer escapes the switch quotes as &#34; in XML text.
			`TOC \o &#34;1-3&#34; \h \z \u`,
			`w:fldCharType="end"`,
		} {
			if !strings.Contains(documentXML, want) {
				t.Errorf("word/document.xml is missing the TOC field part %q", want)
			}
		}
		if !strings.Contains(stylesXML, `w:styleId="TOCHeading"`) {
			t.Error("styles.xml does not define the TOC heading style")
		}
	})

	t.Run("section_numbering", func(t *testing.T) {
		// The number is its own run, so the real Heading style stays applied to
		// the heading text.
		for _, want := range []string{
			">1. </w:t>",
			">1.1 </w:t>",
			">1.1.1 </w:t>",
			">2. </w:t>",
			">2.1 </w:t>",
		} {
			if !strings.Contains(documentXML, want) {
				t.Errorf("word/document.xml is missing the numbering prefix %q", want)
			}
		}
		for _, level := range []int{1, 2, 3} {
			want := `<w:pStyle w:val="Heading` + string(rune('0'+level)) + `">`
			if !strings.Contains(documentXML, want) {
				t.Errorf("word/document.xml is missing %q", want)
			}
		}
	})

	t.Run("cover_page", func(t *testing.T) {
		for _, want := range []string{
			"Annual Report",
			"Fiscal year 2026",
			"Jane Doe",
			"2026-01-15",
			`<w:pStyle w:val="Title">`,
			`<w:pStyle w:val="Subtitle">`,
			`<w:jc w:val="center">`,
		} {
			if !strings.Contains(documentXML, want) {
				t.Errorf("word/document.xml is missing the cover content %q", want)
			}
		}

		// The cover is its own section; the next-page section break is the
		// page break that starts the body on page 2.
		coverStart := strings.Index(documentXML, "<w:sectPr>")
		if coverStart < 0 {
			t.Fatal("word/document.xml has no section properties")
		}
		coverEnd := strings.Index(documentXML[coverStart:], "</w:sectPr>")
		if coverEnd < 0 {
			t.Fatal("word/document.xml has an unterminated cover section")
		}
		coverSection := documentXML[coverStart : coverStart+coverEnd]
		if !strings.Contains(coverSection, `<w:type w:val="nextPage">`) {
			t.Error("the cover section does not end in a next-page section break")
		}
		if strings.Contains(coverSection, "headerReference") || strings.Contains(coverSection, "footerReference") {
			t.Error("the cover section references a header or footer")
		}

		coverTitle := strings.Index(documentXML, "Annual Report")
		sectionBreak := strings.Index(documentXML, `<w:type w:val="nextPage">`)
		tocTitle := strings.Index(documentXML, ">Contents<")
		firstHeading := strings.Index(documentXML, ">Introduction<")
		if !(coverTitle < sectionBreak && sectionBreak < tocTitle && tocTitle < firstHeading) {
			t.Errorf("cover/TOC/body order is wrong (%d, %d, %d, %d)",
				coverTitle, sectionBreak, tocTitle, firstHeading)
		}
	})

	t.Run("named_styles", func(t *testing.T) {
		if got := docxStyleBefore(documentXML, "Lead paragraph."); got != "Subtitle" {
			t.Errorf("lead paragraph style = %q, want Subtitle", got)
		}
		if got := docxStyleBefore(documentXML, "Figure 1: caption."); got != "Caption" {
			t.Errorf("caption paragraph style = %q, want Caption", got)
		}
	})

	t.Run("endnotes", func(t *testing.T) {
		if got := docxStyleBefore(documentXML, ">Notes<"); got != "Heading1" {
			t.Errorf("endnotes heading style = %q, want Heading1", got)
		}
		for _, want := range []string{"[1]", "[2]", "1. First note.", "2. Second note."} {
			if !strings.Contains(documentXML, want) {
				t.Errorf("word/document.xml is missing the note text %q", want)
			}
		}
		if first, second := strings.Index(documentXML, "1. First note."), strings.Index(documentXML, "2. Second note."); first < 0 || second < 0 || first > second {
			t.Error("endnotes are not listed in reference order")
		}
	})

	t.Run("header_and_footer", func(t *testing.T) {
		if !strings.Contains(headerXML, "Running header") {
			t.Error("the body section header does not carry the header text")
		}
		for _, want := range []string{
			`w:instrText xml:space="preserve">PAGE<`,
			`w:instrText xml:space="preserve">NUMPAGES<`,
		} {
			if !strings.Contains(footerXML, want) {
				t.Errorf("word/footer1.xml is missing %q", want)
			}
		}

		bodyStart := strings.LastIndex(documentXML, "<w:sectPr>")
		bodySection := documentXML[bodyStart:]
		if !strings.Contains(bodySection, "headerReference") {
			t.Error("the body section does not reference the header")
		}
		if !strings.Contains(bodySection, "footerReference") {
			t.Error("the body section does not reference the footer")
		}
	})

	t.Run("reopens_and_validates", func(t *testing.T) {
		reopened, err := docx.OpenDocumentFromBytes(output)
		if err != nil {
			t.Fatalf("reopen docx: %v", err)
		}
		if err := reopened.Validate(); err != nil {
			t.Errorf("reopened docx validation: %v", err)
		}
	})
}

// docxStyleBefore returns the paragraph style of the paragraph that holds text.
// The nearest pStyle before the text always belongs to that paragraph, because
// the style sits in the paragraph properties right before its runs.
func docxStyleBefore(documentXML, text string) string {
	position := strings.Index(documentXML, text)
	if position < 0 {
		return ""
	}

	const marker = `<w:pStyle w:val="`
	prefix := documentXML[:position]
	styleStart := strings.LastIndex(prefix, marker)
	if styleStart < 0 {
		return ""
	}
	rest := prefix[styleStart+len(marker):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return ""
	}
	return rest[:end]
}
