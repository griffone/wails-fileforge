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
