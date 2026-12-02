package files

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/toolchain"
)

// engineArchiveEntry is one entry parsed from `7z l -slt`.
type engineArchiveEntry struct {
	Name       string
	Size       int64
	PackedSize int64
	IsDir      bool
	Encrypted  bool
	CRC        string
}

// createArchiveWithEngine stages the planned names in a temporary directory and
// lets 7-Zip write the archive. Staging is required because 7-Zip stores the
// paths exactly as it receives them: archiving absolute source paths would leak
// the whole directory hierarchy into the archive.
func listArchiveWithEngine(ctx context.Context, binary toolchain.SevenZipBinary, archivePath, password string) ([]engineArchiveEntry, *ArchiveError) {
	args := []string{"l", "-slt", "-ba"}
	if password != "" {
		args = append(args, "-p"+password)
	}
	args = append(args, archivePath)

	stdout, stderr, exitCode, runErr := sevenZipRun(ctx, binary.Path, args, "")
	if runErr != nil {
		if ctx.Err() != nil {
			return nil, archiveError("CANCELED", ctx.Err().Error(), nil)
		}

		return nil, archiveError(ErrorCodeArchiveEngineFailed, "7-Zip could not be started", map[string]any{"engine": binary.Name})
	}

	combined := stdout + stderr
	if exitCode != 0 {
		switch {
		case engineReportedWrongPassword(combined):
			if password == "" {
				return nil, archiveError(
					ErrorCodeExtractPasswordRequired,
					"the archive is password-protected; enter its password",
					map[string]any{"engine": binary.Name},
				)
			}

			return nil, archiveError(
				ErrorCodeExtractPasswordInvalid,
				"the password is not correct for this archive",
				map[string]any{"engine": binary.Name},
			)
		case strings.Contains(combined, "Enter password"):
			return nil, archiveError(
				ErrorCodeExtractPasswordRequired,
				"the archive headers are encrypted; enter its password",
				map[string]any{"engine": binary.Name},
			)
		default:
			return nil, archiveError(
				ErrorCodeExtractEngineFailed,
				fmt.Sprintf("7-Zip could not list the archive (exit %d)", exitCode),
				map[string]any{"engine": binary.Name, "exitCode": exitCode, "output": tailText(combined, 400)},
			)
		}
	}

	entries := parseSevenZipListing(stdout)
	if len(entries) == 0 {
		// An empty engine archive is valid; only a failed process is an error.
		return []engineArchiveEntry{}, nil
	}

	return entries, nil
}

func parseSevenZipListing(output string) []engineArchiveEntry {
	entries := make([]engineArchiveEntry, 0, 16)
	var current map[string]string

	flush := func() {
		if current == nil {
			return
		}
		name, hasName := current["Path"]
		sizeText, hasSize := current["Size"]
		if !hasName || !hasSize {
			current = nil
			return
		}
		size, err := strconv.ParseInt(strings.TrimSpace(sizeText), 10, 64)
		if err != nil {
			size = 0
		}
		packed, err := strconv.ParseInt(strings.TrimSpace(current["Packed Size"]), 10, 64)
		if err != nil {
			packed = 0
		}
		attributes := current["Attributes"]
		entry := engineArchiveEntry{
			Name:       normalizeArchiveEntryName(name),
			Size:       size,
			PackedSize: packed,
			IsDir:      strings.Contains(attributes, "D") || current["Folder"] == "+",
			Encrypted:  strings.TrimSpace(current["Encrypted"]) == "+",
			CRC:        strings.TrimSpace(current["CRC"]),
		}
		if entry.Name != "" && !entry.IsDir {
			entries = append(entries, entry)
		}
		current = nil
	}

	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		key, value, found := strings.Cut(line, " = ")
		if !found {
			continue
		}
		if key == "Path" {
			flush()
			current = make(map[string]string)
		}
		if current == nil {
			continue
		}
		current[key] = value
	}
	flush()

	return entries
}

