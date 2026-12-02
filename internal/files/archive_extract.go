package files

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/toolchain"
)

const (
	// Extraction.
	ErrorCodeExtractEngineFailed      = "EXTRACT_ENGINE_FAILED"
	ErrorCodeExtractEngineRequired    = "EXTRACT_ENGINE_REQUIRED"
	ErrorCodeExtractEntryFailed       = "EXTRACT_ENTRY_FAILED"
	ErrorCodeExtractEntryLimit        = "EXTRACT_ENTRY_LIMIT"
	ErrorCodeExtractFailed            = "EXTRACT_FAILED"
	ErrorCodeExtractFormatUnsupported = "EXTRACT_FORMAT_UNSUPPORTED"
	ErrorCodeExtractInputNotFound     = "EXTRACT_INPUT_NOT_FOUND"
	ErrorCodeExtractInputRequired     = "EXTRACT_INPUT_REQUIRED"
	ErrorCodeExtractIntegrityFailed   = "EXTRACT_INTEGRITY_FAILED"
	ErrorCodeExtractModeInvalid       = "EXTRACT_MODE_INVALID"
	ErrorCodeExtractOptionInvalid     = "EXTRACT_OPTION_INVALID"
	ErrorCodeExtractOutputDirInvalid  = "EXTRACT_OUTPUT_DIR_INVALID"
	ErrorCodeExtractPasswordInvalid   = "EXTRACT_PASSWORD_INVALID"
	ErrorCodeExtractPasswordRequired  = "EXTRACT_PASSWORD_REQUIRED"
	ErrorCodeExtractPathEscape        = "EXTRACT_PATH_ESCAPE"
	ErrorCodeExtractRatioLimit        = "EXTRACT_RATIO_LIMIT"
	ErrorCodeExtractSizeLimit         = "EXTRACT_SIZE_LIMIT"
)

const (
	archiveFormatZipSplit = "zip-split"

	extractOptionExtractSymlinks = "extractSymlinks"
	extractOptionMode            = "mode"
	extractOptionPassword        = "password"

	extractModeExtract = "extract"
	extractModeTest    = "test"
)

// extractEntry is one entry read from an archive before anything is written.
type extractEntry struct {
	Name       string
	Size       int64
	PackedSize int64
	IsDir      bool
	IsSymlink  bool
	LinkTarget string
	Encrypted  bool
}

// extractTarget is one entry plus the collision-safe relative name it will use
// inside the destination.
type extractTarget struct {
	Entry   extractEntry
	RelName string
}

// extractAudit is the honest record of what an extraction wrote, skipped or
// failed to write.
type extractAudit struct {
	EntryCount int
	Files      int
	Bytes      int64
	Skipped    []string
	Failed     []string
}

func (a *extractAudit) addSkip(reason string) {
	if len(a.Skipped) < 50 {
		a.Skipped = append(a.Skipped, reason)
	}
}

func (a *extractAudit) addFailure(reason string) {
	if len(a.Failed) < 50 {
		a.Failed = append(a.Failed, reason)
	}
}

type extractRequest struct {
	archivePath     string
	outputDir       string
	mode            string
	password        string
	extractSymlinks bool
}

