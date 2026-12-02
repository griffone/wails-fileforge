package files

import (
	"archive/tar"
	"archive/zip"
	"compress/flate"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/toolchain"
)

// Stable detail codes the archive tools emit. Every user-facing failure has one
// of these so the frontend can translate it instead of showing a raw Go error.
const (
	// Creation.
	ErrorCodeArchiveEngineRequired      = "ARCHIVE_ENGINE_REQUIRED"
	ErrorCodeArchiveEngineFailed        = "ARCHIVE_ENGINE_FAILED"
	ErrorCodeArchiveEntryLimit          = "ARCHIVE_ENTRY_LIMIT"
	ErrorCodeArchiveFormatInvalid       = "ARCHIVE_FORMAT_INVALID"
	ErrorCodeArchiveFormatUnsupported   = "ARCHIVE_FORMAT_UNSUPPORTED"
	ErrorCodeArchiveInputLimit          = "ARCHIVE_INPUT_LIMIT"
	ErrorCodeArchiveInputNotFound       = "ARCHIVE_INPUT_NOT_FOUND"
	ErrorCodeArchiveInputRequired       = "ARCHIVE_INPUT_REQUIRED"
	ErrorCodeArchiveLevelInvalid        = "ARCHIVE_LEVEL_INVALID"
	ErrorCodeArchiveOptionInvalid       = "ARCHIVE_OPTION_INVALID"
	ErrorCodeArchiveOutputCollides      = "ARCHIVE_OUTPUT_COLLIDES_INPUT"
	ErrorCodeArchiveOutputDirInvalid    = "ARCHIVE_OUTPUT_DIR_INVALID"
	ErrorCodeArchivePasswordUnsupported = "ARCHIVE_PASSWORD_UNSUPPORTED"
	ErrorCodeArchiveReadFailed          = "ARCHIVE_READ_FAILED"
	ErrorCodeArchiveSizeLimit           = "ARCHIVE_SIZE_LIMIT"
	ErrorCodeArchiveVerifyFailed        = "ARCHIVE_VERIFY_FAILED"
)

const (
	archiveFormatZip   = "zip"
	archiveFormatTar   = "tar"
	archiveFormatTarGz = "tar.gz"
	archiveFormat7z    = "7z"
	archiveFormatRar   = "rar"

	archiveOptionEncryptHeaders = "encryptHeaders"
	archiveOptionFollowSymlinks = "followSymlinks"
	archiveOptionFormat         = "format"
	archiveOptionIncludeHidden  = "includeHidden"
	archiveOptionLevel          = "level"
	archiveOptionPassword       = "password"

	archiveDefaultLevel = 6

	// archiveMaxInputPaths bounds the number of queue entries one job may
	// carry. It is separate from the entry cap: one folder can expand to many
	// archive entries.
	archiveMaxInputPaths = 1000

	archiveOutputKindFile = "file"
	archiveOutputKindDir  = "directory"
)

// archiveLimits groups the bomb guards. It is a value so tests can lower the
// caps and prove them with small, real archives instead of 20 GB fixtures.
type archiveLimits struct {
	maxEntries            int
	maxUncompressedBytes  int64
	warnUncompressedBytes int64
	maxRatio              float64
	warnRatio             float64
}

var archiveGuards = archiveLimits{
	maxEntries:            100_000,
	maxUncompressedBytes:  20 << 30,
	warnUncompressedBytes: 5 << 30,
	maxRatio:              500,
	warnRatio:             100,
}

// sevenZipResolve is replaceable so tests can simulate a machine without the
// optional engine. The real resolver searches PATH.
var sevenZipResolve = func() (toolchain.SevenZipBinary, bool) {
	return toolchain.ResolveSevenZip(nil)
}

// ArchiveError is the typed failure shape both archive tools map to a JobError.
type ArchiveError struct {
	Code    string
	Message string
	Details map[string]any
}

func (e *ArchiveError) Error() string {
	if e == nil {
		return ""
	}

	return e.Message
}

func archiveError(code, message string, details map[string]any) *ArchiveError {
	return &ArchiveError{Code: code, Message: message, Details: details}
}

func archiveJobError(err *ArchiveError) *models.JobError {
	if err == nil {
		return nil
	}

	return models.NewCanonicalJobError(err.Code, err.Message, err.Details)
}

// archiveSourceEntry is one planned entry in a created archive. SourcePath is
// empty for directory entries and for symbolic-link entries that are stored as
// links. CRC32 is filled while the entry is written and used by the read-back
// verification.
type archiveSourceEntry struct {
	SourcePath string
	Name       string
	IsDir      bool
	Size       int64
	CRC32      uint32
}

// archiveCreateRequest is the parsed creation options.
type archiveCreateRequest struct {
	format         string
	level          int
	password       string
	encryptHeaders bool
	includeHidden  bool
	followSymlinks bool
	inputPaths     []string
	outputDir      string
}