func engineReportedWrongPassword(output string) bool {
	lower := strings.ToLower(output)

	return strings.Contains(lower, "wrong password") || strings.Contains(lower, "cannot open encrypted archive")
}

// testArchiveWithEngine runs `7z t` as the integrity mode for engine formats.
func testArchiveWithEngine(ctx context.Context, binary toolchain.SevenZipBinary, archivePath, password string) (int, *ArchiveError) {
	args := []string{"t", "-y"}
	if password != "" {
		args = append(args, "-p"+password)
	}
	args = append(args, archivePath)

	stdout, stderr, exitCode, runErr := sevenZipRun(ctx, binary.Path, args, "")
	if runErr != nil {
		if ctx.Err() != nil {
			return 0, archiveError("CANCELED", ctx.Err().Error(), nil)
		}

		return 0, archiveError(ErrorCodeExtractEngineFailed, "7-Zip could not be started", map[string]any{"engine": binary.Name})
	}

	combined := stdout + stderr
	if exitCode == 0 {
		return 0, nil
	}
	if engineReportedWrongPassword(combined) {
		if password == "" {
			return 0, archiveError(ErrorCodeExtractPasswordRequired, "the archive is password-protected; enter its password", map[string]any{"engine": binary.Name})
		}

		return 0, archiveError(ErrorCodeExtractPasswordInvalid, "the password is not correct for this archive", map[string]any{"engine": binary.Name})
	}

	return exitCode, archiveError(
		ErrorCodeExtractIntegrityFailed,
		fmt.Sprintf("the integrity test failed (exit %d)", exitCode),
		map[string]any{"engine": binary.Name, "exitCode": exitCode, "output": tailText(combined, 400)},
	)
}

// extractArchiveWithEngine extracts into a private temporary directory, then
// relocates every entry through the same guards and duplicate-name policy as the
// native path. That keeps a single extraction contract regardless of format and
// means 7-Zip never writes directly into the user's destination.
func extractArchiveWithEngine(ctx context.Context, binary toolchain.SevenZipBinary, archivePath, destDir, password string, extractSymlinks bool) (extractAudit, *ArchiveError) {
	audit := extractAudit{}
	staging, err := os.MkdirTemp(filepath.Dir(destDir), ".fileforge-extract-*")
	if err != nil {
		return audit, archiveError(ErrorCodeExtractFailed, "the extraction staging folder could not be created", nil)
	}
	defer os.RemoveAll(staging)

	args := []string{"x", "-y"}
	if password != "" {
		args = append(args, "-p"+password)
	}
	args = append(args, "-o"+staging, archivePath)

	stdout, stderr, exitCode, runErr := sevenZipRun(ctx, binary.Path, args, "")
	if runErr != nil {
		if ctx.Err() != nil {
			return audit, archiveError("CANCELED", ctx.Err().Error(), nil)
		}

		return audit, archiveError(ErrorCodeExtractEngineFailed, "7-Zip could not be started", map[string]any{"engine": binary.Name})
	}
	combined := stdout + stderr
	if exitCode != 0 {
		if engineReportedWrongPassword(combined) {
			if password == "" {
				return audit, archiveError(ErrorCodeExtractPasswordRequired, "the archive is password-protected; enter its password", map[string]any{"engine": binary.Name})
			}

			return audit, archiveError(ErrorCodeExtractPasswordInvalid, "the password is not correct for this archive", map[string]any{"engine": binary.Name})
		}

		return audit, archiveError(
			ErrorCodeExtractFailed,
			fmt.Sprintf("7-Zip could not extract the archive (exit %d)", exitCode),
			map[string]any{"engine": binary.Name, "exitCode": exitCode, "output": tailText(combined, 400)},
		)
	}

	audit, relocateErr := relocateExtractedTree(staging, destDir, extractSymlinks, &audit)
	if relocateErr != nil {
		return audit, relocateErr
	}

	return audit, nil
}