func extractRequestFrom(req models.JobRequest) (extractRequest, *ArchiveError) {
	if strings.TrimSpace(req.Mode) != "single" {
		return extractRequest{}, archiveError(
			ErrorCodeExtractOptionInvalid,
			"an extract job reads one archive and runs in single mode",
			map[string]any{"mode": req.Mode},
		)
	}
	if len(req.InputPaths) != 1 {
		return extractRequest{}, archiveError(
			ErrorCodeExtractInputRequired, "exactly 1 archive is required", nil,
		)
	}

	archivePath := filepath.Clean(strings.TrimSpace(req.InputPaths[0]))
	if archivePath == "" {
		return extractRequest{}, archiveError(ErrorCodeExtractInputRequired, "inputPath is required", nil)
	}
	info, err := os.Stat(archivePath)
	if err != nil {
		return extractRequest{}, archiveError(
			ErrorCodeExtractInputNotFound,
			fmt.Sprintf("%s was not found", filepath.Base(archivePath)),
			map[string]any{"inputPath": archivePath},
		)
	}
	if info.IsDir() {
		return extractRequest{}, archiveError(
			ErrorCodeExtractInputRequired,
			fmt.Sprintf("%s is a folder, not an archive", filepath.Base(archivePath)),
			map[string]any{"inputPath": archivePath},
		)
	}

	mode := strings.ToLower(strings.TrimSpace(optionString(req.Options, extractOptionMode)))
	if mode == "" {
		mode = extractModeExtract
	}
	if mode != extractModeExtract && mode != extractModeTest {
		return extractRequest{}, archiveError(
			ErrorCodeExtractModeInvalid,
			fmt.Sprintf("options.mode must be %q or %q", extractModeExtract, extractModeTest),
			map[string]any{"mode": mode},
		)
	}

	extractSymlinks := false
	if value, ok := planBoolOption(req.Options, extractOptionExtractSymlinks); ok {
		extractSymlinks = value
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir == "" {
		outputDir = filepath.Dir(archivePath)
	}
	outputDir = filepath.Clean(outputDir)
	if mode == extractModeExtract {
		if dirErr := archiveValidateOutputDir(outputDir); dirErr != nil {
			return extractRequest{}, archiveError(
				ErrorCodeExtractOutputDirInvalid,
				fmt.Sprintf("%s is not a usable destination", filepath.Base(outputDir)),
				map[string]any{"outputDir": outputDir},
			)
		}
	}

	return extractRequest{
		archivePath:     archivePath,
		outputDir:       outputDir,
		mode:            mode,
		password:        optionRawString(req.Options, extractOptionPassword),
		extractSymlinks: extractSymlinks,
	}, nil
}

// extractPlan lists the archive, validates every entry name, applies the bomb
// guards and resolves the destination folder. Nothing is written.
func extractPlan(req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := extractRequestFrom(req)
	if parseErr != nil {
		return archivePlanFailure(plan, archiveJobError(parseErr))
	}

	format, encrypted, engineUsed, engine, listEntries, listErr := listArchive(context.Background(), parsed.archivePath, parsed.password)
	if listErr != nil {
		return archivePlanFailure(plan, archiveJobError(listErr))
	}
	_ = engine

	warnings := make([]string, 0)
	if encrypted && parsed.password == "" {
		if engineUsed {
			return archivePlanFailure(plan, archiveJobError(archiveError(
				ErrorCodeExtractPasswordRequired,
				"the archive is password-protected; enter its password",
				map[string]any{"format": format},
			)))
		}
	}
	if !encrypted && parsed.password != "" {
		warnings = append(warnings, "The archive is not encrypted; the password was not used.")
	}
	if encrypted && parsed.password != "" && engineUsed {
		// 7-Zip can list an AES ZIP without the password, so the listing alone
		// cannot prove the password. Testing now keeps a wrong password from
		// becoming a failed extraction that already created a destination.
		if _, testErr := testArchiveWithEngine(context.Background(), engine, parsed.archivePath, parsed.password); testErr != nil {
			return archivePlanFailure(plan, archiveJobError(testErr))
		}
	}

	targets, planWarnings, nameErr := planExtractTargets(listEntries, parsed.extractSymlinks)
	if nameErr != nil {
		return archivePlanFailure(plan, archiveJobError(nameErr))
	}
	warnings = append(warnings, planWarnings...)

	archiveSize, statErr := archiveFileSize(parsed.archivePath)
	if statErr != nil {
		return archivePlanFailure(plan, archiveJobError(statErr))
	}
	guardWarnings, guardErr := extractGuards(listEntries, archiveSize)
	if guardErr != nil {
		return archivePlanFailure(plan, archiveJobError(guardErr))
	}
	warnings = append(warnings, guardWarnings...)

	files := 0
	totalBytes := int64(0)
	for _, target := range targets {
		if target.Entry.IsDir || target.Entry.IsSymlink {
			continue
		}
		files++
		totalBytes += target.Entry.Size
	}

	engineName := ""
	if engineUsed {
		engineName = engine.Name
	}

	if parsed.mode == extractModeTest {
		warnings = append(warnings, "Test mode reads the archive and writes nothing.")

		planned := models.PlannedOutput{
			InputPath:   parsed.archivePath,
			OutputPath:  "",
			OutputKind:  archiveOutputKindDir,
			OutputCount: files,
		}
		plan.Success = true
		plan.Message = fmt.Sprintf("Ready to test %d entr(y/ies) in %s.", len(listEntries), filepath.Base(parsed.archivePath))
		plan.Outputs = []models.PlannedOutput{planned}
		plan.Warnings = warnings
		plan.EffectiveOptions = extractEffectiveOptions(parsed, format, files, totalBytes, encrypted, engineName, len(listEntries))

		return plan, nil
	}

	used := make(map[string]struct{}, 2)
	base := archiveExtractedBase(parsed.archivePath)
	destination, adjusted := outputplan.UniqueDirPath(parsed.outputDir, base, used)
	if adjusted {
		warnings = append(warnings, fmt.Sprintf(
			"%s already exists. Extracting into %s.",
			base, filepath.Base(destination),
		))
	}

	planned := models.PlannedOutput{
		InputPath:   parsed.archivePath,
		OutputPath:  destination,
		OutputKind:  archiveOutputKindDir,
		OutputCount: files,
		Adjusted:    adjusted,
	}
	if len(targets) == 0 {
		warnings = append(warnings, "The archive has no extractable entries; only the destination folder will be created.")
	}

	plan.Success = true
	plan.Message = extractPlanMessage(files, totalBytes, filepath.Base(destination))
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = extractEffectiveOptions(parsed, format, files, totalBytes, encrypted, engineName, len(listEntries))

	return plan, nil
}

func extractEffectiveOptions(parsed extractRequest, format string, files int, totalBytes int64, encrypted bool, engineName string, entryCount int) map[string]any {
	effective := map[string]any{
		extractOptionMode:            parsed.mode,
		extractOptionExtractSymlinks: parsed.extractSymlinks,
		"format":                     format,
		"entryCount":                 entryCount,
		"fileCount":                  files,
		"totalBytes":                 totalBytes,
		"encrypted":                  encrypted,
	}
	if engineName != "" {
		effective["engine"] = engineName
	}

	return effective
}

// listArchive picks the native or engine reader and returns the parsed entries.
func listArchive(ctx context.Context, archivePath, password string) (string, bool, bool, toolchain.SevenZipBinary, []extractEntry, *ArchiveError) {
	format, detectErr := detectArchiveFormat(archivePath)
	if detectErr != nil {
		return "", false, false, toolchain.SevenZipBinary{}, nil, detectErr
	}

	engine, engineAvailable := sevenZipResolve()

	if format == archiveFormat7z || format == archiveFormatRar || format == archiveFormatZipSplit {
		if !engineAvailable {
			return format, false, false, engine, nil, archiveError(
				ErrorCodeExtractEngineRequired,
				fmt.Sprintf("%s extraction requires 7-Zip; install 7-Zip and try again", strings.ToUpper(format)),
				map[string]any{"format": format},
			)
		}
		entries, listErr := listArchiveWithEngine(ctx, engine, archivePath, password)
		if listErr != nil {
			return format, false, true, engine, nil, listErr
		}
		converted := engineEntriesToExtract(entries)
		return format, engineEntriesEncrypted(entries), true, engine, converted, nil
	}

	entries, encrypted, listErr := listNativeArchive(archivePath, format)
	if listErr != nil {
		return format, encrypted, false, engine, nil, listErr
	}
	if encrypted {
		if !engineAvailable {
			return format, true, false, engine, nil, archiveError(
				ErrorCodeExtractEngineRequired,
				"this ZIP is encrypted with AES; install 7-Zip to extract it",
				map[string]any{"format": format},
			)
		}
		engineEntries, engineErr := listArchiveWithEngine(ctx, engine, archivePath, password)
		if engineErr != nil {
			return format, true, true, engine, nil, engineErr
		}
		converted := engineEntriesToExtract(engineEntries)
		return format, true, true, engine, converted, nil
	}

	return format, false, false, engine, entries, nil
}

func engineEntriesEncrypted(entries []engineArchiveEntry) bool {
	for _, entry := range entries {
		if entry.Encrypted {
			return true
		}
	}

	return false
}

func engineEntriesToExtract(entries []engineArchiveEntry) []extractEntry {
	converted := make([]extractEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		converted = append(converted, extractEntry{
			Name:       entry.Name,
			Size:       entry.Size,
			PackedSize: entry.PackedSize,
			Encrypted:  entry.Encrypted,
		})
	}

	return converted
}

var splitVolumePattern = regexp.MustCompile(`(?i)^\.(z\d{2}|r\d{2}|\d{3})$`)

// detectArchiveFormat reads magic bytes, not the extension, so a renamed file
// is still handled honestly. Split volumes are the one exception: their first
// part is not a complete archive, so the extension selects the engine path.
func detectArchiveFormat(archivePath string) (string, *ArchiveError) {
	extension := strings.ToLower(filepath.Ext(archivePath))
	splitVolume := splitVolumePattern.MatchString(extension)

	handle, err := os.Open(archivePath)
	if err != nil {
		return "", archiveError(
			ErrorCodeExtractInputNotFound,
			fmt.Sprintf("%s could not be opened", filepath.Base(archivePath)),
			map[string]any{"inputPath": archivePath},
		)
	}
	defer handle.Close()

	header := make([]byte, 512)
	read, readErr := io.ReadFull(handle, header)
	if readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF) && !errors.Is(readErr, io.EOF) {
		return "", archiveError(ErrorCodeExtractInputNotFound, fmt.Sprintf("%s could not be read", filepath.Base(archivePath)), nil)
	}
	header = header[:read]

	switch {
	case len(header) >= 4 && header[0] == 'P' && header[1] == 'K' && (header[2] == 3 || header[2] == 5 || header[2] == 7):
		if splitVolume {
			return archiveFormatZipSplit, nil
		}

		return archiveFormatZip, nil
	case len(header) >= 6 && header[0] == 0x37 && header[1] == 0x7A && header[2] == 0xBC && header[3] == 0xAF && header[4] == 0x27 && header[5] == 0x1C:
		return archiveFormat7z, nil
	case len(header) >= 7 && string(header[:7]) == "Rar!\x1a\x07\x00":
		return archiveFormatRar, nil
	case len(header) >= 4 && string(header[:4]) == "Rar!":
		return archiveFormatRar, nil
	case len(header) >= 2 && header[0] == 0x1F && header[1] == 0x8B:
		if splitVolume {
			return archiveFormatZipSplit, nil
		}
		if isGzippedTar(archivePath) {
			return archiveFormatTarGz, nil
		}

		return "", archiveError(
			ErrorCodeExtractFormatUnsupported,
			"the file is a single gzip stream, not a TAR.GZ archive",
			map[string]any{"inputPath": archivePath},
		)
	case len(header) >= 262 && string(header[257:262]) == "ustar":
		return archiveFormatTar, nil
	default:
		return "", archiveError(
			ErrorCodeExtractFormatUnsupported,
			fmt.Sprintf("%s is not a ZIP, TAR, TAR.GZ, 7z or RAR archive", filepath.Base(archivePath)),
			map[string]any{"inputPath": archivePath},
		)
	}
}

