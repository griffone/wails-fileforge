// Helpers shared by the Markdown and DOCX importers.
package document

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"strings"

	"fileforge-desktop/internal/platform/mimetype"
)

// appendTextNode appends text to a block's inline content. Adjacent text with
// the same marks is merged, so the imported model stays compact and the
// exporters do not have to join runs themselves.
func appendTextNode(nodes []Node, value string, marks []Mark) []Node {
	if value == "" {
		return nodes
	}
	if len(nodes) > 0 && nodes[len(nodes)-1].Type == "text" && sameMarks(nodes[len(nodes)-1].Marks, marks) {
		nodes[len(nodes)-1].Text += value
		return nodes
	}

	return append(nodes, Node{Type: "text", Text: value, Marks: marks})
}

func sameMarks(a, b []Mark) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index].Type != b[index].Type || !reflect.DeepEqual(a[index].Attrs, b[index].Attrs) {
			return false
		}
	}

	return true
}

// plainTextOf returns the text of inline nodes without marks, with hard breaks
// turned into spaces. It feeds image alt text and document titles.
func plainTextOf(nodes []Node) string {
	var builder strings.Builder
	for _, node := range nodes {
		switch node.Type {
		case "text":
			builder.WriteString(node.Text)
		case "hardBreak":
			builder.WriteByte(' ')
		case "image":
			if alt, _, _ := stringAttr(node.Attrs, "alt"); alt != "" {
				builder.WriteString(alt)
			}
		}
	}

	return strings.TrimSpace(builder.String())
}

// imageDataURL embeds image bytes the model accepts, detecting the media type
// from the bytes rather than from a file extension. Unsupported or oversized
// images are reported as false so the caller can emit a warning.
func imageDataURL(data []byte) (string, bool) {
	if len(data) == 0 || len(data) >= MaxImageBytes {
		return "", false
	}

	mime := mimetype.Detect(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return "", false
	}

	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), true
}

// quoteSnippet renders source text for a warning: whitespace collapsed and
// truncated so one long HTML block cannot flood the message.
func quoteSnippet(text string) string {
	collapsed := strings.Join(strings.Fields(text), " ")
	runes := []rune(collapsed)
	if len(runes) > 40 {
		collapsed = string(runes[:40]) + "..."
	}

	return fmt.Sprintf("%q", collapsed)
}
