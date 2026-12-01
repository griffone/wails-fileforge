package document

import (
	"os"
	"path/filepath"
	"testing"
)

// TestParseFrontendPayload pins the exact wire shape the editor sends
// (frontend/src/app/components/document-editor/document-model.ts, toDocumentJson).
// It exists because a key mismatch between the two sides (marginsMm vs margins,
// fontSizePt vs fontSizePT) silently broke every export: the strict parser
// rejected the payload before any exporter ran. Adding a field on one side
// without the other must fail here, not in production.
func TestParseFrontendPayload(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "frontend_payload.json"))
	if err != nil {
		t.Fatalf("read frontend payload: %v", err)
	}

	doc, err := Parse(data)
	if err != nil {
		t.Fatalf("the parser rejected the payload the editor sends: %v", err)
	}

	if doc.Version != CurrentVersion {
		t.Errorf("version = %d, want %d", doc.Version, CurrentVersion)
	}
	if got, want := doc.Settings.MarginsMM, (Margins{Top: 22, Right: 16, Bottom: 19, Left: 16}); got != want {
		t.Errorf("margins = %+v, want %+v", got, want)
	}
	if doc.Settings.FontSizePT != 12 {
		t.Errorf("fontSizePT = %v, want 12", doc.Settings.FontSizePT)
	}
	if !doc.Settings.SectionNumbering {
		t.Error("sectionNumbering did not survive the parse")
	}
	if !doc.Settings.TableOfContents.Enabled || doc.Settings.TableOfContents.MaxLevel != 2 {
		t.Errorf("tableOfContents = %+v", doc.Settings.TableOfContents)
	}
	if !doc.Settings.Cover.Enabled || doc.Settings.Cover.Subtitle != "Payload shape" {
		t.Errorf("cover = %+v", doc.Settings.Cover)
	}
	if doc.Settings.Template != "report" {
		t.Errorf("template = %q, want report", doc.Settings.Template)
	}

	var footnote string
	var lead, caption bool
	for _, block := range doc.Content.Content {
		switch block.Type {
		case "paragraph":
			switch {
			case !lead && block.Attrs["style"] == "lead":
				lead = true
			case !caption && block.Attrs["style"] == "caption":
				caption = true
			}
			for _, inline := range block.Content {
				for _, mark := range inline.Marks {
					if mark.Type == "footnote" {
						footnote, _ = mark.Attrs["text"].(string)
					}
				}
			}
		}
	}
	if !lead || !caption {
		t.Errorf("named paragraph styles lost: lead=%t caption=%t", lead, caption)
	}
	if footnote != "The note text." {
		t.Errorf("footnote text = %q", footnote)
	}

	// The payload must be accepted by every exporter, not just by Parse.
	if _, err := doc.Markdown(MarkdownOptions{}); err != nil {
		t.Errorf("markdown export rejected the frontend payload: %v", err)
	}
	if _, err := doc.DOCX(); err != nil {
		t.Errorf("docx export rejected the frontend payload: %v", err)
	}
	if _, err := doc.PDF(); err != nil {
		t.Errorf("pdf export rejected the frontend payload: %v", err)
	}
}