func isGzippedTar(archivePath string) bool {
	handle, err := os.Open(archivePath)
	if err != nil {
		return false
	}
	defer handle.Close()

	gzipReader, err := gzip.NewReader(handle)
	if err != nil {
		return false
	}
	defer gzipReader.Close()

	_, nextErr := tar.NewReader(gzipReader).Next()

	return nextErr == nil || errors.Is(nextErr, io.EOF)
}

func listNativeArchive(archivePath, format string) ([]extractEntry, bool, *ArchiveError) {
	switch format {
	case archiveFormatZip:
		return listZipEntries(archivePath)
	case archiveFormatTar, archiveFormatTarGz:
		return listTarEntries(archivePath, format)
	default:
		return nil, false, archiveError(
			ErrorCodeExtractFormatUnsupported,
			fmt.Sprintf("%s has no native reader", strings.ToUpper(format)),
			map[string]any{"format": format},
		)
	}
}

func listZipEntries(archivePath string) ([]extractEntry, bool, *ArchiveError) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, false, archiveError(
			ErrorCodeExtractFormatUnsupported,
			fmt.Sprintf("%s could not be read as a ZIP", filepath.Base(archivePath)),
			map[string]any{"inputPath": archivePath},
		)
	}
	defer reader.Close()

	entries := make([]extractEntry, 0, len(reader.File))
	encrypted := false
	for _, file := range reader.File {
		name := normalizeArchiveEntryName(file.Name)
		if name == "" {
			continue
		}
		entry := extractEntry{
			Name:       name,
			Size:       int64(file.UncompressedSize64),
			PackedSize: int64(file.CompressedSize64),
			IsDir:      file.FileInfo().IsDir(),
			Encrypted:  file.Flags&0x1 != 0,
		}
		if file.Mode()&os.ModeSymlink != 0 {
			entry.IsSymlink = true
			target, readErr := readZipLinkTarget(file)
			if readErr == nil {
				entry.LinkTarget = target
			}
		}
		encrypted = encrypted || entry.Encrypted
		entries = append(entries, entry)
	}

	return entries, encrypted, nil
}

func readZipLinkTarget(file *zip.File) (string, error) {
	source, err := file.Open()
	if err != nil {
		return "", err
	}
	defer source.Close()

	data, err := io.ReadAll(io.LimitReader(source, 4096))
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(data)), nil
}

func listTarEntries(archivePath, format string) ([]extractEntry, bool, *ArchiveError) {
	handle, err := os.Open(archivePath)
	if err != nil {
		return nil, false, archiveError(ErrorCodeExtractInputNotFound, fmt.Sprintf("%s could not be opened", filepath.Base(archivePath)), nil)
	}
	defer handle.Close()

	var source io.Reader = handle
	if format == archiveFormatTarGz {
		gzipReader, gzipErr := gzip.NewReader(handle)
		if gzipErr != nil {
			return nil, false, archiveError(ErrorCodeExtractFormatUnsupported, fmt.Sprintf("%s could not be read as TAR.GZ", filepath.Base(archivePath)), nil)
		}
		defer gzipReader.Close()
		source = gzipReader
	}

	reader := tar.NewReader(source)
	entries := make([]extractEntry, 0, 16)
	for {
		header, nextErr := reader.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return nil, false, archiveError(
				ErrorCodeExtractFormatUnsupported,
				fmt.Sprintf("%s could not be read as a TAR", filepath.Base(archivePath)),
				map[string]any{"inputPath": archivePath},
			)
		}

		entry := extractEntry{
			Name: normalizeArchiveEntryName(header.Name),
			Size: header.Size,
		}
		switch header.Typeflag {
		case tar.TypeDir:
			entry.IsDir = true
		case tar.TypeSymlink:
			entry.IsSymlink = true
			entry.LinkTarget = header.Linkname
		case tar.TypeReg, tar.TypeRegA:
		default:
			// Hardlinks, devices, fifos and sockets are never extracted.
			entry.Name = ""
		}
		if entry.Name == "" {
			continue
		}
		entries = append(entries, entry)
	}

	return entries, false, nil
}

