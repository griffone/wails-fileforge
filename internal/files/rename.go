package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/verify"

	"github.com/h2non/bimg"
	"golang.org/x/text/unicode/norm"
)

// Batch rename. The tool renames files in place, so every rule here exists to
// make that safe: nothing is moved across directories, nothing is overwritten,
// and the run is gated on the exact plan the user previewed.

const (
	ToolIDFilesRename = "tool.files.rename"

	renameOptionTemplate    = "template"
	renameOptionStart       = "start"
	renameOptionStep        = "step"
	renameOptionPad         = "pad"
	renameOptionCase        = "case"
	renameOptionNormalize   = "normalize"
	renameOptionScope       = "scope"
	renameOptionConfirmPlan = "confirmPlan"

	// renameOptionDir and renameOptionRenames carry the resolved plan so the
	// executor never re-renders a template from a request.
	renameOptionDir     = "dir"
	renameOptionRenames = "renames"

	renameScopeFiles = "files"

	renameCaseKeep  = "keep"
	renameCaseLower = "lower"
	renameCaseUpper = "upper"

	renameNormalizeNFC  = "NFC"
	renameNormalizeNFD  = "NFD"
	renameNormalizeNone = "none"

	renameDefaultStart = 1
	renameDefaultStep  = 1
	renameDefaultPad   = 3
	renameMaxPad       = 12
	renameMaxNameBytes = 255
	renameMaxCounter   = 1_000_000_000

	// renameMetaReadLimit bounds the in-memory read used for EXIF and image
	// dimensions. Bigger images fall back to header-only inspection.
	renameMetaReadLimit = 128 << 20

	renameTempPrefix = ".fileforge-rename-"
	renameTempSuffix = ".tmp"

	// ErrorCodeRename* are the stable detail codes of the rename tool.
	ErrorCodeRenameTemplateRequired = "RENAME_TEMPLATE_REQUIRED"
	ErrorCodeRenameTemplateInvalid  = "RENAME_TEMPLATE_INVALID"
	ErrorCodeRenameTokenUnknown     = "RENAME_TOKEN_UNKNOWN"
	ErrorCodeRenameNameEmpty        = "RENAME_NAME_EMPTY"
	ErrorCodeRenameNameInvalid      = "RENAME_NAME_INVALID"
	ErrorCodeRenameNameReserved     = "RENAME_NAME_RESERVED"
	ErrorCodeRenameNameTooLong      = "RENAME_NAME_TOO_LONG"
	ErrorCodeRenameTargetExists     = "RENAME_TARGET_EXISTS"
	ErrorCodeRenameDuplicateTarget  = "RENAME_DUPLICATE_TARGET"
	ErrorCodeRenameDuplicateInput   = "RENAME_DUPLICATE_INPUT"
	ErrorCodeRenameMixedDirectories = "RENAME_MIXED_DIRECTORIES"
	ErrorCodeRenameInputRequired    = "RENAME_INPUT_REQUIRED"
	ErrorCodeRenameInputNotFound    = "RENAME_INPUT_NOT_FOUND"
	ErrorCodeRenameInputUnsupported = "RENAME_INPUT_UNSUPPORTED"
	ErrorCodeRenameOptionInvalid    = "RENAME_OPTION_INVALID"
	ErrorCodeRenameCaseInvalid      = "RENAME_CASE_INVALID"
	ErrorCodeRenameNormalizeInvalid = "RENAME_NORMALIZE_INVALID"
	ErrorCodeRenameCounterInvalid   = "RENAME_COUNTER_INVALID"
	ErrorCodeRenamePlanNotConfirmed = "RENAME_PLAN_NOT_CONFIRMED"
	ErrorCodeRenamePlanStale        = "RENAME_PLAN_STALE"
	ErrorCodeRenameSourceChanged    = "RENAME_SOURCE_CHANGED"
	ErrorCodeRenameExecution        = "RENAME_EXECUTION"
	ErrorCodeRenameVerifyFailed     = "RENAME_VERIFY_FAILED"
	ErrorCodeRenameCancelled        = "RENAME_CANCELLED"
	ErrorCodeRenamePlanMismatch     = "RENAME_PLAN_MISMATCH"
	ErrorCodeRenameHashFailed       = "RENAME_HASH_FAILED"
)

// RenameError is a typed rename failure with a stable code.
type RenameError struct {
	Code    string
	Message string
	Details map[string]any
	Cause   error
}

