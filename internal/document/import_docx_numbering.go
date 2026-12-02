// Numbering-aware DOCX list import.
//
// Word stores a list item as a plain paragraph plus a numbering reference
// (numId + ilvl); the bullet/number glyph is drawn by Word from numbering.xml.
// docxgo hydrates the reference but not the abstract numbering definition, so
// this file reads that one part and maps numId -> level -> numFmt. A paragraph
// whose format is "bullet" becomes a bullet list, every other format becomes an
// ordered list, and a reference with no readable definition keeps the old
// body-paragraph fallback with a warning.
//
// A paragraph inside a list that carries no numbering reference (a wrapped
// continuation line) closes the list: v1 does not infer continuation items.
package document

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/mmonterroca/docxgo/v2/domain"
)

// docxNumberingDefs maps a numbering instance and level to its Word number
// format ("bullet", "decimal", "lowerLetter", ...).
type docxNumberingDefs map[int]map[int]string

func (d docxNumberingDefs) levelFormat(numID, level int) (string, bool) {
	levels, ok := d[numID]
	if !ok {
		return "", false
	}
	format, ok := levels[level]

	return format, ok
}

// readDOCXNumbering reads the numbering part of an open document. A package
// without numbering definitions returns an empty map and no error; a package
// with an unreadable part returns the parse error so the importer can warn.
func readDOCXNumbering(source domain.Document) (docxNumberingDefs, error) {
	provider, ok := source.(interface {
		NumberingPartInfo() ([]byte, string)
	})
	if !ok {
		return nil, nil
	}

	data, _ := provider.NumberingPartInfo()
	if len(data) == 0 {
		return nil, nil
	}

	return parseDOCXNumbering(data)
}

func parseDOCXNumbering(data []byte) (docxNumberingDefs, error) {
	var part docxNumberingPart
	if err := xml.Unmarshal(data, &part); err != nil {
		return nil, fmt.Errorf("numbering part: %w", err)
	}

	abstract := make(map[int]map[int]string, len(part.AbstractNums))
	for _, definition := range part.AbstractNums {
		id, err := strconv.Atoi(strings.TrimSpace(definition.ID))
		if err != nil {
			continue
		}
		levels := make(map[int]string, len(definition.Levels))
		for _, level := range definition.Levels {
			levelID, err := strconv.Atoi(strings.TrimSpace(level.Level))
			if err != nil {
				continue
			}
			format := strings.TrimSpace(level.Format.Value)
			if format == "" {
				continue
			}
			levels[levelID] = format
		}
		if len(levels) > 0 {
			abstract[id] = levels
		}
	}

	defs := make(docxNumberingDefs, len(part.Nums))
	for _, instance := range part.Nums {
		id, err := strconv.Atoi(strings.TrimSpace(instance.ID))
		if err != nil {
			continue
		}
		abstractID, err := strconv.Atoi(strings.TrimSpace(instance.Abstract.Value))
		if err != nil {
			continue
		}
		if levels, ok := abstract[abstractID]; ok {
			defs[id] = levels
		}
	}

	return defs, nil
}

type docxNumberingPart struct {
	AbstractNums []struct {
		ID     string `xml:"abstractNumId,attr"`
		Levels []struct {
			Level  string `xml:"ilvl,attr"`
			Format struct {
				Value string `xml:"val,attr"`
			} `xml:"numFmt"`
		} `xml:"lvl"`
	} `xml:"abstractNum"`
	Nums []struct {
		ID       string `xml:"numId,attr"`
		Abstract struct {
			Value string `xml:"val,attr"`
		} `xml:"abstractNumId"`
	} `xml:"num"`
}

// docxListEntry is either a block node or a nested list, kept in document
// order so a nested list can follow the item's paragraphs.
type docxListEntry struct {
	node Node
	list *docxList
}

type docxListItem struct {
	entries []docxListEntry
}

type docxList struct {
	level   int
	ordered bool
	items   []*docxListItem
}