// normalizeArchiveEntryName converts a stored name to slash form and strips the
// leading "./" some writers add.
func normalizeArchiveEntryName(name string) string {
	normalized := strings.ReplaceAll(name, "\\", "/")
	for strings.HasPrefix(normalized, "./") {
		normalized = strings.TrimPrefix(normalized, "./")
	}

	return normalized
}

// archiveEntryRelativeName is the zip-slip guard. Every extracted path must
// resolve inside the destination after cleaning; absolute paths, parent
// traversal, drive letters, UNC names, NUL bytes and Windows alternate data
// streams are rejected.
func archiveEntryRelativeName(name string) (string, *ArchiveError) {
	if strings.TrimSpace(name) == "" {
		return "", archiveError(ErrorCodeExtractPathEscape, "an archive entry has an empty name", nil)
	}
	if strings.ContainsRune(name, 0) {
		return "", archiveError(ErrorCodeExtractPathEscape, "an archive entry contains a NUL byte", map[string]any{"entry": name})
	}

	normalized := normalizeArchiveEntryName(name)
	if strings.HasPrefix(normalized, "/") || strings.HasPrefix(normalized, "//") {
		return "", archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the archive entry %q has an absolute path", name), map[string]any{"entry": name})
	}
	if looksLikeWindowsAbsolute(normalized) {
		return "", archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the archive entry %q has a drive or UNC path", name), map[string]any{"entry": name})
	}

	segments := strings.Split(normalized, "/")
	for _, segment := range segments {
		if segment == ".." {
			return "", archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the archive entry %q escapes the destination", name), map[string]any{"entry": name})
		}
		if strings.Contains(segment, ":") {
			return "", archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the archive entry %q contains a colon", name), map[string]any{"entry": name})
		}
	}

	cleaned := path.Clean(normalized)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the archive entry %q escapes the destination", name), map[string]any{"entry": name})
	}

	return cleaned, nil
}

func looksLikeWindowsAbsolute(name string) bool {
	if strings.HasPrefix(name, "//") {
		return true
	}
	if len(name) < 2 || name[1] != ':' {
		return false
	}
	letter := name[0]

	return (letter >= 'a' && letter <= 'z') || (letter >= 'A' && letter <= 'Z')
}

// resolveInsideDestination joins a validated relative name to destDir and
// proves the result stays inside it.
func resolveInsideDestination(destDir, relativeName string) (string, *ArchiveError) {
	target := filepath.Join(destDir, filepath.FromSlash(relativeName))
	relative, err := filepath.Rel(destDir, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", archiveError(
			ErrorCodeExtractPathEscape,
			fmt.Sprintf("the archive entry %q escapes the destination", relativeName),
			map[string]any{"entry": relativeName},
		)
	}

	return target, nil
}

// planExtractTargets validates and de-duplicates every entry name in archive
// order. The result is deterministic, so ExecutePlan can rebuild it without
// trusting the plan payload.
func planExtractTargets(entries []extractEntry, extractSymlinks bool) ([]extractTarget, []string, *ArchiveError) {
	targets := make([]extractTarget, 0, len(entries))
	warnings := make([]string, 0)
	used := make(map[string]struct{}, len(entries))
	symlinkSkips := 0

	for _, entry := range entries {
		relative, nameErr := archiveEntryRelativeName(entry.Name)
		if nameErr != nil {
			return nil, nil, nameErr
		}

		if entry.IsSymlink {
			if !extractSymlinks {
				symlinkSkips++
				continue
			}
			if linkErr := validateExtractLinkTarget(relative, entry.LinkTarget); linkErr != nil {
				warnings = append(warnings, linkErr.Message)
				continue
			}
		}

		unique := relative
		if _, exists := used[unique]; exists {
			unique = uniqueArchiveName(relative, entry.IsDir, used)
			warnings = append(warnings, fmt.Sprintf(
				"%s appeared more than once and is extracted as %s.",
				entry.Name, unique,
			))
		}
		used[unique] = struct{}{}

		targets = append(targets, extractTarget{Entry: entry, RelName: unique})
	}

	if symlinkSkips > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%d symbolic link(s) were refused. Enable extractSymlinks to create them where the OS allows.",
			symlinkSkips,
		))
	}

	return targets, warnings, nil
}

func validateExtractLinkTarget(relativeName, linkTarget string) *ArchiveError {
	trimmed := strings.TrimSpace(linkTarget)
	if trimmed == "" {
		return archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the symbolic link %s has an empty target", relativeName), map[string]any{"entry": relativeName})
	}
	if strings.ContainsRune(trimmed, 0) {
		return archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the symbolic link %s has a NUL target", relativeName), map[string]any{"entry": relativeName})
	}

	normalized := strings.ReplaceAll(trimmed, "\\", "/")
	if strings.HasPrefix(normalized, "/") || looksLikeWindowsAbsolute(normalized) {
		return archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the symbolic link %s has an absolute target and was refused", relativeName), map[string]any{"entry": relativeName})
	}

	entryDir := path.Dir(relativeName)
	resolved := path.Clean(path.Join(entryDir, normalized))
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return archiveError(ErrorCodeExtractPathEscape, fmt.Sprintf("the symbolic link %s escapes the destination and was refused", relativeName), map[string]any{"entry": relativeName})
	}

	return nil
}

