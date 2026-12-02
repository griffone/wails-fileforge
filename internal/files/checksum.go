package files

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// Stable detail codes the checksum tool emits. Every user-facing failure has
// one of these so the frontend can translate it instead of showing a raw Go
// error.
const (
	ErrorCodeAlgorithmInvalid    = "CHECKSUM_ALGORITHM_INVALID"
	ErrorCodeAlgorithmRequired   = "CHECKSUM_ALGORITHM_REQUIRED"
	ErrorCodeAlgorithmsConflict  = "CHECKSUM_ALGORITHMS_CONFLICT"
	ErrorCodeBatchItem           = "CHECKSUM_BATCH_ITEM"
	ErrorCodeInputLimit          = "CHECKSUM_INPUT_LIMIT"
	ErrorCodeInputIsDirectory    = "CHECKSUM_INPUT_IS_DIRECTORY"
	ErrorCodeInputNotFound       = "CHECKSUM_INPUT_NOT_FOUND"
	ErrorCodeInputRequired       = "CHECKSUM_INPUT_REQUIRED"
	ErrorCodeMismatch            = "CHECKSUM_MISMATCH"
	ErrorCodeModeInvalid         = "CHECKSUM_MODE_INVALID"
	ErrorCodeOptionInvalid       = "CHECKSUM_OPTION_INVALID"
	ErrorCodeOutputDirInvalid    = "CHECKSUM_OUTPUT_DIR_INVALID"
	ErrorCodeReadFailed          = "CHECKSUM_READ_FAILED"
	ErrorCodeSidecarEntryMissing = "CHECKSUM_SIDECAR_ENTRY_MISSING"
	ErrorCodeSidecarInvalid      = "CHECKSUM_SIDECAR_INVALID"
	ErrorCodeSidecarMissing      = "CHECKSUM_SIDECAR_MISSING"
	ErrorCodeSidecarPathInvalid  = "CHECKSUM_SIDECAR_PATH_INVALID"
	ErrorCodeSidecarWriteFailed  = "CHECKSUM_SIDECAR_WRITE_FAILED"
	ErrorCodeVerifyFailed        = "CHECKSUM_VERIFY_FAILED"
)

// SidecarEntry is one digest line: the hash and the file it belongs to.
type SidecarEntry struct {
	Digest string
	Name   string
}

// ParsedSidecar is the result of reading a checksum sidecar. Warnings explain
// the lines that could not be parsed; they never abort the read, because a
// sidecar with one bad line still proves every other file it lists.
type ParsedSidecar struct {
	Entries  []SidecarEntry
	Warnings []string
}

// ChecksumError is the typed failure shape the tool maps to a JobError.
type ChecksumError struct {
	Code    string
	Message string
	Details map[string]any
}

func (e *ChecksumError) Error() string {
	if e == nil {
		return ""
	}

	return e.Message
}

func checksumError(code, message string, details map[string]any) *ChecksumError {
	return &ChecksumError{Code: code, Message: message, Details: details}
}

// FormatSidecarLine renders one GNU coreutils line: `<hex>  <name>` followed by
// a newline. A name containing a backslash or a newline is escaped and the line
// is prefixed with a backslash, exactly like GNU sha256sum does.
func FormatSidecarLine(digest, name string) string {
	trimmedDigest := strings.TrimSpace(digest)
	fileName := name
	if strings.ContainsAny(fileName, "\\\n") {
		fileName = strings.NewReplacer("\\", "\\\\", "\n", "\\n").Replace(fileName)
		return "\\" + trimmedDigest + "  " + fileName + "\n"
	}

	return trimmedDigest + "  " + fileName + "\n"
}

// FormatSidecar renders every entry as a sidecar payload.
func FormatSidecar(entries []SidecarEntry) []byte {
	var builder strings.Builder
	for _, entry := range entries {
		builder.WriteString(FormatSidecarLine(entry.Digest, entry.Name))
	}

	return []byte(builder.String())
}

// bsdSidecarLine matches the macOS `shasum` / BSD form: `SHA256 (name) = hex`.
var bsdSidecarLine = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*) \((.*)\) = ([0-9A-Fa-f]+)$`)

// ParseSidecar reads GNU text (`<hex>  <name>`), GNU binary (`<hex> *<name>`)
// and BSD (`SHA256 (name) = <hex>`) lines. Empty lines and `#` comments are
// ignored silently; every other unrecognized line becomes a warning.
func ParseSidecar(data []byte) ParsedSidecar {
	parsed := ParsedSidecar{Entries: []SidecarEntry{}}
	for index, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		entry, warning := parseSidecarLine(line)
		if entry == nil {
			parsed.Warnings = append(parsed.Warnings, fmt.Sprintf("line %d: %s", index+1, warning))
			continue
		}
		parsed.Entries = append(parsed.Entries, *entry)
	}

	return parsed
}