// archiveCreatePlan resolves the archive entries, the guards and the exact
// output path without writing anything.
func archiveCreatePlan(req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := archiveCreateRequestFrom(req)
	if parseErr != nil {
		return archivePlanFailure(plan, archiveJobError(parseErr))
	}

	if parsed.password != "" || parsed.format == archiveFormat7z {
		if _, available := sevenZipResolve(); !available {
			return archivePlanFailure(plan, archiveJobError(archiveError(
				ErrorCodeArchiveEngineRequired,
				"7-Zip is required to create 7z or encrypted archives; install 7-Zip and try again",
				map[string]any{"format": parsed.format, "encrypted": parsed.password != ""},
			)))
		}
	}

	entries, missing, warnings, collectErr := collectArchiveEntries(
		parsed.inputPaths,
		parsed.includeHidden,
		parsed.followSymlinks,
	)
	if collectErr != nil {
		return archivePlanFailure(plan, archiveJobError(collectErr))
	}
	if len(missing) > 0 {
		return archivePlanFailure(plan, archiveJobError(archiveError(
			ErrorCodeArchiveInputNotFound,
			fmt.Sprintf("%s was not found", filepath.Base(missing[0])),
			map[string]any{"path": missing[0], "missingCount": len(missing)},
		)))
	}

	totalBytes := archiveEntriesSize(entries)
	if guardErr := archiveGuardCreate(len(entries), totalBytes); guardErr != nil {
		return archivePlanFailure(plan, archiveJobError(guardErr))
	}
	if totalBytes > archiveGuards.warnUncompressedBytes {
		warnings = append(warnings, fmt.Sprintf(
			"The archive holds %s uncompressed. Creating it can take a while and needs comparable free space only while it is written.",
			formatBytesShort(totalBytes),
		))
	}

	if len(entries) == 0 {
		warnings = append(warnings, "The archive will be empty.")
	}

	used := make(map[string]struct{}, 4)
	base := archiveOutputBase(parsed.inputPaths)
	ext := parsed.format
	outputPath, adjusted := outputplan.UniqueFilePath(parsed.outputDir, base, ext, used)
	if archiveCollidesWithInput(outputPath, parsed.inputPaths) {
		return archivePlanFailure(plan, archiveJobError(archiveError(
			ErrorCodeArchiveOutputCollides,
			"the archive path would overwrite an input file; choose another destination",
			map[string]any{"outputPath": outputPath},
		)))
	}

	adopted := archivePlanEntrySummary(len(entries), totalBytes)
	planned := models.PlannedOutput{
		InputPath:   strings.Join(parsed.inputPaths, ","),
		OutputPath:  outputPath,
		OutputKind:  archiveOutputKindFile,
		OutputCount: 1,
		Adjusted:    adjusted,
	}
	if adjusted {
		planned.Warnings = append(planned.Warnings, fmt.Sprintf(
			"%s already exists. Saving as %s.",
			base+"."+ext, filepath.Base(outputPath),
		))
	}
	warnings = append(warnings, planned.Warnings...)

	plan.Success = true
	plan.Message = archiveCreatePlanMessage(parsed.format, len(entries), totalBytes, filepath.Base(outputPath))
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = adopted
	plan.EffectiveOptions[archiveOptionFormat] = parsed.format
	plan.EffectiveOptions[archiveOptionLevel] = parsed.level
	plan.EffectiveOptions[archiveOptionIncludeHidden] = parsed.includeHidden
	plan.EffectiveOptions[archiveOptionFollowSymlinks] = parsed.followSymlinks
	plan.EffectiveOptions[archiveOptionEncryptHeaders] = parsed.encryptHeaders
	plan.EffectiveOptions["encrypted"] = parsed.password != ""

	return plan, nil
}

// archiveExecutePlan creates exactly the planned archive. The produced file is
// re-opened and compared against the planned entries before it is moved into
// place, so a corrupt write never becomes the visible output.
func archiveExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := archiveCreateRequestFrom(req)
	if parseErr != nil {
		return nil, archiveJobError(parseErr)
	}

	if len(plan.Outputs) != 1 || strings.TrimSpace(plan.Outputs[0].OutputPath) == "" {
		return nil, archiveJobError(archiveError(
			ErrorCodeArchiveOptionInvalid, "the plan does not name an archive output", nil,
		))
	}
	inputPath := plan.Outputs[0].InputPath
	outputPath := plan.Outputs[0].OutputPath

	entries, _, _, collectErr := collectArchiveEntries(
		parsed.inputPaths, parsed.includeHidden, parsed.followSymlinks,
	)
	if collectErr != nil {
		return []models.JobResultItem{archiveFailureItem(inputPath, outputPath, nil, archiveJobError(collectErr))}, archiveJobError(collectErr)
	}
	totalBytes := archiveEntriesSize(entries)
	if guardErr := archiveGuardCreate(len(entries), totalBytes); guardErr != nil {
		return []models.JobResultItem{archiveFailureItem(inputPath, outputPath, nil, archiveJobError(guardErr))}, archiveJobError(guardErr)
	}

	tempPath, tempErr := archiveTempPath(outputPath)
	if tempErr != nil {
		jobErr := archiveJobError(archiveError(
			ErrorCodeArchiveOutputDirInvalid,
			fmt.Sprintf("%s is not writable", filepath.Base(filepath.Dir(outputPath))),
			map[string]any{"outputPath": outputPath},
		))
		return []models.JobResultItem{archiveFailureItem(inputPath, outputPath, nil, jobErr)}, jobErr
	}

	cleanup := func() { _ = os.Remove(tempPath) }

	engine, engineAvailable := sevenZipResolve()
	useEngine := parsed.password != "" || parsed.format == archiveFormat7z

	verifyMethod := "crc"
	var createErr *ArchiveError
	if useEngine {
		if !engineAvailable {
			jobErr := archiveJobError(archiveError(
				ErrorCodeArchiveEngineRequired,
				"7-Zip is required to create 7z or encrypted archives; install 7-Zip and try again",
				map[string]any{"format": parsed.format, "encrypted": parsed.password != ""},
			))
			cleanup()
			return []models.JobResultItem{archiveFailureItem(inputPath, outputPath, nil, jobErr)}, jobErr
		}
		createErr = createArchiveWithEngine(ctx, engine, tempPath, parsed, entries, onProgress)
		verifyMethod = "7z t"
	} else {
		createErr = createNativeArchive(ctx, tempPath, parsed.format, parsed.level, entries, onProgress)
	}
	if createErr != nil {
		cleanup()
		jobErr := archiveJobError(createErr)
		return []models.JobResultItem{archiveFailureItem(inputPath, outputPath, nil, jobErr)}, jobErr
	}

	if !useEngine {
		if verifyErr := verifyCreatedArchive(tempPath, parsed.format, entries); verifyErr != nil {
			cleanup()
			jobErr := archiveJobError(verifyErr)
			return []models.JobResultItem{archiveFailureItem(inputPath, outputPath, nil, jobErr)}, jobErr
		}
	} else {
		if verifyErr := verifyArchiveWithEngine(ctx, engine, tempPath, parsed.password); verifyErr != nil {
			cleanup()
			jobErr := archiveJobError(verifyErr)
			return []models.JobResultItem{archiveFailureItem(inputPath, outputPath, nil, jobErr)}, jobErr
		}
	}

	if replaceErr := fsx.ReplaceFile(tempPath, outputPath); replaceErr != nil {
		cleanup()
		jobErr := archiveJobError(archiveError(
			ErrorCodeArchiveReadFailed,
			fmt.Sprintf("%s could not be written", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath},
		))
		return []models.JobResultItem{archiveFailureItem(inputPath, outputPath, nil, jobErr)}, jobErr
	}

	outputSize := int64(0)
	if info, statErr := os.Stat(outputPath); statErr == nil {
		outputSize = info.Size()
	}

	details := map[string]any{
		"format":          parsed.format,
		"entryCount":      len(entries),
		"bytes":           totalBytes,
		"outputSizeBytes": outputSize,
		"encrypted":       parsed.password != "",
		"verified":        true,
		"verifyMethod":    verifyMethod,
	}
	if parsed.format == archiveFormat7z || parsed.password != "" {
		details["engine"] = engine.Name
	}

	return []models.JobResultItem{{
		InputPath:   inputPath,
		OutputPath:  outputPath,
		Outputs:     []string{outputPath},
		OutputCount: 1,
		Success:     true,
		Message:     archiveCreateSuccessMessage(parsed.format, len(entries), filepath.Base(outputPath)),
		Details:     details,
	}}, nil
}