func extractGuards(entries []extractEntry, archiveSize int64) ([]string, *ArchiveError) {
	warnings := make([]string, 0)
	totalBytes := int64(0)

	if len(entries) > archiveGuards.maxEntries {
		return nil, archiveError(
			ErrorCodeExtractEntryLimit,
			fmt.Sprintf("the archive holds %d entries; the limit is %d", len(entries), archiveGuards.maxEntries),
			map[string]any{"entryCount": len(entries), "limit": archiveGuards.maxEntries},
		)
	}

	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		totalBytes += entry.Size
		if entry.PackedSize > 0 {
			ratio := float64(entry.Size) / float64(entry.PackedSize)
			if ratio > archiveGuards.maxRatio {
				return nil, archiveError(
					ErrorCodeExtractRatioLimit,
					fmt.Sprintf("%s expands %dx and looks like a zip bomb", entry.Name, int(ratio)),
					map[string]any{"entry": entry.Name, "ratio": ratio, "limit": archiveGuards.maxRatio},
				)
			}
			if ratio > archiveGuards.warnRatio {
				warnings = append(warnings, fmt.Sprintf("%s expands %dx; extraction may need a lot of space.", entry.Name, int(ratio)))
			}
		}
	}

	if totalBytes > archiveGuards.maxUncompressedBytes {
		return nil, archiveError(
			ErrorCodeExtractSizeLimit,
			fmt.Sprintf("the archive would write %s; the limit is %s", formatBytesShort(totalBytes), formatBytesShort(archiveGuards.maxUncompressedBytes)),
			map[string]any{"bytes": totalBytes, "limitBytes": archiveGuards.maxUncompressedBytes},
		)
	}
	if totalBytes > archiveGuards.warnUncompressedBytes {
		warnings = append(warnings, fmt.Sprintf("The archive will write %s uncompressed.", formatBytesShort(totalBytes)))
	}

	if archiveSize > 0 && totalBytes > 0 {
		totalRatio := float64(totalBytes) / float64(archiveSize)
		if totalRatio > archiveGuards.maxRatio {
			return nil, archiveError(
				ErrorCodeExtractRatioLimit,
				fmt.Sprintf("the archive expands %dx overall and looks like a zip bomb", int(totalRatio)),
				map[string]any{"ratio": totalRatio, "limit": archiveGuards.maxRatio},
			)
		}
		if totalRatio > archiveGuards.warnRatio {
			warnings = append(warnings, fmt.Sprintf("The archive expands about %dx overall.", int(totalRatio)))
		}
	}

	return warnings, nil
}

func archiveFileSize(archivePath string) (int64, *ArchiveError) {
	info, err := os.Stat(archivePath)
	if err != nil {
		return 0, archiveError(ErrorCodeExtractInputNotFound, fmt.Sprintf("%s was not found", filepath.Base(archivePath)), map[string]any{"inputPath": archivePath})
	}

	return info.Size(), nil
}

func archiveExtractedBase(archivePath string) string {
	return archiveStem(filepath.Base(archivePath)) + "_extracted"
}

func extractPlanMessage(files int, totalBytes int64, destination string) string {
	if files == 1 {
		return fmt.Sprintf("Ready to extract 1 file (%s) into %s.", formatBytesShort(totalBytes), destination)
	}

	return fmt.Sprintf("Ready to extract %d files (%s) into %s.", files, formatBytesShort(totalBytes), destination)
}

// extractExecutePlan extracts or tests exactly the planned archive.
func extractExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := extractRequestFrom(req)
	if parseErr != nil {
		return nil, archiveJobError(parseErr)
	}
	if len(plan.Outputs) != 1 {
		return nil, archiveJobError(archiveError(ErrorCodeExtractOptionInvalid, "the plan does not name an archive input", nil))
	}

	format, encrypted, engineUsed, engine, entries, listErr := listArchive(ctx, parsed.archivePath, parsed.password)
	if listErr != nil {
		jobErr := archiveJobError(listErr)
		return []models.JobResultItem{archiveFailureItem(parsed.archivePath, "", nil, jobErr)}, jobErr
	}
	archiveSize, sizeErr := archiveFileSize(parsed.archivePath)
	if sizeErr != nil {
		jobErr := archiveJobError(sizeErr)
		return []models.JobResultItem{archiveFailureItem(parsed.archivePath, "", nil, jobErr)}, jobErr
	}
	if _, guardErr := extractGuards(entries, archiveSize); guardErr != nil {
		jobErr := archiveJobError(guardErr)
		return []models.JobResultItem{archiveFailureItem(parsed.archivePath, "", nil, jobErr)}, jobErr
	}

	if parsed.mode == extractModeTest {
		return extractTestItem(ctx, parsed, format, engineUsed, entries, archiveSize)
	}

	destination := strings.TrimSpace(plan.Outputs[0].OutputPath)
	if destination == "" {
		jobErr := archiveJobError(archiveError(ErrorCodeExtractOutputDirInvalid, "the plan does not name a destination folder", nil))
		return []models.JobResultItem{archiveFailureItem(parsed.archivePath, "", nil, jobErr)}, jobErr
	}
	if mkdirErr := os.MkdirAll(destination, 0o755); mkdirErr != nil {
		jobErr := archiveJobError(archiveError(ErrorCodeExtractOutputDirInvalid, fmt.Sprintf("%s could not be created", filepath.Base(destination)), map[string]any{"destination": destination}))
		return []models.JobResultItem{archiveFailureItem(parsed.archivePath, destination, nil, jobErr)}, jobErr
	}

	targets, _, targetErr := planExtractTargets(entries, parsed.extractSymlinks)
	if targetErr != nil {
		jobErr := archiveJobError(targetErr)
		return []models.JobResultItem{archiveFailureItem(parsed.archivePath, destination, nil, jobErr)}, jobErr
	}

	var audit extractAudit
	audit.EntryCount = len(entries)

	if engineUsed {
		engineAudit, extractErr := extractArchiveWithEngine(ctx, engine, parsed.archivePath, destination, parsed.password, parsed.extractSymlinks)
		if extractErr != nil {
			jobErr := archiveJobError(extractErr)
			return []models.JobResultItem{archiveFailureItem(parsed.archivePath, destination, nil, jobErr)}, jobErr
		}
		audit = engineAudit
		audit.EntryCount = len(entries)
	} else {
		audit = extractNativeEntries(ctx, parsed, format, entries, targets, destination, onProgress)
	}

	item := extractResultItem(parsed.archivePath, destination, format, encrypted, audit)
	if item.Error != nil {
		return []models.JobResultItem{item}, item.Error
	}

	return []models.JobResultItem{item}, nil
}