func (e *RenameError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *RenameError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

func renameError(code, message string, details map[string]any) *RenameError {
	return &RenameError{Code: code, Message: message, Details: details}
}

// renameOptions is the normalized request surface.
type renameOptions struct {
	template    string
	start       int
	step        int
	pad         int
	caseMode    string
	normalize   string
	confirmPlan string
}

// renameEntry is one resolved file of a plan.
type renameEntry struct {
	Source     string
	Target     string
	SourceName string
	TargetName string
	SizeBytes  int64
	ModifiedAt int64
	Changed    bool
	// NeedsHop marks a case-only or normalization-only change. The file must
	// pass through a temporary name because the destination may resolve to the
	// same file on a case-insensitive filesystem.
	NeedsHop bool
	Warnings []string
	Problem  *RenameError
}

// renamePlan is the resolved, previewable rename set.
type renamePlan struct {
	Dir     string
	Options renameOptions
	Entries []renameEntry
	Hash    string
}

// renameNeeds is what a template requires from each file.
type renameNeeds struct {
	exif       bool
	dimensions bool
	hash       bool
}

type renamePiece struct {
	text  string
	token bool
}

var renameTokenNames = map[string]struct{}{
	"name":      {},
	"ext":       {},
	"counter":   {},
	"date":      {},
	"time":      {},
	"exifDate":  {},
	"exifModel": {},
	"width":     {},
	"height":    {},
	"hash8":     {},
}

// renameReservedNames are the Windows device names a file may not use, with or
// without an extension.
var renameReservedNames = func() map[string]struct{} {
	names := map[string]struct{}{
		"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	}
	for index := 1; index <= 9; index++ {
		names[fmt.Sprintf("COM%d", index)] = struct{}{}
		names[fmt.Sprintf("LPT%d", index)] = struct{}{}
	}

	return names
}()

// parseRenameTemplate splits a template into literal text and tokens. An
// unclosed brace or an unknown token is rejected with its byte offset so the
// message can point at the typo.
func parseRenameTemplate(template string) ([]renamePiece, *RenameError) {
	if strings.TrimSpace(template) == "" {
		return nil, renameError(ErrorCodeRenameTemplateRequired, "options.template is required", nil)
	}

	pieces := make([]renamePiece, 0, 8)
	var literal strings.Builder
	for index := 0; index < len(template); index++ {
		char := template[index]
		if char != '{' {
			literal.WriteByte(char)
			continue
		}

		end := strings.IndexByte(template[index+1:], '}')
		if end < 0 {
			return nil, renameError(
				ErrorCodeRenameTemplateInvalid,
				fmt.Sprintf("the template has an unclosed '{' at position %d", index),
				map[string]any{"position": index},
			)
		}
		end += index + 1

		token := strings.TrimSpace(template[index+1 : end])
		if _, known := renameTokenNames[token]; !known {
			return nil, renameError(
				ErrorCodeRenameTokenUnknown,
				fmt.Sprintf("unknown token {%s} at position %d", token, index),
				map[string]any{"token": token, "position": index},
			)
		}

		if literal.Len() > 0 {
			pieces = append(pieces, renamePiece{text: literal.String()})
			literal.Reset()
		}
		pieces = append(pieces, renamePiece{text: token, token: true})
		index = end
	}
	if literal.Len() > 0 {
		pieces = append(pieces, renamePiece{text: literal.String()})
	}
	if len(pieces) == 0 {
		return nil, renameError(ErrorCodeRenameTemplateRequired, "options.template is required", nil)
	}

	return pieces, nil
}

func renameNeedsFor(pieces []renamePiece) renameNeeds {
	needs := renameNeeds{}
	for _, piece := range pieces {
		if !piece.token {
			continue
		}
		switch piece.text {
		case "exifDate", "exifModel":
			needs.exif = true
		case "width", "height":
			needs.dimensions = true
		case "hash8":
			needs.hash = true
		}
	}

	return needs
}

// renameValues is everything one file contributes to its rendered name.
type renameValues struct {
	stem        string
	extension   string
	counter     string
	modified    time.Time
	exifDate    time.Time
	hasExifDate bool
	exifModel   string
	width       int
	height      int
	hasDims     bool
	hash8       string
}

// renderRenamePieces renders the template and reports every deterministic
// fallback that was used instead of failing silently.
func renderRenamePieces(pieces []renamePiece, values renameValues) (string, []string) {
	var builder strings.Builder
	warnings := make([]string, 0)

	for _, piece := range pieces {
		if !piece.token {
			builder.WriteString(piece.text)
			continue
		}

		switch piece.text {
		case "name":
			builder.WriteString(values.stem)
		case "ext":
			builder.WriteString(values.extension)
		case "counter":
			builder.WriteString(values.counter)
		case "date":
			builder.WriteString(values.modified.Format("2006-01-02"))
		case "time":
			builder.WriteString(values.modified.Format("15-04-05"))
		case "exifDate":
			if values.hasExifDate {
				builder.WriteString(values.exifDate.Format("2006-01-02"))
				break
			}
			builder.WriteString(values.modified.Format("2006-01-02"))
			warnings = append(warnings, "EXIF date is missing; used the file modification date.")
		case "exifModel":
			if values.exifModel != "" {
				builder.WriteString(values.exifModel)
				break
			}
			warnings = append(warnings, "EXIF camera model is missing; the token rendered empty.")
		case "width":
			if values.hasDims {
				builder.WriteString(strconv.Itoa(values.width))
				break
			}
			builder.WriteString("0")
			warnings = append(warnings, "image width is unavailable; the token rendered 0.")
		case "height":
			if values.hasDims {
				builder.WriteString(strconv.Itoa(values.height))
				break
			}
			builder.WriteString("0")
			warnings = append(warnings, "image height is unavailable; the token rendered 0.")
		case "hash8":
			builder.WriteString(values.hash8)
		}
	}

	return builder.String(), warnings
}

type renameMeta struct {
	width       int
	height      int
	hasDims     bool
	exifDate    time.Time
	hasExifDate bool
	exifModel   string
}

// readRenameMeta reads EXIF and dimensions only when the template needs them.
// EXIF comes from bimg (already the image pipeline); dimensions fall back to the
// header-only inspector so a huge file never has to be loaded.
func readRenameMeta(path string, needs renameNeeds) renameMeta {
	meta := renameMeta{}
	if !needs.exif && !needs.dimensions {
		return meta
	}

	if !isRenameImagePath(path) {
		return meta
	}

	info, err := os.Stat(path)
	if err != nil {
		return meta
	}

	if info.Size() <= renameMetaReadLimit {
		if data, readErr := os.ReadFile(path); readErr == nil {
			if metadata, metaErr := bimg.Metadata(data); metaErr == nil {
				width, height := metadata.Size.Width, metadata.Size.Height
				orientation := metadata.Orientation
				if orientation == 0 {
					orientation = metadata.EXIF.Orientation
				}
				if orientation >= 5 && orientation <= 8 {
					width, height = height, width
				}
				if width > 0 && height > 0 {
					meta.width, meta.height, meta.hasDims = width, height, true
				}
				if date, ok := parseRenameEXIFDate(metadata.EXIF.DateTimeOriginal, metadata.EXIF.Datetime); ok {
					meta.exifDate, meta.hasExifDate = date, true
				}
				if model := sanitizeRenameModel(metadata.EXIF.Model); model != "" {
					meta.exifModel = model
				}

				return meta
			}
		}
	}

	if fileInfo := inspect.InspectFile(path); fileInfo.Width > 0 && fileInfo.Height > 0 {
		meta.width, meta.height, meta.hasDims = fileInfo.Width, fileInfo.Height, true
	}

	return meta
}

func isRenameImagePath(path string) bool {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(path), ".")) {
	case "jpg", "jpeg", "png", "gif", "webp", "bmp", "tif", "tiff":
		return true
	default:
		return false
	}
}