func archiveCreateRequestFrom(req models.JobRequest) (archiveCreateRequest, *ArchiveError) {
	if strings.TrimSpace(req.Mode) != "single" {
		return archiveCreateRequest{}, archiveError(
			ErrorCodeArchiveOptionInvalid,
			"an archive job creates one archive and runs in single mode",
			map[string]any{"mode": req.Mode},
		)
	}
	if len(req.InputPaths) == 0 {
		return archiveCreateRequest{}, archiveError(
			ErrorCodeArchiveInputRequired, "at least 1 file or folder is required", nil,
		)
	}
	if len(req.InputPaths) > archiveMaxInputPaths {
		return archiveCreateRequest{}, archiveError(
			ErrorCodeArchiveInputLimit,
			fmt.Sprintf("an archive job accepts at most %d queue entries", archiveMaxInputPaths),
			map[string]any{"count": len(req.InputPaths), "limit": archiveMaxInputPaths},
		)
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, raw := range req.InputPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return archiveCreateRequest{}, archiveError(
				ErrorCodeArchiveInputRequired, "an input path is empty", nil,
			)
		}
		inputPaths = append(inputPaths, filepath.Clean(trimmed))
	}

	format := strings.ToLower(strings.TrimSpace(optionString(req.Options, archiveOptionFormat)))
	if format == "" {
		format = archiveFormatZip
	}
	switch format {
	case archiveFormatZip, archiveFormatTar, archiveFormatTarGz, archiveFormat7z:
	case archiveFormatRar:
		return archiveCreateRequest{}, archiveError(
			ErrorCodeArchiveFormatUnsupported,
			"FileForge cannot create RAR archives; extract them instead",
			map[string]any{"format": format},
		)
	default:
		return archiveCreateRequest{}, archiveError(
			ErrorCodeArchiveFormatInvalid,
			fmt.Sprintf("options.format must be zip, tar, tar.gz or 7z, not %q", format),
			map[string]any{"format": format},
		)
	}

	level, levelErr := archiveLevelOption(req.Options)
	if levelErr != nil {
		return archiveCreateRequest{}, levelErr
	}

	includeHidden := true
	if value, ok := planBoolOption(req.Options, archiveOptionIncludeHidden); ok {
		includeHidden = value
	}
	followSymlinks := false
	if value, ok := planBoolOption(req.Options, archiveOptionFollowSymlinks); ok {
		followSymlinks = value
	}
	encryptHeaders := false
	if value, ok := planBoolOption(req.Options, archiveOptionEncryptHeaders); ok {
		encryptHeaders = value
	}

	password := optionRawString(req.Options, archiveOptionPassword)

	if password != "" {
		switch format {
		case archiveFormatTar, archiveFormatTarGz:
			return archiveCreateRequest{}, archiveError(
				ErrorCodeArchivePasswordUnsupported,
				"TAR and TAR.GZ cannot be encrypted; use ZIP (AES-256) or 7z",
				map[string]any{"format": format},
			)
		}
	}
	if encryptHeaders {
		if format != archiveFormat7z {
			return archiveCreateRequest{}, archiveError(
				ErrorCodeArchiveOptionInvalid,
				"options.encryptHeaders is only supported for 7z archives",
				map[string]any{"format": format},
			)
		}
		if password == "" {
			return archiveCreateRequest{}, archiveError(
				ErrorCodeArchiveOptionInvalid,
				"options.encryptHeaders requires a password",
				nil,
			)
		}
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir == "" {
		outputDir = filepath.Dir(inputPaths[0])
	}
	outputDir = filepath.Clean(outputDir)
	if dirErr := archiveValidateOutputDir(outputDir); dirErr != nil {
		return archiveCreateRequest{}, dirErr
	}

	return archiveCreateRequest{
		format:         format,
		level:          level,
		password:       password,
		encryptHeaders: encryptHeaders,
		includeHidden:  includeHidden,
		followSymlinks: followSymlinks,
		inputPaths:     inputPaths,
		outputDir:      outputDir,
	}, nil
}