func extractTestItem(ctx context.Context, parsed extractRequest, format string, engineUsed bool, entries []extractEntry, archiveSize int64) ([]models.JobResultItem, *models.JobError) {
	var checked int
	var bytes int64
	var testErr *ArchiveError

	if engineUsed {
		binary, ok := sevenZipResolve()
		if !ok {
			testErr = archiveError(ErrorCodeExtractEngineRequired, "7-Zip is required for this archive", map[string]any{"format": format})
		} else {
			checked, testErr = testArchiveWithEngine(ctx, binary, parsed.archivePath, parsed.password)
			bytes = extractEntriesSize(entries)
		}
	} else {
		checked, bytes, testErr = testNativeArchive(ctx, parsed.archivePath, format, archiveSize)
	}
	if testErr != nil {
		jobErr := archiveJobError(testErr)
		return []models.JobResultItem{archiveFailureItem(parsed.archivePath, "", nil, jobErr)}, jobErr
	}
	if !engineUsed {
		checked = len(entries)
	}

	return []models.JobResultItem{{
		InputPath: parsed.archivePath,
		Success:   true,
		Message:   fmt.Sprintf("Integrity check passed for %d entr(y/ies).", checked),
		Details: map[string]any{
			"mode":         extractModeTest,
			"format":       format,
			"entries":      checked,
			"bytes":        bytes,
			"verified":     true,
			"engineTested": engineUsed,
		},
	}}, nil
}

func extractEntriesSize(entries []extractEntry) int64 {
	total := int64(0)
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		total += entry.Size
	}

	return total
}

// extractNativeEntries writes ZIP and TAR entries one by one. A failed entry
// never removes the files written before it; the audit reports both.
func extractNativeEntries(ctx context.Context, parsed extractRequest, format string, entries []extractEntry, targets []extractTarget, destination string, onProgress func(models.JobProgress)) extractAudit {
	audit := extractAudit{EntryCount: len(entries)}
	targetIndex := 0

	report := func(target extractTarget) {
		if onProgress == nil {
			return
		}
		onProgress(models.JobProgress{
			Current: targetIndex,
			Total:   len(targets),
			Stage:   "extract",
			Message: fmt.Sprintf("Extracting %s", strings.TrimSuffix(target.RelName, "/")),
		})
	}

	writeTarget := func(source io.Reader, target extractTarget) {
		if target.Entry.IsDir {
			targetPath, pathErr := resolveInsideDestination(destination, target.RelName)
			if pathErr != nil {
				audit.addFailure(pathErr.Message)
				return
			}
			if mkdirErr := os.MkdirAll(targetPath, 0o755); mkdirErr != nil {
				audit.addFailure(fmt.Sprintf("%s could not be created", target.RelName))
			}
			return
		}
		if target.Entry.IsSymlink {
			_ = createExtractedSymlink(target, destination, &audit)
			return
		}
		if source == nil {
			audit.addFailure(fmt.Sprintf("%s could not be read", target.Entry.Name))
			return
		}
		if writeErr := writeExtractedEntry(ctx, source, target, destination, &audit); writeErr != nil {
			audit.addFailure(writeErr.Message)
		}
	}

	switch format {
	case archiveFormatZip:
		reader, err := zip.OpenReader(parsed.archivePath)
		if err != nil {
			audit.addFailure("the ZIP could not be opened")
			return audit
		}
		defer reader.Close()

		for _, file := range reader.File {
			if targetIndex >= len(targets) {
				break
			}
			if ctx.Err() != nil {
				audit.addFailure("extraction was canceled")
				return audit
			}

			name := normalizeArchiveEntryName(file.Name)
			if name != targets[targetIndex].Entry.Name {
				// The entry was refused at plan time (for example a symlink).
				continue
			}
			target := targets[targetIndex]
			targetIndex++
			report(target)

			var source io.Reader
			if !target.Entry.IsDir && !target.Entry.IsSymlink {
				opened, openErr := file.Open()
				if openErr != nil {
					audit.addFailure(fmt.Sprintf("%s could not be read", target.Entry.Name))
					continue
				}
				source = opened
			}
			writeTarget(source, target)
			if closer, ok := source.(io.Closer); ok && closer != nil {
				_ = closer.Close()
			}
		}
	case archiveFormatTar, archiveFormatTarGz:
		handle, err := os.Open(parsed.archivePath)
		if err != nil {
			audit.addFailure("the TAR could not be opened")
			return audit
		}
		defer handle.Close()

		var source io.Reader = handle
		if format == archiveFormatTarGz {
			gzipReader, gzipErr := gzip.NewReader(handle)
			if gzipErr != nil {
				audit.addFailure("the TAR.GZ could not be opened")
				return audit
			}
			defer gzipReader.Close()
			source = gzipReader
		}

		reader := tar.NewReader(source)
		for {
			header, nextErr := reader.Next()
			if errors.Is(nextErr, io.EOF) {
				break
			}
			if nextErr != nil {
				audit.addFailure("the TAR ended unexpectedly")
				break
			}
			if targetIndex >= len(targets) {
				break
			}
			if ctx.Err() != nil {
				audit.addFailure("extraction was canceled")
				return audit
			}

			name := normalizeArchiveEntryName(header.Name)
			if name != targets[targetIndex].Entry.Name {
				continue
			}
			target := targets[targetIndex]
			targetIndex++
			report(target)

			if header.Typeflag == tar.TypeDir || target.Entry.IsDir {
				writeTarget(nil, target)
				continue
			}
			if target.Entry.IsSymlink {
				writeTarget(nil, target)
				continue
			}
			writeTarget(reader, target)
		}
	default:
		audit.addFailure(fmt.Sprintf("%s has no native extractor", format))
	}

	return audit
}