func parseSidecarLine(line string) (*SidecarEntry, string) {
	escaped := strings.HasPrefix(line, "\\")
	body := line
	if escaped {
		body = strings.TrimPrefix(body, "\\")
	}

	if match := bsdSidecarLine.FindStringSubmatch(body); match != nil {
		if !isSidecarHex(match[3]) {
			return nil, "digest is not hexadecimal"
		}
		return &SidecarEntry{Digest: match[3], Name: match[2]}, ""
	}

	separator := strings.IndexAny(body, " \t")
	if separator <= 0 {
		return nil, "not a checksum line"
	}

	digest := body[:separator]
	if !isSidecarHex(digest) {
		return nil, "digest is not hexadecimal"
	}

	rest := body[separator+1:]
	if len(rest) < 2 || (rest[0] != ' ' && rest[0] != '*') {
		return nil, "not a checksum line"
	}

	name := rest[1:]
	if name == "" {
		return nil, "line has no file name"
	}
	if escaped {
		name = unescapeSidecarName(name)
	}

	return &SidecarEntry{Digest: digest, Name: name}, ""
}

// isSidecarHex accepts any even-length hexadecimal token of digest size. The
// per-algorithm length is validated by the caller, which knows the algorithm.
func isSidecarHex(value string) bool {
	if len(value) < 32 || len(value)%2 != 0 {
		return false
	}
	for _, char := range value {
		switch {
		case char >= '0' && char <= '9':
		case char >= 'a' && char <= 'f':
		case char >= 'A' && char <= 'F':
		default:
			return false
		}
	}

	return true
}

func unescapeSidecarName(name string) string {
	var builder strings.Builder
	for index := 0; index < len(name); index++ {
		if name[index] != '\\' || index+1 >= len(name) {
			builder.WriteByte(name[index])
			continue
		}
		index++
		switch name[index] {
		case 'n':
			builder.WriteByte('\n')
		case '\\':
			builder.WriteByte('\\')
		default:
			// GNU leaves an unknown escape as its literal characters.
			builder.WriteByte('\\')
			builder.WriteByte(name[index])
		}
	}

	return builder.String()
}

// LookupSidecarEntry finds the line that belongs to inputPath. It matches the
// base name first (the common GNU output), then the cleaned path. Both are
// exact, case-sensitive comparisons, the same rule sha256sum -c applies.
func LookupSidecarEntry(entries []SidecarEntry, inputPath string) (SidecarEntry, bool) {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return SidecarEntry{}, false
	}

	base := filepath.Base(trimmed)
	clean := filepath.Clean(trimmed)

	for _, entry := range entries {
		if entry.Name == base {
			return entry, true
		}
	}
	for _, entry := range entries {
		if filepath.Clean(entry.Name) == clean {
			return entry, true
		}
	}
	for _, entry := range entries {
		if filepath.Base(filepath.FromSlash(entry.Name)) == base {
			return entry, true
		}
	}

	return SidecarEntry{}, false
}

// SidecarPathFor resolves the conventional `<stem>.<algorithm>` sidecar next to
// inputPath. Writing goes through outputplan.UniqueFilePath first; this helper
// is how verification finds the sidecar that convention says should exist.
func SidecarPathFor(inputPath, algorithm string) string {
	return filepath.Join(filepath.Dir(inputPath), SidecarNameFor(inputPath, algorithm))
}

// SidecarNameFor returns `<stem>.<algorithm>` for inputPath.
func SidecarNameFor(inputPath, algorithm string) string {
	return checksumSidecarStem(inputPath) + "." + algorithm
}

// checksumSidecarStem strips a single extension, but keeps a dotfile's name
// intact so `.bashrc` maps to `.bashrc.sha256` instead of `file.sha256`.
func checksumSidecarStem(inputPath string) string {
	base := strings.TrimSpace(filepath.Base(inputPath))
	if base == "" || base == "." {
		return "file"
	}
	if strings.HasPrefix(base, ".") && strings.Count(base, ".") == 1 {
		return base
	}

	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" || stem == "." {
		return "file"
	}

	return stem
}