func archiveLevelOption(options map[string]any) (int, *ArchiveError) {
	raw, present := options[archiveOptionLevel]
	if !present || raw == nil {
		return archiveDefaultLevel, nil
	}

	level := -1
	switch value := raw.(type) {
	case int:
		level = value
	case int64:
		level = int(value)
	case float64:
		if value != float64(int(value)) {
			return 0, archiveError(ErrorCodeArchiveLevelInvalid, "options.level must be a whole number from 0 to 9", nil)
		}
		level = int(value)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return 0, archiveError(ErrorCodeArchiveLevelInvalid, "options.level must be a whole number from 0 to 9", nil)
		}
		level = parsed
	default:
		return 0, archiveError(ErrorCodeArchiveLevelInvalid, "options.level must be a whole number from 0 to 9", nil)
	}

	if level < 0 || level > 9 {
		return 0, archiveError(
			ErrorCodeArchiveLevelInvalid,
			fmt.Sprintf("options.level must be between 0 and 9, not %d", level),
			map[string]any{"level": level},
		)
	}

	return level, nil
}

// collectArchiveEntries expands files and folders into deterministic archive
// entries. Hidden entries are skipped when includeHidden is false. Symbolic
// links are skipped with a warning by default; followSymlinks archives the
// target content of a link to a regular file and still skips links to folders
// so a loop cannot explode the entry list.
func collectArchiveEntries(inputPaths []string, includeHidden, followSymlinks bool) ([]archiveSourceEntry, []string, []string, *ArchiveError) {
	entries := make([]archiveSourceEntry, 0, 32)
	missing := make([]string, 0)
	warnings := make([]string, 0)
	skippedSymlinks := 0
	skippedOther := 0
	skippedHidden := 0

	for _, inputPath := range inputPaths {
		info, err := os.Lstat(inputPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				missing = append(missing, inputPath)
				continue
			}

			return nil, nil, nil, archiveError(
				ErrorCodeArchiveReadFailed,
				fmt.Sprintf("%s could not be read", filepath.Base(inputPath)),
				map[string]any{"path": inputPath},
			)
		}

		rootName := filepath.Base(filepath.Clean(inputPath))
		if isHiddenName(rootName) && !includeHidden {
			skippedHidden++
			continue
		}

		if info.Mode()&os.ModeSymlink != 0 {
			target, targetInfo, ok := resolveArchiveSymlink(inputPath, followSymlinks)
			if !ok {
				skippedSymlinks++
				continue
			}
			if targetInfo.IsDir() {
				// Archiving a link to a folder can loop. Refuse it explicitly.
				skippedSymlinks++
				warnings = append(warnings, fmt.Sprintf(
					"%s is a symbolic link to a folder and was skipped.", filepath.Base(inputPath),
				))
				continue
			}
			entries = append(entries, archiveSourceEntry{
				SourcePath: target,
				Name:       rootName,
				Size:       targetInfo.Size(),
			})
			continue
		}

		if info.IsDir() {
			// A single selected folder contributes its contents at the archive
			// root, so opening the archive does not repeat the folder name.
			// Several inputs keep their base names to stay unambiguous.
			prefix := rootName + "/"
			if len(inputPaths) == 1 {
				prefix = ""
			}
			walkEntries, walkWarnings, walkErr := collectArchiveDirEntries(inputPath, prefix, includeHidden, followSymlinks)
			if walkErr != nil {
				return nil, nil, nil, walkErr
			}
			entries = append(entries, walkEntries...)
			warnings = append(warnings, walkWarnings...)
			for _, warning := range walkWarnings {
				switch {
				case strings.Contains(warning, "symbolic link"):
					skippedSymlinks++
				case strings.Contains(warning, "hidden"):
					skippedHidden++
				case strings.Contains(warning, "special file"):
					skippedOther++
				}
			}
			continue
		}

		if !info.Mode().IsRegular() {
			skippedOther++
			continue
		}

		entries = append(entries, archiveSourceEntry{
			SourcePath: inputPath,
			Name:       rootName,
			Size:       info.Size(),
		})
	}

	entries = dedupeArchiveEntryNames(entries, &warnings)
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})

	if skippedSymlinks > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%d symbolic link(s) were skipped. Enable followSymlinks to archive link targets.",
			skippedSymlinks,
		))
	}
	if skippedOther > 0 {
		warnings = append(warnings, fmt.Sprintf("%d special file(s) were skipped.", skippedOther))
	}
	if skippedHidden > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%d hidden entr(y/ies) were skipped. Enable includeHidden to archive them.",
			skippedHidden,
		))
	}

	return entries, missing, warnings, nil
}