func writeExtractedEntry(ctx context.Context, source io.Reader, target extractTarget, destination string, audit *extractAudit) *ArchiveError {
	targetPath, pathErr := resolveInsideDestination(destination, target.RelName)
	if pathErr != nil {
		return pathErr
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return archiveError(ErrorCodeExtractEntryFailed, fmt.Sprintf("%s could not be created", target.RelName), map[string]any{"entry": target.RelName})
	}

	if target.Entry.IsDir {
		if mkdirErr := os.MkdirAll(targetPath, 0o755); mkdirErr != nil {
			return archiveError(ErrorCodeExtractEntryFailed, fmt.Sprintf("%s could not be created", target.RelName), map[string]any{"entry": target.RelName})
		}

		return nil
	}
	if target.Entry.IsSymlink {
		return createExtractedSymlink(target, destination, audit)
	}

	file, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			audit.addSkip(fmt.Sprintf("%s already exists and was not overwritten", target.RelName))

			return nil
		}

		return archiveError(ErrorCodeExtractEntryFailed, fmt.Sprintf("%s could not be created", target.RelName), map[string]any{"entry": target.RelName})
	}

	expected := target.Entry.Size
	written := int64(0)
	buffer := make([]byte, 64*1024)
	limit := expected + 1
	var copyErr error
	for written < limit {
		if ctxErr := ctx.Err(); ctxErr != nil {
			copyErr = ctxErr
			break
		}
		chunk := int64(len(buffer))
		if remaining := limit - written; remaining < chunk {
			chunk = remaining
		}
		read, readErr := source.Read(buffer[:chunk])
		if read > 0 {
			if _, writeErr := file.Write(buffer[:read]); writeErr != nil {
				copyErr = writeErr
				break
			}
			written += int64(read)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			copyErr = readErr
			break
		}
	}
	closeErr := file.Close()

	if copyErr != nil {
		_ = os.Remove(targetPath)
		if ctx.Err() != nil {
			return archiveError("CANCELED", ctx.Err().Error(), nil)
		}

		return archiveError(
			ErrorCodeExtractEntryFailed,
			fmt.Sprintf("%s could not be extracted; it may be corrupt or use the wrong password", target.RelName),
			map[string]any{"entry": target.RelName},
		)
	}
	if closeErr != nil {
		_ = os.Remove(targetPath)

		return archiveError(ErrorCodeExtractEntryFailed, fmt.Sprintf("%s could not be written", target.RelName), map[string]any{"entry": target.RelName})
	}
	if written != expected {
		_ = os.Remove(targetPath)
		if written > expected {
			return archiveError(ErrorCodeExtractEntryFailed, fmt.Sprintf("%s is larger than its declared size", target.RelName), map[string]any{"entry": target.RelName, "expectedBytes": expected})
		}

		return archiveError(ErrorCodeExtractEntryFailed, fmt.Sprintf("%s is shorter than its declared size", target.RelName), map[string]any{"entry": target.RelName, "expectedBytes": expected, "actualBytes": written})
	}

	// Prove the file on disk holds the recorded size before reporting success.
	info, statErr := os.Stat(targetPath)
	if statErr != nil || info.Size() != expected {
		_ = os.Remove(targetPath)

		return archiveError(ErrorCodeExtractEntryFailed, fmt.Sprintf("%s did not land with the expected size", target.RelName), map[string]any{"entry": target.RelName})
	}

	audit.Files++
	audit.Bytes += written

	return nil
}

func createExtractedSymlink(target extractTarget, destination string, audit *extractAudit) *ArchiveError {
	if linkErr := validateExtractLinkTarget(target.RelName, target.Entry.LinkTarget); linkErr != nil {
		audit.addSkip(linkErr.Message)

		return nil
	}
	targetPath, pathErr := resolveInsideDestination(destination, target.RelName)
	if pathErr != nil {
		audit.addSkip(pathErr.Message)

		return nil
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		audit.addSkip(fmt.Sprintf("%s could not be created", target.RelName))

		return nil
	}
	_ = os.Remove(targetPath)
	if err := os.Symlink(target.Entry.LinkTarget, targetPath); err != nil {
		audit.addSkip(fmt.Sprintf("%s is a symbolic link that this OS refused", target.RelName))

		return nil
	}

	return nil
}

// relocateExtractedTree moves everything 7-Zip extracted from the private
// staging folder into the destination with the same guards and duplicate policy
// as the native path.
func relocateExtractedTree(staging, destination string, extractSymlinks bool, audit *extractAudit) (extractAudit, *ArchiveError) {
	used := make(map[string]struct{}, 16)

	walkErr := filepath.WalkDir(staging, func(currentPath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if currentPath == staging {
			return nil
		}

		relative, relErr := filepath.Rel(staging, currentPath)
		if relErr != nil {
			return relErr
		}
		relativeSlash := filepath.ToSlash(relative)
		safeName, nameErr := archiveEntryRelativeName(relativeSlash)
		if nameErr != nil {
			audit.addFailure(nameErr.Message)

			if entry.IsDir() {
				return filepath.SkipDir
			}

			return nil
		}

		if entry.IsDir() {
			used[safeName] = struct{}{}
			targetPath, dirErr := resolveInsideDestination(destination, safeName)
			if dirErr == nil {
				_ = os.MkdirAll(targetPath, 0o755)
			}

			return nil
		}

		info, infoErr := entry.Info()
		if infoErr != nil {
			audit.addFailure(fmt.Sprintf("%s could not be inspected", safeName))

			return nil
		}

		unique := safeName
		if _, exists := used[unique]; exists {
			unique = uniqueArchiveName(safeName, false, used)
		}
		used[unique] = struct{}{}

		targetPath, pathErr := resolveInsideDestination(destination, unique)
		if pathErr != nil {
			audit.addFailure(pathErr.Message)

			return nil
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			audit.addFailure(fmt.Sprintf("%s could not be created", unique))

			return nil
		}

		if info.Mode()&os.ModeSymlink != 0 {
			if !extractSymlinks {
				audit.addSkip(fmt.Sprintf("%s is a symbolic link and was refused", unique))

				return nil
			}
			linkTarget, readErr := os.Readlink(currentPath)
			if readErr != nil {
				audit.addSkip(fmt.Sprintf("%s could not be read as a link", unique))

				return nil
			}
			if linkErr := validateExtractLinkTarget(unique, linkTarget); linkErr != nil {
				audit.addSkip(linkErr.Message)

				return nil
			}
			if symlinkErr := os.Symlink(linkTarget, targetPath); symlinkErr != nil {
				audit.addSkip(fmt.Sprintf("%s is a symbolic link that this OS refused", unique))

				return nil
			}

			return nil
		}
		if !info.Mode().IsRegular() {
			audit.addSkip(fmt.Sprintf("%s is a special file and was skipped", unique))

			return nil
		}

		if _, statErr := os.Lstat(targetPath); statErr == nil {
			audit.addSkip(fmt.Sprintf("%s already exists and was not overwritten", unique))

			return nil
		}
		if renameErr := os.Rename(currentPath, targetPath); renameErr != nil {
			audit.addFailure(fmt.Sprintf("%s could not be moved into the destination", unique))

			return nil
		}

		audit.Files++
		audit.Bytes += info.Size()

		return nil
	})
	if walkErr != nil {
		return *audit, archiveError(ErrorCodeExtractFailed, "the extracted files could not be moved into the destination", nil)
	}

	return *audit, nil
}