func parseRenameEXIFDate(values ...string) (time.Time, bool) {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		for _, layout := range []string{"2006:01:02 15:04:05", "2006-01-02 15:04:05", "2006:01:02"} {
			if parsed, err := time.Parse(layout, trimmed); err == nil {
				return parsed, true
			}
		}
	}

	return time.Time{}, false
}

// sanitizeRenameModel keeps a camera model usable as a file name: separators
// and control characters become '-', runs of spaces collapse.
func sanitizeRenameModel(model string) string {
	var builder strings.Builder
	previousSpace := false
	for _, char := range strings.TrimSpace(model) {
		switch {
		case char == '/' || char == '\\' || strings.ContainsRune(`:*?"<>|`, char) || unicode.IsControl(char):
			builder.WriteRune('-')
			previousSpace = false
		case unicode.IsSpace(char):
			if !previousSpace {
				builder.WriteByte(' ')
				previousSpace = true
			}
		default:
			builder.WriteRune(char)
			previousSpace = false
		}
	}

	return strings.TrimSpace(builder.String())
}

// normalizeRenameName applies the requested Unicode normalization.
func normalizeRenameName(name, mode string) string {
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case renameNormalizeNFD:
		return norm.NFD.String(name)
	case renameNormalizeNone:
		return name
	default:
		return norm.NFC.String(name)
	}
}

// renameKey is the collision identity: platform-independent, case-insensitive
// and NFC-normalized, because the folder may later be opened on any system.
func renameKey(name string) string {
	return strings.ToLower(norm.NFC.String(name))
}