func collectArchiveDirEntries(rootPath, prefix string, includeHidden, followSymlinks bool) ([]archiveSourceEntry, []string, *ArchiveError) {
	entries := make([]archiveSourceEntry, 0, 16)
	warnings := make([]string, 0)

	walkErr := filepath.WalkDir(rootPath, func(currentPath string, dirEntry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if currentPath == rootPath {
			return nil
		}

		relative, relErr := filepath.Rel(rootPath, currentPath)
		if relErr != nil {
			return relErr
		}
		name := prefix + filepath.ToSlash(relative)

		if isHiddenName(dirEntry.Name()) && !includeHidden {
			if dirEntry.IsDir() {
				warnings = append(warnings, fmt.Sprintf("%s is hidden and was skipped.", name))

				return filepath.SkipDir
			}
			warnings = append(warnings, fmt.Sprintf("%s is hidden and was skipped.", name))

			return nil
		}

		info, infoErr := dirEntry.Info()
		if infoErr != nil {
			return infoErr
		}

		switch {
		case info.IsDir():
			empty, emptyErr := archiveDirIsEmpty(currentPath)
			if emptyErr != nil {
				return emptyErr
			}
			if empty {
				entries = append(entries, archiveSourceEntry{Name: name + "/", IsDir: true})
			}

			return nil
		case info.Mode()&os.ModeSymlink != 0:
			target, targetInfo, ok := resolveArchiveSymlink(currentPath, followSymlinks)
			if !ok {
				warnings = append(warnings, fmt.Sprintf("%s is a symbolic link and was skipped.", name))

				return nil
			}
			if targetInfo.IsDir() {
				warnings = append(warnings, fmt.Sprintf("%s is a symbolic link to a folder and was skipped.", name))

				return nil
			}
			entries = append(entries, archiveSourceEntry{
				SourcePath: target,
				Name:       name,
				Size:       targetInfo.Size(),
			})

			return nil
		case info.Mode().IsRegular():
			entries = append(entries, archiveSourceEntry{
				SourcePath: currentPath,
				Name:       name,
				Size:       info.Size(),
			})

			return nil
		default:
			warnings = append(warnings, fmt.Sprintf("%s is a special file and was skipped.", name))

			return nil
		}
	})
	if walkErr != nil {
		return nil, nil, archiveError(
			ErrorCodeArchiveReadFailed,
			fmt.Sprintf("%s could not be read", filepath.Base(rootPath)),
			map[string]any{"path": rootPath},
		)
	}

	return entries, warnings, nil
}

func resolveArchiveSymlink(linkPath string, follow bool) (string, fs.FileInfo, bool) {
	if !follow {
		return "", nil, false
	}
	target, err := filepath.EvalSymlinks(linkPath)
	if err != nil {
		return "", nil, false
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", nil, false
	}

	return target, info, true
}

func archiveDirIsEmpty(dir string) (bool, error) {
	handle, err := os.Open(dir)
	if err != nil {
		return false, err
	}
	defer handle.Close()

	names, readErr := handle.Readdirnames(1)
	if errors.Is(readErr, io.EOF) {
		return true, nil
	}
	if readErr != nil {
		return false, readErr
	}

	return len(names) == 0, nil
}

func isHiddenName(name string) bool {
	return strings.HasPrefix(name, ".") && name != "." && name != ".."
}

// dedupeArchiveEntryNames makes every name unique. It inserts a counter before
// the extension for files and appends it to the folder name, which is the same
// rule the extractor uses for duplicate entries. The result is deterministic
// because the caller sorts entries afterwards.
func dedupeArchiveEntryNames(entries []archiveSourceEntry, warnings *[]string) []archiveSourceEntry {
	seen := make(map[string]struct{}, len(entries))
	for index := range entries {
		name := entries[index].Name
		if _, exists := seen[name]; !exists {
			seen[name] = struct{}{}
			continue
		}

		unique := uniqueArchiveName(name, entries[index].IsDir, seen)
		*warnings = append(*warnings, fmt.Sprintf(
			"%s appeared more than once and was saved as %s.", strings.TrimSuffix(name, "/"), strings.TrimSuffix(unique, "/"),
		))
		entries[index].Name = unique
		seen[unique] = struct{}{}
	}

	return entries
}

func uniqueArchiveName(name string, isDir bool, used map[string]struct{}) string {
	trimmed := name
	suffixSlash := false
	if strings.HasSuffix(trimmed, "/") {
		suffixSlash = true
		trimmed = strings.TrimSuffix(trimmed, "/")
	}

	dir, base := path.Split(trimmed)
	ext := ""
	if !isDir {
		ext = path.Ext(base)
		base = strings.TrimSuffix(base, ext)
	}

	for counter := 2; counter <= 10_000; counter++ {
		candidate := fmt.Sprintf("%s%s-%d%s", dir, base, counter, ext)
		if suffixSlash {
			candidate += "/"
		}
		if _, exists := used[candidate]; !exists {
			return candidate
		}
	}

	candidate := fmt.Sprintf("%s%s-final%s", dir, base, ext)
	if suffixSlash {
		candidate += "/"
	}

	return candidate
}

func archiveEntriesSize(entries []archiveSourceEntry) int64 {
	total := int64(0)
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		total += entry.Size
	}

	return total
}

