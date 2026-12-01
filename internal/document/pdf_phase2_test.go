package document

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// phase2PDFDoc is the shared document of the table-of-contents tests: three
// sections, one nested heading and explicit breaks so each section lands on
// its own page.
func phase2PDFDoc() *Document {
	doc := emptyDoc(
		heading(1, "Alpha"),
		heading(2, "Bravo"),
		para(txt("Alpha body paragraph with enough words to occupy space and prove the layout works.")),
		Node{Type: "pageBreak"},
		heading(1, "Charlie"),
		para(txt("Charlie body paragraph with enough words to occupy space and prove the layout works.")),
		Node{Type: "pageBreak"},
		heading(1, "Delta"),
		para(txt("Delta body paragraph with enough words to occupy space and prove the layout works.")),
	)
	doc.Settings.Title = "Phase 2 PDF"
	doc.Settings.SectionNumbering = true
	doc.Settings.TableOfContents = TOCSettings{Enabled: true, Title: "Contents", MaxLevel: 3}
	doc.Settings.FooterText = "Page {page} of {pages}"
	return doc
}

// tocEntryPage returns the page number printed on the table-of-contents entry
// that carries title. TOC lines are the only lines with a dot leader.
func tocEntryPage(t *testing.T, text, title string) int {
	t.Helper()

	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, title) || !strings.Contains(line, "..") {
			continue
		}
		match := regexp.MustCompile(`(\d+)\s*$`).FindStringSubmatch(line)
		if match == nil {
			continue
		}
		page, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		return page
	}

	t.Fatalf("the table of contents has no entry for %q:\n%s", title, text)
	return 0
}

// headingLinePage returns the page whose text contains a line equal to exact.
// The comparison ignores surrounding whitespace and never matches a TOC line,
// which carries a dot leader.
func headingLinePage(t *testing.T, path, exact string, pages int) int {
	t.Helper()

	for page := 1; page <= pages; page++ {
		for _, line := range strings.Split(pdfPageText(t, path, page), "\n") {
			if strings.TrimSpace(line) == exact {
				return page
			}
		}
	}

	t.Fatalf("no page carries the heading line %q", exact)
	return 0
}

func TestPDFTableOfContentsPageNumbers(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	document := phase2PDFDoc()
	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)

	pages := pdfInfoPages(t, path)
	if pages < 3 {
		t.Fatalf("page count = %d, want at least 3", pages)
	}

	text := pdfText(t, path)
	assertPDFContains(t, text, "Contents")

	entries := []struct {
		title string
		line  string
	}{
		{title: "Alpha", line: "1. Alpha"},
		{title: "Bravo", line: "1.1 Bravo"},
		{title: "Charlie", line: "2. Charlie"},
		{title: "Delta", line: "3. Delta"},
	}

	seen := map[int]string{}
	for _, entry := range entries {
		printed := tocEntryPage(t, text, entry.title)
		actual := headingLinePage(t, path, entry.line, pages)
		if printed != actual {
			t.Errorf("TOC entry %q prints page %d, but the heading is on page %d", entry.title, printed, actual)
		}
		seen[actual] = entry.title
	}
	if len(seen) < 3 {
		t.Errorf("the headings span %d pages, want at least 3: %v", len(seen), seen)
	}

	// The TOC title is not an entry of its own table.
	if regexp.MustCompile(`Contents\s*\.{2,}`).MatchString(text) {
		t.Error("the table of contents lists its own title")
	}
}

func TestPDFTableOfContentsSpansPages(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	content := make([]Node, 0, 120)
	for index := 1; index <= 60; index++ {
		content = append(content,
			heading(1, fmt.Sprintf("Topic %02d", index)),
			para(txt("Body paragraph of the topic, long enough to wrap on a normal page width.")),
		)
	}

	document := emptyDoc(content...)
	document.Settings.SectionNumbering = true
	document.Settings.TableOfContents = TOCSettings{Enabled: true, Title: "Contents", MaxLevel: 1}
	document.Settings.FooterText = "Page {page} of {pages}"

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)
	pages := pdfInfoPages(t, path)
	text := pdfText(t, path)

	// The 60 entries do not fit on one page, so the TOC itself paginates.
	if pages < 4 {
		t.Fatalf("page count = %d, want the TOC and the body on several pages", pages)
	}

	for _, index := range []int{1, 20, 40, 60} {
		title := fmt.Sprintf("Topic %02d", index)
		line := fmt.Sprintf("%d. %s", index, title)
		printed := tocEntryPage(t, text, title)
		actual := headingLinePage(t, path, line, pages)
		if printed != actual {
			t.Errorf("TOC entry %q prints page %d, but the heading is on page %d", title, printed, actual)
		}
	}
}

func TestPDFTableOfContentsMaxLevel(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	document := phase2PDFDoc()
	document.Settings.TableOfContents.MaxLevel = 2
	document.Content.Content = append(document.Content.Content,
		heading(3, "Deep detail"),
		para(txt("Deep detail body.")),
		heading(1, "Echo"),
		para(txt("Echo body.")),
	)

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)
	text := pdfText(t, path)

	if !strings.Contains(text, "1.1 Bravo") {
		t.Errorf("level-2 entry is missing from the TOC:\n%s", text)
	}
	if regexp.MustCompile(`Deep detail\s*\.{2,}`).MatchString(text) {
		t.Error("the TOC lists a level-3 heading while maxLevel is 2")
	}

	// The numbering still advances through the unlisted heading: the next
	// level-1 heading is 4, and the body keeps its 3.1.1 prefix.
	if !strings.Contains(text, "3.1.1 Deep detail") {
		t.Errorf("the level-3 heading lost its section number:\n%s", text)
	}
	if !strings.Contains(text, "4. Echo") {
		t.Errorf("the level-1 heading after the skipped level is not numbered 4:\n%s", text)
	}
}