// testNativeArchive reads every entry and lets the standard library verify the
// stored CRC (ZIP) and the gzip CRC/trailer. Nothing is written.
func testNativeArchive(ctx context.Context, archivePath, format string, archiveSize int64) (int, int64, *ArchiveError) {
	checked := 0
	totalBytes := int64(0)

	switch format {
	case archiveFormatZip:
		reader, err := zip.OpenReader(archivePath)
		if err != nil {
			return 0, 0, archiveError(ErrorCodeExtractIntegrityFailed, "the ZIP could not be opened", nil)
		}
		defer reader.Close()

		for _, file := range reader.File {
			if ctx.Err() != nil {
				return checked, totalBytes, archiveError("CANCELED", ctx.Err().Error(), nil)
			}
			if file.FileInfo().IsDir() || file.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if int64(file.UncompressedSize64) > archiveGuards.maxUncompressedBytes {
				return checked, totalBytes, archiveError(ErrorCodeExtractSizeLimit, fmt.Sprintf("%s exceeds the uncompressed size limit", file.Name), map[string]any{"entry": file.Name})
			}

			source, openErr := file.Open()
			if openErr != nil {
				return checked, totalBytes, archiveError(ErrorCodeExtractIntegrityFailed, fmt.Sprintf("%s could not be read", file.Name), map[string]any{"entry": file.Name})
			}
			copied, copyErr := io.Copy(io.Discard, io.LimitReader(source, int64(file.UncompressedSize64)+1))
			_ = source.Close()
			if copyErr != nil {
				return checked, totalBytes, archiveError(ErrorCodeExtractIntegrityFailed, fmt.Sprintf("%s failed its CRC check", file.Name), map[string]any{"entry": file.Name})
			}
			if copied != int64(file.UncompressedSize64) {
				return checked, totalBytes, archiveError(ErrorCodeExtractIntegrityFailed, fmt.Sprintf("%s did not match its declared size", file.Name), map[string]any{"entry": file.Name})
			}
			checked++
			totalBytes += copied
		}
	case archiveFormatTar, archiveFormatTarGz:
		handle, err := os.Open(archivePath)
		if err != nil {
			return 0, 0, archiveError(ErrorCodeExtractIntegrityFailed, "the archive could not be opened", nil)
		}
		defer handle.Close()

		var source io.Reader = handle
		if format == archiveFormatTarGz {
			gzipReader, gzipErr := gzip.NewReader(handle)
			if gzipErr != nil {
				return 0, 0, archiveError(ErrorCodeExtractIntegrityFailed, "the TAR.GZ could not be opened", nil)
			}
			defer gzipReader.Close()
			source = gzipReader
		}

		reader := tar.NewReader(source)
		for {
			header, nextErr := reader.Next()
			if errors.Is(nextErr, io.EOF) {
				break
			}
			if nextErr != nil {
				return checked, totalBytes, archiveError(ErrorCodeExtractIntegrityFailed, "the TAR ended unexpectedly", nil)
			}
			if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
				continue
			}
			if header.Size > archiveGuards.maxUncompressedBytes {
				return checked, totalBytes, archiveError(ErrorCodeExtractSizeLimit, fmt.Sprintf("%s exceeds the uncompressed size limit", header.Name), map[string]any{"entry": header.Name})
			}
			copied, copyErr := io.Copy(io.Discard, io.LimitReader(reader, header.Size+1))
			if copyErr != nil {
				return checked, totalBytes, archiveError(ErrorCodeExtractIntegrityFailed, fmt.Sprintf("%s could not be read", header.Name), map[string]any{"entry": header.Name})
			}
			if copied != header.Size {
				return checked, totalBytes, archiveError(ErrorCodeExtractIntegrityFailed, fmt.Sprintf("%s did not match its declared size", header.Name), map[string]any{"entry": header.Name})
			}
			checked++
			totalBytes += copied
		}
	default:
		return 0, 0, archiveError(ErrorCodeExtractFormatUnsupported, fmt.Sprintf("%s has no native integrity test", format), map[string]any{"format": format})
	}

	_ = archiveSize

	return checked, totalBytes, nil
}

func extractResultItem(archivePath, destination, format string, encrypted bool, audit extractAudit) models.JobResultItem {
	details := map[string]any{
		"mode":           extractModeExtract,
		"format":         format,
		"entries":        audit.EntryCount,
		"files":          audit.Files,
		"bytes":          audit.Bytes,
		"skippedEntries": len(audit.Skipped),
		"encrypted":      encrypted,
		"verified":       len(audit.Failed) == 0,
	}
	if len(audit.Skipped) > 0 {
		details["skipped"] = audit.Skipped
	}
	if len(audit.Failed) > 0 {
		details["failed"] = audit.Failed
	}

	if len(audit.Failed) > 0 {
		jobErr := archiveJobError(archiveError(
			ErrorCodeExtractEntryFailed,
			fmt.Sprintf("%d entr(y/ies) could not be extracted; the rest were written", len(audit.Failed)),
			map[string]any{"failedEntries": len(audit.Failed), "files": audit.Files, "bytes": audit.Bytes},
		))

		return models.JobResultItem{
			InputPath:  archivePath,
			OutputPath: destination,
			Success:    false,
			Message:    jobErr.Message,
			Error:      jobErr,
			Details:    details,
		}
	}

	message := fmt.Sprintf("Extracted %d file(s), %s", audit.Files, formatBytesShort(audit.Bytes))
	if len(audit.Skipped) > 0 {
		message += fmt.Sprintf("; %d entr(y/ies) skipped", len(audit.Skipped))
	}

	return models.JobResultItem{
		InputPath:   archivePath,
		OutputPath:  destination,
		Outputs:     []string{destination},
		OutputCount: 1,
		Success:     true,
		Message:     message,
		Details:     details,
	}
}