// archiveGuardCreate applies the entry and uncompressed-size caps at plan time
// and again before writing.
func archiveGuardCreate(entryCount int, totalBytes int64) *ArchiveError {
	if entryCount > archiveGuards.maxEntries {
		return archiveError(
			ErrorCodeArchiveEntryLimit,
			fmt.Sprintf("the archive would contain %d entries; the limit is %d", entryCount, archiveGuards.maxEntries),
			map[string]any{"entryCount": entryCount, "limit": archiveGuards.maxEntries},
		)
	}
	if totalBytes > archiveGuards.maxUncompressedBytes {
		return archiveError(
			ErrorCodeArchiveSizeLimit,
			fmt.Sprintf("the archive would hold %s uncompressed; the limit is %s", formatBytesShort(totalBytes), formatBytesShort(archiveGuards.maxUncompressedBytes)),
			map[string]any{"bytes": totalBytes, "limitBytes": archiveGuards.maxUncompressedBytes},
		)
	}

	return nil
}

func archiveValidateOutputDir(dir string) *ArchiveError {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return archiveError(
			ErrorCodeArchiveOutputDirInvalid,
			fmt.Sprintf("%s is not a usable output folder", filepath.Base(dir)),
			map[string]any{"outputDir": dir},
		)
	}
	if probeErr := fsx.WriteProbe(dir); probeErr != nil {
		return archiveError(
			ErrorCodeArchiveOutputDirInvalid,
			fmt.Sprintf("%s is not writable", filepath.Base(dir)),
			map[string]any{"outputDir": dir},
		)
	}

	return nil
}

func archiveOutputBase(inputPaths []string) string {
	if len(inputPaths) != 1 {
		return "archive"
	}

	clean := filepath.Clean(inputPaths[0])
	if info, err := os.Stat(clean); err == nil && info.IsDir() {
		return filepath.Base(clean)
	}

	return archiveStem(filepath.Base(clean))
}

// archiveStem strips one extension, plus the double extension of a tarball, so
// `report.docx` becomes `report` and `backup.tar.gz` becomes `backup`.
func archiveStem(name string) string {
	lower := strings.ToLower(name)
	for _, suffix := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tgz"} {
		if strings.HasSuffix(lower, suffix) {
			return name[:len(name)-len(suffix)]
		}
	}

	if strings.HasPrefix(name, ".") && strings.Count(name, ".") == 1 {
		return name
	}

	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if stem == "" || stem == "." || stem == ".." {
		return "archive"
	}

	return stem
}

func archiveCollidesWithInput(outputPath string, inputPaths []string) bool {
	outputKey := fsx.HostPathKey(outputPath)
	for _, inputPath := range inputPaths {
		if fsx.HostPathKey(inputPath) == outputKey {
			return true
		}
	}

	return false
}

func archivePlanEntrySummary(entryCount int, totalBytes int64) map[string]any {
	return map[string]any{
		"entryCount": entryCount,
		"totalBytes": totalBytes,
	}
}

func archiveTempPath(outputPath string) (string, error) {
	dir := filepath.Dir(outputPath)
	temp, err := os.CreateTemp(dir, ".fileforge-archive-*.tmp")
	if err != nil {
		return "", err
	}
	name := temp.Name()
	if closeErr := temp.Close(); closeErr != nil {
		_ = os.Remove(name)

		return "", closeErr
	}
	// The engine and the native writers create the file themselves; an empty
	// placeholder would be mistaken for an existing archive.
	if removeErr := os.Remove(name); removeErr != nil {
		return "", removeErr
	}

	return name, nil
}

// createNativeArchive writes ZIP, TAR or TAR.GZ with the standard library. Each
// source file is streamed once; its CRC-32 is recorded for the verification
// pass so the caller never trusts the writer's word.
func createNativeArchive(ctx context.Context, outputPath, format string, level int, entries []archiveSourceEntry, onProgress func(models.JobProgress)) *ArchiveError {
	file, err := os.Create(outputPath)
	if err != nil {
		return archiveError(
			ErrorCodeArchiveOutputDirInvalid,
			fmt.Sprintf("%s could not be created", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath},
		)
	}
	defer file.Close()

	total := len(entries)
	report := func(index int, entry archiveSourceEntry) {
		if onProgress == nil {
			return
		}
		onProgress(models.JobProgress{
			Current: index + 1,
			Total:   total,
			Stage:   "archive",
			Message: fmt.Sprintf("Archiving %s", strings.TrimSuffix(entry.Name, "/")),
		})
	}

	switch format {
	case archiveFormatZip:
		return createZipArchive(ctx, file, level, entries, report)
	case archiveFormatTar:
		writer := tar.NewWriter(file)
		defer writer.Close()

		return createTarArchive(ctx, writer, entries, report)
	case archiveFormatTarGz:
		gzipWriter := gzip.NewWriter(file)
		tarWriter := tar.NewWriter(gzipWriter)

		writeErr := createTarArchive(ctx, tarWriter, entries, report)
		if closeErr := tarWriter.Close(); closeErr != nil && writeErr == nil {
			writeErr = archiveError(ErrorCodeArchiveReadFailed, "the archive could not be closed", nil)
		}
		if closeErr := gzipWriter.Close(); closeErr != nil && writeErr == nil {
			writeErr = archiveError(ErrorCodeArchiveReadFailed, "the archive could not be closed", nil)
		}

		return writeErr
	default:
		return archiveError(
			ErrorCodeArchiveFormatUnsupported,
			fmt.Sprintf("%s is not a native archive format", format),
			map[string]any{"format": format},
		)
	}
}

