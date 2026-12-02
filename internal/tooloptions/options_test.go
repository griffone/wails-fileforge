package tooloptions

import "testing"

func TestProtectIsNotRemembered(t *testing.T) {
	if RememberOptions("tool.pdf.protect") {
		t.Fatal("tool.pdf.protect must never have its options persisted")
	}
	if !RememberOptions("tool.pdf.forms") {
		t.Fatal("tool.pdf.forms options are safe to remember")
	}
	if !RememberOptions("tool.pdf.flatten") {
		t.Fatal("tool.pdf.flatten options are safe to remember")
	}
}

func TestConformanceAcceptsOnlyItsOptions(t *testing.T) {
	options := map[string]any{
		"outputDir": "/tmp",
		"profile":   "pdfa-2b",
		"mode":      "readiness",
	}

	unknown, keys, found := UnknownKey("tool.pdf.conformance", options)
	if !found {
		t.Fatal("tool.pdf.conformance is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if unknown, _, _ := UnknownKey("tool.pdf.conformance", map[string]any{"flavour": "2b"}); unknown != "flavour" {
		t.Fatalf("unknown key = %q, want flavour", unknown)
	}
}

func TestEinvoiceAcceptsOnlyOutputDir(t *testing.T) {
	unknown, keys, found := UnknownKey("tool.pdf.einvoice", map[string]any{"outputDir": "/tmp"})
	if !found {
		t.Fatal("tool.pdf.einvoice is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if unknown, _, _ := UnknownKey("tool.pdf.einvoice", map[string]any{"profile": "en16931"}); unknown != "profile" {
		t.Fatalf("unknown key = %q, want profile", unknown)
	}
}

func TestToMarkdownAcceptsEveryReadOption(t *testing.T) {
	options := map[string]any{
		"outputDir":     "/tmp",
		"outputPath":    "/tmp/page.md",
		"extractImages": true,
		"headingStyle":  "setext",
		"tableStyle":    "html",
		"frontMatter":   true,
		"ocrScannedPdf": false,
		"writeReport":   true,
		"maxPages":      500,
	}

	unknown, keys, found := UnknownKey("tool.doc.to_markdown", options)
	if !found {
		t.Fatal("tool.doc.to_markdown is not catalogued")
	}
	if unknown != "" {
		t.Fatalf("unknown key %q (allowed: %v)", unknown, keys)
	}

	if _, _, found := UnknownKey("tool.doc.to_markdown", map[string]any{"pages": 1}); !found {
		t.Fatal("tool must stay catalogued")
	}
	if unknown, _, _ := UnknownKey("tool.doc.to_markdown", map[string]any{"pages": 1}); unknown != "pages" {
		t.Fatalf("unknown key = %q, want pages", unknown)
	}
}