// validateRenameName rejects everything that cannot be a safe file name.
func validateRenameName(name string) *RenameError {
	if strings.TrimSpace(name) == "" {
		return renameError(ErrorCodeRenameNameEmpty, "the template rendered an empty name", nil)
	}
	if strings.TrimSpace(name) != name {
		return renameError(ErrorCodeRenameNameInvalid, "the name starts or ends with a space", map[string]any{"name": name})
	}
	if strings.HasSuffix(name, ".") {
		return renameError(ErrorCodeRenameNameInvalid, "the name cannot end with a dot", map[string]any{"name": name})
	}
	if name == "." || name == ".." || strings.Contains(name, "..") {
		return renameError(ErrorCodeRenameNameInvalid, "the name cannot contain '..'", map[string]any{"name": name})
	}
	if strings.ContainsAny(name, `/\`) {
		return renameError(ErrorCodeRenameNameInvalid, "the name cannot contain a path separator", map[string]any{"name": name})
	}
	for _, char := range name {
		if unicode.IsControl(char) {
			return renameError(ErrorCodeRenameNameInvalid, "the name cannot contain control characters", map[string]any{"name": name})
		}
	}
	if !utf8.ValidString(name) {
		return renameError(ErrorCodeRenameNameInvalid, "the name is not valid UTF-8", map[string]any{"name": name})
	}
	if len(name) > renameMaxNameBytes {
		return renameError(
			ErrorCodeRenameNameTooLong,
			fmt.Sprintf("the name is %d bytes; the limit is %d", len(name), renameMaxNameBytes),
			map[string]any{"name": name, "nameBytes": len(name), "limit": renameMaxNameBytes},
		)
	}
	if base := renameReservedBase(name); base != "" {
		return renameError(
			ErrorCodeRenameNameReserved,
			fmt.Sprintf("%s is a reserved Windows device name", base),
			map[string]any{"name": name, "reserved": base},
		)
	}

	return nil
}

func renameReservedBase(name string) string {
	base := name
	if index := strings.Index(base, "."); index >= 0 {
		base = base[:index]
	}
	base = strings.ToUpper(strings.TrimSpace(base))
	if _, reserved := renameReservedNames[base]; reserved {
		return base
	}

	return ""
}

// renameCounterValue applies start/step to the input order.
func renameCounterValue(index int, options renameOptions) int {
	return options.start + index*options.step
}

// applyRenameCase lowercases or uppercases the rendered name. The extension is
// included, which is what a case conversion of the whole name means.
func applyRenameCase(name, mode string) string {
	switch mode {
	case renameCaseLower:
		return strings.ToLower(name)
	case renameCaseUpper:
		return strings.ToUpper(name)
	default:
		return name
	}
}

// renameStemAndExtension mirrors {name}/{ext}: the stem has no dot and the
// extension keeps its dot ("photo" and ".jpg"), so "{name}{ext}" rebuilds the
// original file name. A file without an extension has an empty {ext}.
func renameStemAndExtension(path string) (string, string) {
	base := filepath.Base(strings.TrimSpace(path))
	extension := filepath.Ext(base)
	stem := strings.TrimSuffix(base, extension)
	if stem == "" {
		stem = base
		extension = ""
	}

	return stem, extension
}

// renameDirIndex is an in-memory view of one directory keyed by the collision
// identity. It is what makes collision detection case-insensitive and
// normalization-insensitive even on a case-sensitive filesystem.
type renameDirIndex struct {
	byKey map[string][]string
}

func newRenameDirIndex(dir string) *renameDirIndex {
	index := &renameDirIndex{byKey: make(map[string][]string)}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return index
	}
	for _, entry := range entries {
		index.add(filepath.Join(dir, entry.Name()))
	}

	return index
}

func (i *renameDirIndex) add(path string) {
	if i == nil || path == "" {
		return
	}
	key := renameKey(filepath.Base(path))
	i.byKey[key] = append(i.byKey[key], path)
}

func (i *renameDirIndex) remove(path string) {
	if i == nil || path == "" {
		return
	}
	key := renameKey(filepath.Base(path))
	paths := i.byKey[key]
	kept := paths[:0]
	for _, candidate := range paths {
		if fsx.HostPathKey(candidate) != fsx.HostPathKey(path) {
			kept = append(kept, candidate)
		}
	}
	if len(kept) == 0 {
		delete(i.byKey, key)
		return
	}
	i.byKey[key] = kept
}

func (i *renameDirIndex) move(from, to string) {
	i.remove(from)
	i.add(to)
}

func (i *renameDirIndex) lookup(name string) []string {
	if i == nil {
		return nil
	}

	return i.byKey[renameKey(name)]
}

// buildRenamePlan resolves every rendered name and collects every problem. A
// problem never stops the analysis: the caller receives the full preview plus
// the first typed error.
func buildRenamePlan(inputPaths []string, options renameOptions) (renamePlan, *RenameError) {
	plan := renamePlan{Options: options, Entries: make([]renameEntry, 0, len(inputPaths))}

	pieces, templateErr := parseRenameTemplate(options.template)
	if templateErr != nil {
		return plan, templateErr
	}
	needs := renameNeedsFor(pieces)

	dir := ""
	seenInputs := make(map[string]struct{}, len(inputPaths))
	var firstProblem *RenameError

	for index, inputPath := range inputPaths {
		trimmed := strings.TrimSpace(inputPath)
		entry := renameEntry{Source: trimmed}
		entry.SourceName = filepath.Base(trimmed)
		inputDir := filepath.Dir(trimmed)

		if dir == "" {
			dir = inputDir
		} else if fsx.HostPathKey(dir) != fsx.HostPathKey(inputDir) {
			problem := renameError(
				ErrorCodeRenameMixedDirectories,
				"all files must be in the same folder; this tool never moves files across folders",
				map[string]any{"inputPath": trimmed, "directory": inputDir},
			)
			if firstProblem == nil {
				firstProblem = problem
			}
			entry.Problem = problem
			plan.Entries = append(plan.Entries, entry)
			continue
		}

		if key := fsx.HostPathKey(trimmed); key != "" {
			if _, duplicate := seenInputs[key]; duplicate {
				problem := renameError(
					ErrorCodeRenameDuplicateInput,
					fmt.Sprintf("%s was added twice", entry.SourceName),
					map[string]any{"inputPath": trimmed},
				)
				if firstProblem == nil {
					firstProblem = problem
				}
				entry.Problem = problem
				plan.Entries = append(plan.Entries, entry)
				continue
			}
			seenInputs[key] = struct{}{}
		}

		info, lstatErr := os.Lstat(trimmed)
		if lstatErr != nil {
			problem := renameError(
				ErrorCodeRenameInputNotFound,
				fmt.Sprintf("%s was not found", entry.SourceName),
				map[string]any{"inputPath": trimmed},
			)
			if firstProblem == nil {
				firstProblem = problem
			}
			entry.Problem = problem
			plan.Entries = append(plan.Entries, entry)
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			problem := renameError(
				ErrorCodeRenameInputUnsupported,
				fmt.Sprintf("%s is a symbolic link; rename the file it points to instead", entry.SourceName),
				map[string]any{"inputPath": trimmed},
			)
			if firstProblem == nil {
				firstProblem = problem
			}
			entry.Problem = problem
			plan.Entries = append(plan.Entries, entry)
			continue
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			problem := renameError(
				ErrorCodeRenameInputUnsupported,
				fmt.Sprintf("%s is not a regular file", entry.SourceName),
				map[string]any{"inputPath": trimmed},
			)
			if firstProblem == nil {
				firstProblem = problem
			}
			entry.Problem = problem
			plan.Entries = append(plan.Entries, entry)
			continue
		}

		entry.SizeBytes = info.Size()
		entry.ModifiedAt = info.ModTime().UnixMilli()

		stem, extension := renameStemAndExtension(trimmed)
		meta := readRenameMeta(trimmed, needs)
		values := renameValues{
			stem:        stem,
			extension:   extension,
			counter:     fmt.Sprintf("%0*d", options.pad, renameCounterValue(index, options)),
			modified:    info.ModTime(),
			exifDate:    meta.exifDate,
			hasExifDate: meta.hasExifDate,
			exifModel:   meta.exifModel,
			width:       meta.width,
			height:      meta.height,
			hasDims:     meta.hasDims,
		}

		if needs.hash {
			digest, _, hashErr := fsx.DigestFile(context.Background(), trimmed, fsx.DigestAlgorithmSHA256)
			if hashErr != nil {
				problem := renameError(
					ErrorCodeRenameHashFailed,
					fmt.Sprintf("%s could not be hashed for {hash8}", entry.SourceName),
					map[string]any{"inputPath": trimmed, "reason": hashErr.Error()},
				)
				if firstProblem == nil {
					firstProblem = problem
				}
				entry.Problem = problem
				plan.Entries = append(plan.Entries, entry)
				continue
			}
			values.hash8 = digest[:8]
		}

		rendered, warnings := renderRenamePieces(pieces, values)
		rendered = applyRenameCase(rendered, options.caseMode)
		rendered = normalizeRenameName(rendered, options.normalize)
		entry.Warnings = warnings
		entry.TargetName = rendered
		entry.Target = filepath.Join(dir, rendered)

		if nameErr := validateRenameName(rendered); nameErr != nil {
			if firstProblem == nil {
				firstProblem = nameErr
			}
			entry.Problem = nameErr
			plan.Entries = append(plan.Entries, entry)
			continue
		}

		entry.Changed = rendered != entry.SourceName
		entry.NeedsHop = entry.Changed && renameKey(rendered) == renameKey(entry.SourceName)
		if !entry.Changed {
			entry.Warnings = append(entry.Warnings, "already has this name; it is skipped.")
		}

		plan.Entries = append(plan.Entries, entry)
	}

	plan.Dir = dir

	// Duplicate targets inside the batch are a template error, not a filesystem
	// race: two files can never share one name.
	targets := make(map[string]int, len(plan.Entries))
	for index := range plan.Entries {
		entry := &plan.Entries[index]
		if entry.Problem != nil || !entry.Changed {
			continue
		}
		key := renameKey(entry.TargetName)
		if firstIndex, exists := targets[key]; exists {
			problem := renameError(
				ErrorCodeRenameDuplicateTarget,
				fmt.Sprintf("%s and %s render the same name %q", plan.Entries[firstIndex].SourceName, entry.SourceName, entry.TargetName),
				map[string]any{
					"target":  entry.TargetName,
					"sources": []string{plan.Entries[firstIndex].Source, entry.Source},
				},
			)
			if entry.Problem == nil {
				entry.Problem = problem
			}
			if plan.Entries[firstIndex].Problem == nil {
				plan.Entries[firstIndex].Problem = problem
			}
			if firstProblem == nil {
				firstProblem = problem
			}
			continue
		}
		targets[key] = index
	}

	// An existing name is a collision unless it belongs to another file of this
	// batch that is about to move away (a permutation). The directory is read
	// once and compared case-insensitively on every platform.
	if dir != "" {
		index := newRenameDirIndex(dir)
		movingSources := make(map[string]struct{}, len(plan.Entries))
		for _, entry := range plan.Entries {
			if entry.Changed && entry.Problem == nil {
				movingSources[fsx.HostPathKey(entry.Source)] = struct{}{}
			}
		}

		for entryIndex := range plan.Entries {
			entry := &plan.Entries[entryIndex]
			if entry.Problem != nil || !entry.Changed {
				continue
			}

			for _, occupant := range index.lookup(entry.TargetName) {
				occupantKey := fsx.HostPathKey(occupant)
				if occupantKey == fsx.HostPathKey(entry.Source) {
					continue
				}
				if _, movesAway := movingSources[occupantKey]; movesAway {
					continue
				}

				problem := renameError(
					ErrorCodeRenameTargetExists,
					fmt.Sprintf("%s already exists", entry.TargetName),
					map[string]any{
						"source": entry.Source,
						"target": entry.Target,
						"name":   entry.TargetName,
					},
				)
				entry.Problem = problem
				if firstProblem == nil {
					firstProblem = problem
				}
				break
			}
		}
	}

	plan.Hash = renamePlanHash(plan)

	return plan, firstProblem
}

// renamePlanHash fingerprints everything a confirmation covers: the folder, the
// normalized options and every source/target with its current fingerprint.
func renamePlanHash(plan renamePlan) string {
	type hashEntry struct {
		Source     string `json:"source"`
		Target     string `json:"target"`
		SizeBytes  int64  `json:"sizeBytes"`
		ModifiedAt int64  `json:"modifiedAt"`
	}
	type hashPayload struct {
		Version   int         `json:"version"`
		Dir       string      `json:"dir"`
		Template  string      `json:"template"`
		Start     int         `json:"start"`
		Step      int         `json:"step"`
		Pad       int         `json:"pad"`
		Case      string      `json:"case"`
		Normalize string      `json:"normalize"`
		Entries   []hashEntry `json:"entries"`
	}

	payload := hashPayload{
		Version:   1,
		Dir:       fsx.HostPathKey(plan.Dir),
		Template:  plan.Options.template,
		Start:     plan.Options.start,
		Step:      plan.Options.step,
		Pad:       plan.Options.pad,
		Case:      plan.Options.caseMode,
		Normalize: plan.Options.normalize,
		Entries:   make([]hashEntry, 0, len(plan.Entries)),
	}
	for _, entry := range plan.Entries {
		payload.Entries = append(payload.Entries, hashEntry{
			Source:     entry.SourceName,
			Target:     entry.TargetName,
			SizeBytes:  entry.SizeBytes,
			ModifiedAt: entry.ModifiedAt,
		})
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		// The payload is a fixed struct of strings and numbers.
		return ""
	}
	sum := sha256.Sum256(encoded)

	return hex.EncodeToString(sum[:])
}

// renameEffectiveOptions serializes the resolved plan for the executor and the
// preview. The renames list is the preview contract the page renders.
func renameEffectiveOptions(plan renamePlan) map[string]any {
	renames := make([]map[string]any, 0, len(plan.Entries))
	for _, entry := range plan.Entries {
		item := map[string]any{
			"source":     entry.Source,
			"target":     entry.Target,
			"sourceName": entry.SourceName,
			"targetName": entry.TargetName,
			"sizeBytes":  entry.SizeBytes,
			"modifiedAt": entry.ModifiedAt,
			"changed":    entry.Changed,
			"needsHop":   entry.NeedsHop,
			"warnings":   entry.Warnings,
		}
		if entry.Problem != nil {
			item["problem"] = entry.Problem.Message
			item["problemCode"] = entry.Problem.Code
		}
		renames = append(renames, item)
	}

	return map[string]any{
		renameOptionTemplate:    plan.Options.template,
		renameOptionStart:       plan.Options.start,
		renameOptionStep:        plan.Options.step,
		renameOptionPad:         plan.Options.pad,
		renameOptionCase:        plan.Options.caseMode,
		renameOptionNormalize:   plan.Options.normalize,
		renameOptionConfirmPlan: plan.Hash,
		renameOptionDir:         plan.Dir,
		renameOptionRenames:     renames,
	}
}

// renameExecutionEntry is the subset of the plan the executor needs.
type renameExecutionEntry struct {
	Source     string
	Target     string
	SourceName string
	TargetName string
	SizeBytes  int64
	ModifiedAt int64
	NeedsHop   bool
}

// renameEntriesFromEffective reads the per-source mapping. Empty or malformed
// entries are ignored; the executor reports a plan mismatch for them.
func renameEntriesFromEffective(effective map[string]any) map[string]renameExecutionEntry {
	entries := make(map[string]renameExecutionEntry)
	raw, exists := effective[renameOptionRenames]
	if !exists || raw == nil {
		return entries
	}

	var rows []any
	switch typed := raw.(type) {
	case []map[string]any:
		rows = make([]any, 0, len(typed))
		for _, row := range typed {
			rows = append(rows, row)
		}
	case []any:
		rows = typed
	default:
		return entries
	}

	for _, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			continue
		}
		source, sourceOK := row["source"].(string)
		target, targetOK := row["target"].(string)
		if !sourceOK || !targetOK || source == "" || target == "" {
			continue
		}
		changed, _ := row["changed"].(bool)
		if !changed {
			continue
		}
		entries[source] = renameExecutionEntry{
			Source:     source,
			Target:     target,
			SourceName: stringField(row, "sourceName"),
			TargetName: stringField(row, "targetName"),
			SizeBytes:  int64Field(row, "sizeBytes"),
			ModifiedAt: int64Field(row, "modifiedAt"),
			NeedsHop:   boolField(row, "needsHop"),
		}
	}

	return entries
}

func stringField(row map[string]any, key string) string {
	value, _ := row[key].(string)

	return value
}

func boolField(row map[string]any, key string) bool {
	value, _ := row[key].(bool)

	return value
}

func int64Field(row map[string]any, key string) int64 {
	switch value := row[key].(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case float64:
		return int64(value)
	default:
		return 0
	}
}

// renamePending is one file the executor is still moving.
type renamePending struct {
	entry    renameExecutionEntry
	index    int
	current  string
	atTemp   bool
	tempPath string
}

// executeRenamePlan performs the confirmed plan. It never re-renders a template
// and never iterates anything but planOutputs.
func executeRenamePlan(ctx context.Context, planOutputs []models.PlannedOutput, entries map[string]renameExecutionEntry, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	total := len(planOutputs)
	items := make([]models.JobResultItem, total)
	completed := make([]bool, total)

	pending := make([]*renamePending, 0, total)
	for index, planned := range planOutputs {
		entry, found := entries[planned.InputPath]
		if !found {
			jobErr := models.NewCanonicalJobError(
				ErrorCodeRenamePlanMismatch,
				"the plan has no rendered name for this file; plan the job again",
				map[string]any{"inputPath": planned.InputPath},
			)
			items[index] = renameFailureItem(planned.InputPath, "", nil, jobErr)
			completed[index] = true
			continue
		}
		pending = append(pending, &renamePending{entry: entry, index: index, current: entry.Source})
	}

	// Every file must still match the fingerprint the user confirmed.
	checked := pending[:0]
	for _, item := range pending {
		if itemErr := renamePrecheck(item.entry); itemErr != nil {
			items[item.index] = renameFailureItem(item.entry.Source, item.entry.Target, &item.entry, itemErr)
			completed[item.index] = true
			continue
		}
		checked = append(checked, item)
	}
	pending = checked

	dir := ""
	if len(pending) > 0 {
		dir = filepath.Dir(pending[0].entry.Source)
	}
	index := newRenameDirIndex(dir)

	// A permutation gives an old name to another planned file, so the
	// "source is gone" assertion must not fail for it.
	targetKeys := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		targetKeys[fsx.HostPathKey(entry.Target)] = struct{}{}
	}

	report := func(item *renamePending, failure *models.JobError) {
		if failure != nil {
			items[item.index] = renameFailureItem(item.entry.Source, item.entry.Target, &item.entry, failure)
		} else {
			items[item.index] = renameSuccessItem(item.entry)
		}
		completed[item.index] = true
		if onProgress != nil {
			done := 0
			for _, flag := range completed {
				if flag {
					done++
				}
			}
			onProgress(models.JobProgress{
				Current: done,
				Total:   total,
				Stage:   "renaming",
				Message: fmt.Sprintf("%s → %s", item.entry.SourceName, item.entry.TargetName),
			})
		}
	}

	// fail restores a parked file before reporting, so a failed item never
	// leaves a temporary name behind.
	fail := func(item *renamePending, failure *models.JobError) {
		renameRestoreTemp(item, index)
		if item.atTemp && failure != nil {
			if failure.Details == nil {
				failure.Details = map[string]any{}
			}
			failure.Details["tempPath"] = item.tempPath
		}
		report(item, failure)
	}

	// Cancellation is only observed when no file sits at a temporary name, so a
	// cancel always leaves every file at its old or its new name.
	for len(pending) > 0 {
		if !renameAnyAtTemp(pending) && ctx != nil && ctx.Err() != nil {
			return collectedRenameItems(items, completed), models.NewCanonicalJobError(
				ErrorCodeRenameCancelled,
				ctx.Err().Error(),
				nil,
			)
		}

		progressed := false
		remaining := pending[:0]
		currentKeys := pendingCurrentKeys(pending)

		for _, item := range pending {
			if !item.atTemp && item.entry.NeedsHop {
				if hopErr := renameToTemp(item); hopErr != nil {
					fail(item, renameJobError(hopErr))
					continue
				}
				index.move(item.entry.Source, item.tempPath)
				progressed = true
				remaining = append(remaining, item)
				continue
			}

			if renameBlockedByPending(item, currentKeys) {
				remaining = append(remaining, item)
				continue
			}

			if occupant, blockedByPending, conflict := renameTargetOccupant(index, item, currentKeys); conflict {
				if blockedByPending {
					remaining = append(remaining, item)
					continue
				}
				fail(item, models.NewCanonicalJobError(
					ErrorCodeRenameTargetExists,
					fmt.Sprintf("%s appeared while the job was running; nothing was overwritten", item.entry.TargetName),
					map[string]any{"source": item.entry.Source, "target": item.entry.Target, "occupant": occupant},
				))
				continue
			}

			if _, err := os.Lstat(item.entry.Target); err == nil {
				if fsx.HostPathKey(item.entry.Target) != fsx.HostPathKey(item.current) {
					fail(item, models.NewCanonicalJobError(
						ErrorCodeRenameTargetExists,
						fmt.Sprintf("%s appeared while the job was running; nothing was overwritten", item.entry.TargetName),
						map[string]any{"source": item.entry.Source, "target": item.entry.Target},
					))
					continue
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				fail(item, models.NewCanonicalJobError(
					ErrorCodeRenameExecution,
					fmt.Sprintf("%s could not be checked", item.entry.TargetName),
					map[string]any{"source": item.entry.Source, "target": item.entry.Target, "reason": err.Error()},
				))
				continue
			}

			from := item.current
			if err := os.Rename(from, item.entry.Target); err != nil {
				details := map[string]any{"source": item.entry.Source, "target": item.entry.Target, "reason": err.Error()}
				if item.atTemp {
					details["tempPath"] = item.tempPath
				}
				fail(item, models.NewCanonicalJobError(
					ErrorCodeRenameExecution,
					fmt.Sprintf("%s could not be renamed", item.entry.SourceName),
					details,
				))
				continue
			}
			index.move(from, item.entry.Target)
			item.current = item.entry.Target
			item.atTemp = false
			item.tempPath = ""

			sourceKey := fsx.HostPathKey(item.entry.Source)
			_, reused := targetKeys[sourceKey]
			// A case-only rename keeps the same key, and the alias check in the
			// verifier already handles it; only a distinct other target counts.
			sourceReused := reused && sourceKey != fsx.HostPathKey(item.entry.Target)
			if verifyErr := renameVerify(item.entry, sourceReused); verifyErr != nil {
				renameRollback(item, index)
				report(item, renameJobError(verifyErr))
				continue
			}

			report(item, nil)
			progressed = true
		}

		pending = remaining
		if len(pending) == 0 {
			break
		}
		if !progressed {
			// A permutation (for example a→b and b→a) has no free target.
			// Break the cycle by parking one file at a temporary name.
			item := pending[0]
			if item.atTemp {
				fail(item, models.NewCanonicalJobError(
					ErrorCodeRenameExecution,
					"the rename cycle could not be resolved",
					map[string]any{"source": item.entry.Source, "target": item.entry.Target, "tempPath": item.tempPath},
				))
				pending = pending[1:]
				continue
			}
			if hopErr := renameToTemp(item); hopErr != nil {
				fail(item, renameJobError(hopErr))
				pending = pending[1:]
				continue
			}
			index.move(item.entry.Source, item.tempPath)
		}
	}

	return collectedRenameItems(items, completed), firstRenameItemError(items)
}

func renameAnyAtTemp(pending []*renamePending) bool {
	for _, item := range pending {
		if item.atTemp {
			return true
		}
	}

	return false
}

func pendingCurrentKeys(pending []*renamePending) map[string]*renamePending {
	keys := make(map[string]*renamePending, len(pending))
	for _, item := range pending {
		keys[renameKey(filepath.Base(item.current))] = item
	}

	return keys
}

func renamePrecheck(entry renameExecutionEntry) *models.JobError {
	info, err := os.Lstat(entry.Source)
	if err != nil {
		return models.NewCanonicalJobError(
			ErrorCodeRenameInputNotFound,
			fmt.Sprintf("%s was not found", entry.SourceName),
			map[string]any{"inputPath": entry.Source},
		)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return models.NewCanonicalJobError(
			ErrorCodeRenameInputUnsupported,
			fmt.Sprintf("%s is not a regular file", entry.SourceName),
			map[string]any{"inputPath": entry.Source},
		)
	}
	if info.Size() != entry.SizeBytes || info.ModTime().UnixMilli() != entry.ModifiedAt {
		return models.NewCanonicalJobError(
			ErrorCodeRenameSourceChanged,
			fmt.Sprintf("%s changed since the preview; plan the job again", entry.SourceName),
			map[string]any{"inputPath": entry.Source},
		)
	}

	return nil
}

// renameBlockedByPending reports whether the target is currently occupied by a
// file of this same batch that has not moved yet.
func renameBlockedByPending(item *renamePending, currentKeys map[string]*renamePending) bool {
	owner, exists := currentKeys[renameKey(filepath.Base(item.entry.Target))]
	if !exists || owner == item {
		return false
	}

	return true
}

// renameTargetOccupant inspects the case-insensitive directory view. It returns
// the blocking path, whether the block is a pending file of this batch (wait)
// and whether the block is an external file (fail).
func renameTargetOccupant(index *renameDirIndex, item *renamePending, currentKeys map[string]*renamePending) (string, bool, bool) {
	for _, occupant := range index.lookup(item.entry.TargetName) {
		if fsx.HostPathKey(occupant) == fsx.HostPathKey(item.current) {
			continue
		}
		owner, pending := currentKeys[renameKey(filepath.Base(occupant))]
		if pending {
			if owner == item {
				continue
			}
			return occupant, true, false
		}

		return occupant, false, true
	}

	return "", false, false
}

func renameToTemp(item *renamePending) *RenameError {
	tempPath, err := reserveRenameTempPath(filepath.Dir(item.entry.Source))
	if err != nil {
		return renameError(
			ErrorCodeRenameExecution,
			fmt.Sprintf("%s could not be moved through a temporary name", item.entry.SourceName),
			map[string]any{"source": item.entry.Source, "reason": err.Error()},
		)
	}
	if err := os.Rename(item.current, tempPath); err != nil {
		_ = os.Remove(tempPath)

		return renameError(
			ErrorCodeRenameExecution,
			fmt.Sprintf("%s could not be moved through a temporary name", item.entry.SourceName),
			map[string]any{"source": item.entry.Source, "reason": err.Error()},
		)
	}
	item.current = tempPath
	item.tempPath = tempPath
	item.atTemp = true

	return nil
}

func reserveRenameTempPath(dir string) (string, error) {
	file, err := os.CreateTemp(dir, renameTempPrefix+"*"+renameTempSuffix)
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	if err := os.Remove(name); err != nil {
		return "", err
	}

	return name, nil
}

// renameVerify proves the file reached its new name with its fingerprint
// intact and its old name gone.
func renameVerify(entry renameExecutionEntry, sourceReused bool) *RenameError {
	report := verify.VerifyPathsWithRenames(
		[]string{entry.Target},
		map[string]verify.RenameExpectation{
			entry.Target: {
				SourcePath:   entry.Source,
				SizeBytes:    entry.SizeBytes,
				ModifiedAt:   entry.ModifiedAt,
				SourceReused: sourceReused,
			},
		},
	)

	for _, output := range report.Outputs {
		for _, check := range output.Checks {
			if check.Key != verify.CheckKindRenamed {
				continue
			}
			if check.Passed {
				return nil
			}
			return renameError(
				ErrorCodeRenameVerifyFailed,
				fmt.Sprintf("%s was renamed, but the new file does not match the plan", entry.TargetName),
				map[string]any{"source": entry.Source, "target": entry.Target, "reason": check.Detail},
			)
		}
	}

	return renameError(
		ErrorCodeRenameVerifyFailed,
		fmt.Sprintf("%s could not be verified after the rename", entry.TargetName),
		map[string]any{"source": entry.Source, "target": entry.Target},
	)
}

// renameRollback undoes a rename that failed verification. When the old name is
// already taken (a permutation), the file stays at its new name and the failure
// says so.
func renameRollback(item *renamePending, index *renameDirIndex) {
	if _, err := os.Lstat(item.entry.Source); errors.Is(err, os.ErrNotExist) {
		if renameErr := os.Rename(item.entry.Target, item.entry.Source); renameErr == nil {
			index.move(item.entry.Target, item.entry.Source)
			item.current = item.entry.Source
			item.atTemp = false
			item.tempPath = ""
		}
	}
}

// renameRestoreTemp returns a file parked at a temporary name to its original
// name when that name is free. When the restore fails the temporary path stays
// in the failure details, so the user is never left guessing.
func renameRestoreTemp(item *renamePending, index *renameDirIndex) {
	if !item.atTemp {
		return
	}
	if _, err := os.Lstat(item.entry.Source); errors.Is(err, os.ErrNotExist) {
		if renameErr := os.Rename(item.tempPath, item.entry.Source); renameErr == nil {
			index.move(item.tempPath, item.entry.Source)
			item.current = item.entry.Source
			item.atTemp = false
			item.tempPath = ""
		}
	}
}

func renameSuccessItem(entry renameExecutionEntry) models.JobResultItem {
	return models.JobResultItem{
		InputPath:   entry.Source,
		OutputPath:  entry.Target,
		Outputs:     []string{entry.Target},
		OutputCount: 1,
		Success:     true,
		Message:     fmt.Sprintf("%s → %s", entry.SourceName, entry.TargetName),
		Details: map[string]any{
			"oldName":     entry.SourceName,
			"newName":     entry.TargetName,
			"oldPath":     entry.Source,
			"newPath":     entry.Target,
			"restorePath": entry.Source,
			"sizeBytes":   entry.SizeBytes,
			"modifiedAt":  entry.ModifiedAt,
		},
	}
}

func renameFailureItem(source, target string, entry *renameExecutionEntry, jobErr *models.JobError) models.JobResultItem {
	details := map[string]any{}
	if entry != nil {
		details["oldName"] = entry.SourceName
		details["newName"] = entry.TargetName
		details["oldPath"] = entry.Source
		details["newPath"] = entry.Target
	}
	for key, value := range jobErr.Details {
		if _, exists := details[key]; exists {
			continue
		}
		details[key] = value
	}

	item := models.JobResultItem{
		InputPath:  source,
		OutputPath: target,
		Success:    false,
		Message:    jobErr.Message,
		Error:      jobErr,
	}
	if len(details) > 0 {
		item.Details = details
	}

	return item
}

func renameJobError(err *RenameError) *models.JobError {
	if err == nil {
		return nil
	}

	details := make(map[string]any, len(err.Details)+1)
	for key, value := range err.Details {
		details[key] = value
	}
	if err.Cause != nil {
		details["reason"] = err.Cause.Error()
	}

	return models.NewCanonicalJobError(err.Code, err.Message, details)
}

func collectedRenameItems(items []models.JobResultItem, completed []bool) []models.JobResultItem {
	collected := make([]models.JobResultItem, 0, len(items))
	for index, item := range items {
		if completed[index] {
			collected = append(collected, item)
		}
	}

	return collected
}

func firstRenameItemError(items []models.JobResultItem) *models.JobError {
	for _, item := range items {
		if !item.Success && item.Error != nil {
			return item.Error
		}
	}

	return nil
}