func TestPDFCoverPage(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	document := emptyDoc(
		heading(1, "Body title"),
		para(txt("Body paragraph.")),
	)
	document.Settings.HeaderText = "Running header"
	document.Settings.FooterText = "Page {page} of {pages}"
	document.Settings.Cover = CoverSettings{
		Enabled:  true,
		Title:    "Annual Report",
		Subtitle: "Fiscal year 2026",
		Author:   "Jane Doe",
		Date:     "2026-01-15",
	}

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)

	if pages := pdfInfoPages(t, path); pages < 2 {
		t.Fatalf("page count = %d, want at least 2", pages)
	}

	cover := pdfPageText(t, path, 1)
	assertPDFContains(t, cover, "Annual Report", "Fiscal year 2026", "Jane Doe", "2026-01-15")
	if strings.Contains(cover, "Running header") {
		t.Errorf("the cover page carries the running header:\n%s", cover)
	}
	if strings.Contains(cover, "Page 1 of") {
		t.Errorf("the cover page carries the running footer:\n%s", cover)
	}

	body := pdfPageText(t, path, 2)
	if !strings.Contains(body, "Body title") {
		t.Errorf("the body does not start on page 2:\n%s", body)
	}
	if !strings.Contains(body, "Running header") || !strings.Contains(body, "Page 2 of") {
		t.Errorf("page 2 is missing the running header or footer:\n%s", body)
	}
}

func TestPDFSectionNumbering(t *testing.T) {
	requirePDFTool(t, "pdftotext")

	document := emptyDoc(
		heading(1, "Introduction"),
		heading(2, "Background"),
		heading(3, "History"),
		para(txt("Body text.")),
		heading(1, "Method"),
		heading(2, "Data"),
	)
	document.Settings.SectionNumbering = true

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	text := pdfText(t, writePDF(t, data))
	assertPDFContains(t, text, "1. Introduction", "1.1 Background", "1.1.1 History", "2. Method", "2.1 Data")
}

func TestPDFFootnotesOnPage(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	document := emptyDoc(
		para(txt("First body"), txt(" reference", footnote("First note text."))),
		para(txt("Second body"), txt(" reference", footnote("Second note text."))),
	)
	document.Settings.FooterText = "Page {page} of {pages}"

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)

	if pages := pdfInfoPages(t, path); pages != 1 {
		t.Fatalf("page count = %d, want 1", pages)
	}

	page := pdfPageText(t, path, 1)
	assertPDFContains(t, page, "First note text.", "Second note text.", "1. First note text.", "2. Second note text.")

	for _, number := range []int{1, 2} {
		if !pdfHasReference(page, number) {
			t.Errorf("page 1 does not render the footnote reference %d:\n%s", number, page)
		}
	}
}

// pdfHasReference reports whether the extracted text carries the superscript
// reference for a note. poppler may keep it on the body line ("reference1") or
// lift it to its own line because the run is raised.
func pdfHasReference(text string, number int) bool {
	reference := strconv.Itoa(number)
	if strings.Contains(text, "reference"+reference) {
		return true
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == reference {
			return true
		}
	}
	return false
}

func TestPDFFootnoteOverflow(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	const notes = 30
	content := make([]Node, 0, notes)
	for index := 1; index <= notes; index++ {
		content = append(content, para(
			txt(fmt.Sprintf("Body paragraph %d", index)),
			txt(" reference", footnote(fmt.Sprintf("Note number %d.", index))),
		))
	}

	document := emptyDoc(content...)
	document.Settings.FooterText = "Page {page} of {pages}"

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)

	if pages := pdfInfoPages(t, path); pages < 2 {
		t.Fatalf("page count = %d, want at least 2", pages)
	}

	text := pdfText(t, path)
	for index := 1; index <= notes; index++ {
		want := fmt.Sprintf("Note number %d.", index)
		if !strings.Contains(text, want) {
			t.Errorf("note text %q never appears in the document", want)
		}
	}
}

func TestPDFNamedParagraphStyles(t *testing.T) {
	requirePDFTool(t, "pdfinfo")
	requirePDFTool(t, "pdftotext")

	document := emptyDoc(
		styledParagraph("lead", txt("Lead paragraph text.")),
		styledParagraph("caption", txt("Figure 1: caption text.")),
		para(txt("Body text after the named styles.")),
	)

	data, err := document.PDF()
	if err != nil {
		t.Fatalf("pdf export: %v", err)
	}
	path := writePDF(t, data)

	if pages := pdfInfoPages(t, path); pages != 1 {
		t.Errorf("page count = %d, want 1 (the named styles must not break the layout)", pages)
	}
	assertPDFContains(t, pdfText(t, path), "Lead paragraph text.", "Figure 1: caption text.", "Body text after the named styles.")
}
