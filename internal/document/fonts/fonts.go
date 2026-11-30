// Package fonts embeds the TrueType fonts the PDF exporter uses.
//
// The fonts are vendored so an exported PDF renders the same on every machine,
// whether or not Noto fonts are installed. They are licensed under the SIL Open
// Font License 1.1; see OFL-1.1.txt.
package fonts

import (
	"embed"
	"fmt"
)

//go:embed *.ttf
var embedded embed.FS

// Read returns the embedded font file with the given name, for example
// "NotoSans-Regular.ttf".
func Read(name string) ([]byte, error) {
	data, err := embedded.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("document fonts: read %s: %w", name, err)
	}
	return data, nil
}