func createZipArchive(ctx context.Context, file *os.File, level int, entries []archiveSourceEntry, report func(int, archiveSourceEntry)) *ArchiveError {
	writer := zip.NewWriter(file)
	defer writer.Close()

	method := zip.Deflate
	if level == 0 {
		method = zip.Store
	} else {
		writer.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
			return flate.NewWriter(out, level)
		})
	}

	for index := range entries {
		entry := &entries[index]
		if ctx.Err() != nil {
			return archiveError("CANCELED", ctx.Err().Error(), nil)
		}
		report(index, *entry)

		header := &zip.FileHeader{
			Name:   entry.Name,
			Method: method,
		}
		if entry.IsDir {
			header.Name = strings.TrimSuffix(entry.Name, "/") + "/"
			header.Method = zip.Store
			header.SetMode(os.ModeDir | 0o755)
		} else if info, err := os.Stat(entry.SourcePath); err == nil {
			header.SetMode(info.Mode())
			header.Modified = info.ModTime()
		} else {
			header.SetMode(0o644)
		}

		part, err := writer.CreateHeader(header)
		if err != nil {
			return archiveError(ErrorCodeArchiveReadFailed, fmt.Sprintf("%s could not be added", entry.Name), map[string]any{"entry": entry.Name})
		}
		if entry.IsDir {
			continue
		}

		copied, copyErr := copyArchiveSource(ctx, part, entry)
		if copyErr != nil {
			return copyErr
		}
		entry.Size = copied
	}

	return nil
}

func createTarArchive(ctx context.Context, writer *tar.Writer, entries []archiveSourceEntry, report func(int, archiveSourceEntry)) *ArchiveError {
	for index := range entries {
		entry := &entries[index]
		if ctx.Err() != nil {
			return archiveError("CANCELED", ctx.Err().Error(), nil)
		}
		report(index, *entry)

		header := &tar.Header{
			Name: entry.Name,
			Mode: 0o644,
		}
		if entry.IsDir {
			header.Name = strings.TrimSuffix(entry.Name, "/") + "/"
			header.Typeflag = tar.TypeDir
			header.Mode = 0o755
			if err := writer.WriteHeader(header); err != nil {
				return archiveError(ErrorCodeArchiveReadFailed, fmt.Sprintf("%s could not be added", entry.Name), map[string]any{"entry": entry.Name})
			}
			continue
		}

		info, err := os.Stat(entry.SourcePath)
		if err != nil {
			return archiveError(ErrorCodeArchiveReadFailed, fmt.Sprintf("%s could not be read", entry.Name), map[string]any{"entry": entry.Name})
		}
		header.Size = info.Size()
		header.Mode = int64(info.Mode().Perm())
		header.ModTime = info.ModTime()
		if err := writer.WriteHeader(header); err != nil {
			return archiveError(ErrorCodeArchiveReadFailed, fmt.Sprintf("%s could not be added", entry.Name), map[string]any{"entry": entry.Name})
		}

		copied, copyErr := copyArchiveSource(ctx, writer, entry)
		if copyErr != nil {
			return copyErr
		}
		entry.Size = copied
	}

	return nil
}

// copyArchiveSource streams one file into the archive while measuring its size
// and CRC-32. A source that changed size after planning is reported instead of
// silently producing a header that disagrees with the bytes.
func copyArchiveSource(ctx context.Context, destination io.Writer, entry *archiveSourceEntry) (int64, *ArchiveError) {
	source, err := os.Open(entry.SourcePath)
	if err != nil {
		return 0, archiveError(ErrorCodeArchiveReadFailed, fmt.Sprintf("%s could not be read", entry.Name), map[string]any{"entry": entry.Name})
	}
	defer source.Close()

	hash := crc32.NewIEEE()
	buffer := make([]byte, 64*1024)
	written := int64(0)
	for {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return written, archiveError("CANCELED", ctxErr.Error(), nil)
		}

		read, readErr := source.Read(buffer)
		if read > 0 {
			if _, writeErr := destination.Write(buffer[:read]); writeErr != nil {
				return written, archiveError(ErrorCodeArchiveReadFailed, fmt.Sprintf("%s could not be written", entry.Name), map[string]any{"entry": entry.Name})
			}
			hash.Write(buffer[:read])
			written += int64(read)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return written, archiveError(ErrorCodeArchiveReadFailed, fmt.Sprintf("%s could not be read", entry.Name), map[string]any{"entry": entry.Name})
		}
	}

	entry.CRC32 = hash.Sum32()

	return written, nil
}

// verifyCreatedArchive re-opens the produced archive with the matching reader
// and compares every planned entry name and size, plus the CRC-32 recorded
// while writing.
func verifyCreatedArchive(archivePath, format string, entries []archiveSourceEntry) *ArchiveError {
	expected := make(map[string]archiveSourceEntry, len(entries))
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name, "/")
		expected[name] = entry
	}

	switch format {
	case archiveFormatZip:
		return verifyZipArchive(archivePath, expected)
	case archiveFormatTar, archiveFormatTarGz:
		return verifyTarArchive(archivePath, format, expected)
	default:
		return archiveError(ErrorCodeArchiveFormatUnsupported, fmt.Sprintf("%s has no native verifier", format), map[string]any{"format": format})
	}
}

