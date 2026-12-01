// Section numbering shared by the document exporters.
//
// The numbering is hierarchical and depends only on the heading levels in
// reading order, so Markdown and DOCX carry exactly the same numbers for the
// same document. A level-1 heading restarts every deeper level.
package document

import (
	"strconv"
	"strings"
)

// SectionNumberer assigns hierarchical heading numbers in reading order.
//
// The zero value is ready to use. The first level-1 heading is "1.", its first
// level-2 child is "1.1" and its first level-3 child is "1.1.1". A document
// that opens at level 2 numbers its first heading "1.1", because a missing
// ancestor counter counts as 1.
type SectionNumberer struct {
	counters [MaxHeadingLevel]int
}

// Next advances the counters for a heading at level and returns its number.
// A level outside 1..MaxHeadingLevel is clamped to that range.
func (n *SectionNumberer) Next(level int) string {
	if level < 1 {
		level = 1
	}
	if level > len(n.counters) {
		level = len(n.counters)
	}

	// Ancestors that never appeared count as 1, so a document that opens at
	// level 2 numbers "1.1"; the counter for the heading's own level advances
	// from zero like every other level.
	for index := 0; index < level-1; index++ {
		if n.counters[index] == 0 {
			n.counters[index] = 1
		}
	}
	n.counters[level-1]++
	for index := level; index < len(n.counters); index++ {
		n.counters[index] = 0
	}

	parts := make([]string, level)
	for index := 0; index < level; index++ {
		parts[index] = strconv.Itoa(n.counters[index])
	}
	if level == 1 {
		return parts[0] + "."
	}
	return strings.Join(parts, ".")
}

// NumberHeadings returns the section number of every heading in the document,
// in the same reading order the exporters render them.
//
// Exporters call it once and consume the slice in order, which keeps the
// numbering identical across formats even when a heading sits inside a list,
// a blockquote or a table cell. A nil document has no headings.
func NumberHeadings(doc *Document) []string {
	if doc == nil {
		return nil
	}

	numbers := make([]string, 0, 8)
	var numberer SectionNumberer
	walkHeadings(doc.Content, func(level int) {
		numbers = append(numbers, numberer.Next(level))
	})
	return numbers
}

// walkHeadings visits every heading of a node subtree in document order.
func walkHeadings(node Node, visit func(level int)) {
	if node.Type == "heading" {
		visit(headingLevel(node))
	}
	for index := range node.Content {
		walkHeadings(node.Content[index], visit)
	}
}

// sectionNumberList is the read cursor an exporter walks over the numbers
// returned by NumberHeadings. A cursor keeps the exporters from re-deriving
// the numbering state themselves.
type sectionNumberList struct {
	numbers []string
	index   int
}

// next returns the next heading number. The bool is false when the exporter
// encounters more headings than the pre-pass found, which cannot happen for a
// document that was not mutated after NumberHeadings ran.
func (l *sectionNumberList) next() (string, bool) {
	if l.index >= len(l.numbers) {
		return "", false
	}
	number := l.numbers[l.index]
	l.index++
	return number, true
}