func (l *docxList) node() Node {
	nodeType := "bulletList"
	if l.ordered {
		nodeType = "orderedList"
	}

	list := Node{Type: nodeType}
	for _, item := range l.items {
		itemNode := Node{Type: "listItem"}
		for _, entry := range item.entries {
			if entry.list != nil {
				itemNode.Content = append(itemNode.Content, entry.list.node())
				continue
			}
			itemNode.Content = append(itemNode.Content, entry.node)
		}
		if len(itemNode.Content) == 0 {
			itemNode.Content = []Node{{Type: "paragraph"}}
		}
		list.Content = append(list.Content, itemNode)
	}

	return list
}

// docxListBuilder assembles nested lists from a flat sequence of numbered
// paragraphs. The stack holds the currently open list per level.
type docxListBuilder struct {
	stack []*docxList
	roots []*docxList
}

// add appends one item at the given level. A same-level item of a different
// kind starts a new list, and a deeper item nests inside the deepest open list,
// which matches Word's outline numbering.
func (b *docxListBuilder) add(level int, ordered bool, item *docxListItem) {
	for len(b.stack) > 0 && b.stack[len(b.stack)-1].level > level {
		b.stack = b.stack[:len(b.stack)-1]
	}

	if len(b.stack) > 0 {
		top := b.stack[len(b.stack)-1]
		if top.level == level {
			if top.ordered == ordered {
				top.items = append(top.items, item)
				return
			}
			b.stack = b.stack[:len(b.stack)-1]
		}
	}

	list := &docxList{level: level, ordered: ordered, items: []*docxListItem{item}}
	if len(b.stack) == 0 {
		b.roots = append(b.roots, list)
	} else {
		parent := b.stack[len(b.stack)-1]
		if len(parent.items) == 0 {
			parent.items = append(parent.items, &docxListItem{})
		}
		last := parent.items[len(parent.items)-1]
		last.entries = append(last.entries, docxListEntry{list: list})
	}
	b.stack = append(b.stack, list)
}

// flush closes every open list and returns the completed root lists. It is
// called before any block that cannot belong to a list.
func (b *docxListBuilder) flush() []Node {
	if len(b.roots) == 0 {
		b.stack = nil
		return nil
	}

	nodes := make([]Node, 0, len(b.roots))
	for _, list := range b.roots {
		nodes = append(nodes, list.node())
	}
	b.roots = nil
	b.stack = nil

	return nodes
}

// appendNumberedParagraph turns one numbered Word paragraph into a list item.
// It reports false when the paragraph is not a list item this build can
// represent, so the caller falls back to the body-block path.
func (i *docxImporter) appendNumberedParagraph(lists *docxListBuilder, paragraph domain.Paragraph) bool {
	reference, ok := paragraph.Numbering()
	if !ok {
		return false
	}

	level := reference.Level
	if level < 0 {
		level = 0
	}
	if level > 8 {
		i.warn(fmt.Sprintf("A list item at level %d was clamped to level 9.", level+1))
		level = 8
	}

	format, ok := i.numbering.levelFormat(reference.ID, level)
	if !ok {
		i.warn(fmt.Sprintf(
			"List %d has no readable numbering definition and its items were imported as body paragraphs.",
			reference.ID,
		))
		return false
	}
	if strings.EqualFold(format, "none") {
		return false
	}

	inlines, images, pageBreak := i.paragraphContent(paragraph)
	paragraphAttrs := map[string]any{}
	if alignment := docxAlignment(paragraph.Alignment()); alignment != "" {
		paragraphAttrs["textAlign"] = alignment
	}
	itemParagraph := Node{Type: "paragraph", Content: inlines}
	if len(paragraphAttrs) > 0 {
		itemParagraph.Attrs = paragraphAttrs
	}
	item := &docxListItem{}
	item.entries = append(item.entries, docxListEntry{node: itemParagraph})
	for _, image := range images {
		item.entries = append(item.entries, docxListEntry{node: image})
	}
	if pageBreak {
		item.entries = append(item.entries, docxListEntry{node: Node{Type: "pageBreak"}})
	}

	lists.add(level, !strings.EqualFold(format, "bullet"), item)

	return true
}