func verifyZipArchive(archivePath string, expected map[string]archiveSourceEntry) *ArchiveError {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return archiveError(ErrorCodeArchiveVerifyFailed, "the written ZIP could not be re-opened", nil)
	}
	defer reader.Close()

	seen := make(map[string]struct{}, len(reader.File))
	for _, file := range reader.File {
		name := strings.TrimSuffix(file.Name, "/")
		entry, ok := expected[name]
		if !ok {
			return archiveError(ErrorCodeArchiveVerifyFailed, fmt.Sprintf("the archive contains an unplanned entry: %s", name), map[string]any{"entry": name})
		}
		seen[name] = struct{}{}

		if entry.IsDir || strings.HasSuffix(file.Name, "/") {
			continue
		}
		if int64(file.UncompressedSize64) != entry.Size {
			return archiveError(
				ErrorCodeArchiveVerifyFailed,
				fmt.Sprintf("%s has %d bytes in the archive, planned %d", name, file.UncompressedSize64, entry.Size),
				map[string]any{"entry": name, "expectedBytes": entry.Size, "actualBytes": file.UncompressedSize64},
			)
		}
		if entry.CRC32 != 0 && file.CRC32 != 0 && file.CRC32 != entry.CRC32 {
			return archiveError(
				ErrorCodeArchiveVerifyFailed,
				fmt.Sprintf("%s failed its CRC check", name),
				map[string]any{"entry": name, "expectedCRC": entry.CRC32, "actualCRC": file.CRC32},
			)
		}
	}

	for name := range expected {
		if _, ok := seen[name]; !ok {
			return archiveError(ErrorCodeArchiveVerifyFailed, fmt.Sprintf("%s is missing from the archive", name), map[string]any{"entry": name})
		}
	}

	return nil
}

func verifyTarArchive(archivePath, format string, expected map[string]archiveSourceEntry) *ArchiveError {
	file, err := os.Open(archivePath)
	if err != nil {
		return archiveError(ErrorCodeArchiveVerifyFailed, "the written archive could not be re-opened", nil)
	}
	defer file.Close()

	var source io.Reader = file
	if format == archiveFormatTarGz {
		gzipReader, gzipErr := gzip.NewReader(file)
		if gzipErr != nil {
			return archiveError(ErrorCodeArchiveVerifyFailed, "the written TAR.GZ could not be re-opened", nil)
		}
		defer gzipReader.Close()
		source = gzipReader
	}

	reader := tar.NewReader(source)
	seen := make(map[string]struct{}, len(expected))
	for {
		header, nextErr := reader.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return archiveError(ErrorCodeArchiveVerifyFailed, "the written TAR could not be read back", nil)
		}

		name := strings.TrimSuffix(header.Name, "/")
		entry, ok := expected[name]
		if !ok {
			return archiveError(ErrorCodeArchiveVerifyFailed, fmt.Sprintf("the archive contains an unplanned entry: %s", name), map[string]any{"entry": name})
		}
		seen[name] = struct{}{}

		if header.Typeflag == tar.TypeDir {
			continue
		}

		hash := crc32.NewIEEE()
		copied, copyErr := io.Copy(hash, reader)
		if copyErr != nil {
			return archiveError(ErrorCodeArchiveVerifyFailed, fmt.Sprintf("%s could not be read back", name), map[string]any{"entry": name})
		}
		if copied != entry.Size {
			return archiveError(ErrorCodeArchiveVerifyFailed, fmt.Sprintf("%s has %d bytes in the archive, planned %d", name, copied, entry.Size), map[string]any{"entry": name})
		}
		if entry.CRC32 != 0 && hash.Sum32() != entry.CRC32 {
			return archiveError(ErrorCodeArchiveVerifyFailed, fmt.Sprintf("%s failed its CRC check", name), map[string]any{"entry": name})
		}
	}

	for name := range expected {
		if _, ok := seen[name]; !ok {
			return archiveError(ErrorCodeArchiveVerifyFailed, fmt.Sprintf("%s is missing from the archive", name), map[string]any{"entry": name})
		}
	}

	return nil
}

func archiveFailureItem(inputPath, outputPath string, details map[string]any, jobErr *models.JobError) models.JobResultItem {
	return models.JobResultItem{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Success:    false,
		Message:    jobErr.Message,
		Error:      jobErr,
		Details:    details,
	}
}

func archivePlanFailure(plan models.PlanJobResponse, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr

	return plan, jobErr
}

func archiveCreatePlanMessage(format string, entryCount int, totalBytes int64, outputName string) string {
	label := archiveFormatLabel(format)
	if entryCount == 1 {
		return fmt.Sprintf("Ready to create %s with 1 entry (%s).", outputName, formatBytesShort(totalBytes))
	}

	return fmt.Sprintf("Ready to create %s with %d entries in %s (%s).", outputName, entryCount, label, formatBytesShort(totalBytes))
}

func archiveCreateSuccessMessage(format string, entryCount int, outputName string) string {
	if entryCount == 1 {
		return fmt.Sprintf("Created %s with 1 entry.", outputName)
	}

	return fmt.Sprintf("Created %s with %d entries (%s).", outputName, entryCount, archiveFormatLabel(format))
}

func archiveFormatLabel(format string) string {
	switch format {
	case archiveFormatTarGz:
		return "TAR.GZ"
	case archiveFormat7z:
		return "7z"
	case archiveFormatTar:
		return "TAR"
	default:
		return "ZIP"
	}
}

// formatBytesShort renders a byte count for plan copy without pulling the UI
// formatting helpers into the backend.
func formatBytesShort(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}

	units := []string{"KB", "MB", "GB", "TB"}
	value := float64(bytes)
	for _, suffix := range units {
		value /= unit
		if value < unit {
			if value >= 10 {
				return fmt.Sprintf("%.0f %s", value, suffix)
			}

			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}

	return fmt.Sprintf("%.1f PB", value/unit)
}

// optionRawString reads an option string without trimming it. Passwords may
// legitimately contain leading or trailing spaces, and trimming them would turn
// a correct password into a wrong one.
func optionRawString(options map[string]any, key string) string {
	if options == nil {
		return ""
	}

	value, ok := options[key].(string)
	if !ok {
		return ""
	}

	return value
}
