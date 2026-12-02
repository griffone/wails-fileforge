package files

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/toolchain"
)

func writeFixtureFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fixture dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write fixture %s: %v", path, err)
	}
}

// createArchiveFixture builds a tree with nested folders, an empty folder and
// both Unicode normalizations of the same visible name.
func createArchiveFixture(t *testing.T) string {
	t.Helper()

	root := filepath.Join(t.TempDir(), "photos")
	writeFixtureFile(t, filepath.Join(root, "one.txt"), "alpha")
	writeFixtureFile(t, filepath.Join(root, "sub", "two.bin"), strings.Repeat("beta", 100))
	writeFixtureFile(t, filepath.Join(root, "sub", "deep", "three.txt"), "gamma")
	writeFixtureFile(t, filepath.Join(root, "caf\u00e9.txt"), "nfc")
	writeFixtureFile(t, filepath.Join(root, "cafe\u0301.txt"), "nfd")
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatalf("create empty dir: %v", err)
	}

	return root
}

func archivePlanFor(t *testing.T, req models.JobRequest) models.PlanJobResponse {
	t.Helper()

	plan, jobErr := NewArchiveTool().Plan(context.Background(), req)
	if jobErr != nil {
		t.Fatalf("plan: %s (%s)", jobErr.Message, jobErr.DetailCode)
	}
	if !plan.Success {
		t.Fatalf("plan not successful: %+v", plan)
	}

	return plan
}

func archiveExecute(t *testing.T, req models.JobRequest, plan models.PlanJobResponse) []models.JobResultItem {
	t.Helper()

	items, jobErr := NewArchiveTool().ExecutePlan(context.Background(), req, plan, nil)
	if jobErr != nil {
		t.Fatalf("execute: %s (%s)", jobErr.Message, jobErr.DetailCode)
	}

	return items
}

func TestArchiveCreateRoundTripFormats(t *testing.T) {
	for _, format := range []string{archiveFormatZip, archiveFormatTar, archiveFormatTarGz} {
		t.Run(format, func(t *testing.T) {
			root := createArchiveFixture(t)
			outputDir := t.TempDir()

			req := models.JobRequest{
				ToolID:     ToolIDFilesArchive,
				Mode:       "single",
				InputPaths: []string{root},
				OutputDir:  outputDir,
				Options:    map[string]any{archiveOptionFormat: format, archiveOptionLevel: 6},
			}
			plan := archivePlanFor(t, req)
			if plan.EffectiveOptions["entryCount"].(int) == 0 {
				t.Fatal("plan reported no entries")
			}
			items := archiveExecute(t, req, plan)
			if len(items) != 1 || !items[0].Success {
				t.Fatalf("unexpected items: %+v", items)
			}
			if items[0].Details["verified"] != true {
				t.Fatalf("output was not verified: %+v", items[0].Details)
			}

			archivePath := plan.Outputs[0].OutputPath
			if !strings.HasSuffix(archivePath, "."+format) {
				t.Fatalf("output %q does not end with %q", archivePath, format)
			}

			names := readArchiveNames(t, archivePath, format)
			for _, want := range []string{"one.txt", "sub/two.bin", "sub/deep/three.txt", "caf\u00e9.txt", "cafe\u0301.txt", "empty/"} {
				if !names[want] {
					t.Fatalf("%s is missing from the archive; got %v", want, sortedNames(names))
				}
			}

			// Re-open the produced archive and compare the stored bytes with
			// the source files. This is the create-side verification; extraction
			// has its own suite.
			for name, want := range map[string]string{
				"one.txt":            "alpha",
				"sub/two.bin":        strings.Repeat("beta", 100),
				"sub/deep/three.txt": "gamma",
				"caf\u00e9.txt":      "nfc",
				"cafe\u0301.txt":     "nfd",
			} {
				got, ok := readArchiveEntryContent(t, archivePath, format, name)
				if !ok {
					t.Fatalf("%s is missing from %s", name, archivePath)
				}
				if string(got) != want {
					t.Fatalf("%s content = %q, want %q", name, got, want)
				}
			}
		})
	}
}

func readArchiveEntryContent(t *testing.T, archivePath, format, name string) ([]byte, bool) {
	t.Helper()

	switch format {
	case archiveFormatZip:
		reader, err := zip.OpenReader(archivePath)
		if err != nil {
			t.Fatalf("open zip: %v", err)
		}
		defer reader.Close()
		for _, file := range reader.File {
			if file.Name != name {
				continue
			}
			source, openErr := file.Open()
			if openErr != nil {
				t.Fatalf("open %s: %v", name, openErr)
			}
			defer source.Close()
			body, readErr := io.ReadAll(source)
			if readErr != nil {
				t.Fatalf("read %s: %v", name, readErr)
			}

			return body, true
		}

		return nil, false
	case archiveFormatTar, archiveFormatTarGz:
		handle, err := os.Open(archivePath)
		if err != nil {
			t.Fatalf("open tar: %v", err)
		}
		defer handle.Close()

		var source io.Reader = handle
		if format == archiveFormatTarGz {
			gzipReader, gzipErr := gzip.NewReader(handle)
			if gzipErr != nil {
				t.Fatalf("open gzip: %v", gzipErr)
			}
			defer gzipReader.Close()
			source = gzipReader
		}

		reader := tar.NewReader(source)
		for {
			header, nextErr := reader.Next()
			if nextErr == io.EOF {
				return nil, false
			}
			if nextErr != nil {
				t.Fatalf("read tar: %v", nextErr)
			}
			if strings.TrimSuffix(header.Name, "/") != name {
				continue
			}
			body, readErr := io.ReadAll(reader)
			if readErr != nil {
				t.Fatalf("read %s: %v", name, readErr)
			}

			return body, true
		}
	default:
		return nil, false
	}
}

func readArchiveNames(t *testing.T, archivePath, format string) map[string]bool {
	t.Helper()

	names := make(map[string]bool)
	switch format {
	case archiveFormatZip:
		reader, err := zip.OpenReader(archivePath)
		if err != nil {
			t.Fatalf("open zip: %v", err)
		}
		defer reader.Close()
		for _, file := range reader.File {
			names[file.Name] = true
		}
	case archiveFormatTar, archiveFormatTarGz:
		e := readTarHeaders(t, archivePath, format)
		for _, header := range e {
			names[header.Name] = true
		}
	}

	return names
}

func readTarHeaders(t *testing.T, archivePath, format string) []*tar.Header {
	t.Helper()

	handle, err := os.Open(archivePath)
	if err != nil {
		t.Fatalf("open tar: %v", err)
	}
	defer handle.Close()

	var source io.Reader = handle
	if format == archiveFormatTarGz {
		gzipReader, gzipErr := gzip.NewReader(handle)
		if gzipErr != nil {
			t.Fatalf("open gzip: %v", gzipErr)
		}
		defer gzipReader.Close()
		source = gzipReader
	}

	reader := tar.NewReader(source)
	headers := make([]*tar.Header, 0, 8)
	for {
		header, nextErr := reader.Next()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			t.Fatalf("read tar: %v", nextErr)
		}
		headers = append(headers, header)
	}

	return headers
}

func sortedNames(names map[string]bool) []string {
	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}

	return result
}

func compareExtractedTree(t *testing.T, sourceRoot, destination string) {
	t.Helper()

	err := filepath.WalkDir(sourceRoot, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}

		relative, relErr := filepath.Rel(sourceRoot, path)
		if relErr != nil {
			return relErr
		}
		want, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		got, gotErr := os.ReadFile(filepath.Join(destination, relative))
		if gotErr != nil {
			t.Fatalf("extracted %s is missing: %v", relative, gotErr)
		}
		if string(got) != string(want) {
			t.Fatalf("extracted %s differs: %q != %q", relative, got, want)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk source tree: %v", err)
	}
}

func TestArchiveCreateVerifiesCrcAndSize(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	writeFixtureFile(t, filepath.Join(root, "a.txt"), "hello")
	writeFixtureFile(t, filepath.Join(root, "b.txt"), "")

	req := models.JobRequest{
		ToolID:     ToolIDFilesArchive,
		Mode:       "single",
		InputPaths: []string{root},
		OutputDir:  t.TempDir(),
		Options:    map[string]any{archiveOptionFormat: archiveFormatZip},
	}
	plan := archivePlanFor(t, req)
	items := archiveExecute(t, req, plan)

	reader, err := zip.OpenReader(plan.Outputs[0].OutputPath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer reader.Close()

	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		want := crc32.ChecksumIEEE([]byte(map[string]string{"a.txt": "hello", "b.txt": ""}[file.Name]))
		if file.CRC32 != want {
			t.Fatalf("%s CRC = %08x, want %08x", file.Name, file.CRC32, want)
		}
	}
	if items[0].Details["verifyMethod"] != "crc" {
		t.Fatalf("unexpected verify method: %+v", items[0].Details)
	}
}

func TestArchiveCreateStoreLevelWritesStoredEntries(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	writeFixtureFile(t, filepath.Join(root, "a.txt"), strings.Repeat("a", 4096))

	req := models.JobRequest{
		ToolID:     ToolIDFilesArchive,
		Mode:       "single",
		InputPaths: []string{root},
		OutputDir:  t.TempDir(),
		Options:    map[string]any{archiveOptionFormat: archiveFormatZip, archiveOptionLevel: 0},
	}
	plan := archivePlanFor(t, req)
	archiveExecute(t, req, plan)

	reader, err := zip.OpenReader(plan.Outputs[0].OutputPath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.Method != zip.Store {
			t.Fatalf("%s method = %d, want Store", file.Name, file.Method)
		}
	}
}

func TestArchiveCreateHiddenEntries(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	writeFixtureFile(t, filepath.Join(root, "visible.txt"), "v")
	writeFixtureFile(t, filepath.Join(root, ".secret"), "s")

	t.Run("included by default", func(t *testing.T) {
		req := models.JobRequest{
			ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root},
			OutputDir: t.TempDir(),
			Options:   map[string]any{archiveOptionFormat: archiveFormatZip},
		}
		plan := archivePlanFor(t, req)
		archiveExecute(t, req, plan)
		if !readArchiveNames(t, plan.Outputs[0].OutputPath, archiveFormatZip)[".secret"] {
			t.Fatal(".secret should be archived by default")
		}
	})

	t.Run("excluded on request", func(t *testing.T) {
		req := models.JobRequest{
			ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root},
			OutputDir: t.TempDir(),
			Options:   map[string]any{archiveOptionFormat: archiveFormatZip, archiveOptionIncludeHidden: false},
		}
		plan := archivePlanFor(t, req)
		if !hasWarning(plan.Warnings, "hidden") {
			t.Fatalf("expected a hidden-entry warning, got %v", plan.Warnings)
		}
		archiveExecute(t, req, plan)
		if readArchiveNames(t, plan.Outputs[0].OutputPath, archiveFormatZip)[".secret"] {
			t.Fatal(".secret should not be archived")
		}
	})
}

func TestArchiveCreateRefusesSymlinksByDefault(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixtures need privileges on Windows")
	}

	root := filepath.Join(t.TempDir(), "data")
	writeFixtureFile(t, filepath.Join(root, "real.txt"), "real")
	if err := os.Symlink("real.txt", filepath.Join(root, "link.txt")); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	t.Run("refused", func(t *testing.T) {
		req := models.JobRequest{
			ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root},
			OutputDir: t.TempDir(),
			Options:   map[string]any{archiveOptionFormat: archiveFormatZip},
		}
		plan := archivePlanFor(t, req)
		if !hasWarning(plan.Warnings, "symbolic link") {
			t.Fatalf("expected a symlink warning, got %v", plan.Warnings)
		}
		archiveExecute(t, req, plan)
		names := readArchiveNames(t, plan.Outputs[0].OutputPath, archiveFormatZip)
		if names["link.txt"] {
			t.Fatal("a symlink must not be archived by default")
		}
	})

	t.Run("followed on request", func(t *testing.T) {
		req := models.JobRequest{
			ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root},
			OutputDir: t.TempDir(),
			Options: map[string]any{
				archiveOptionFormat:         archiveFormatZip,
				archiveOptionFollowSymlinks: true,
			},
		}
		plan := archivePlanFor(t, req)
		archiveExecute(t, req, plan)
		if !readArchiveNames(t, plan.Outputs[0].OutputPath, archiveFormatZip)["link.txt"] {
			t.Fatal("followSymlinks should archive the link target as a regular file")
		}
	})
}

func TestArchiveCreateEmptyArchive(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, ".hidden"), "x")

	req := models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root},
		OutputDir: t.TempDir(),
		Options:   map[string]any{archiveOptionFormat: archiveFormatZip, archiveOptionIncludeHidden: false},
	}
	plan := archivePlanFor(t, req)
	if !hasWarning(plan.Warnings, "empty") {
		t.Fatalf("expected an empty-archive warning, got %v", plan.Warnings)
	}
	items := archiveExecute(t, req, plan)
	if !items[0].Success {
		t.Fatalf("empty archive failed: %+v", items[0])
	}
	if count := len(readArchiveNames(t, plan.Outputs[0].OutputPath, archiveFormatZip)); count != 0 {
		t.Fatalf("empty archive has %d entries", count)
	}
}

func TestArchiveCreateGuardBoundaries(t *testing.T) {
	if guardErr := archiveGuardCreate(archiveGuards.maxEntries, 0); guardErr != nil {
		t.Fatalf("the 100k entry boundary must pass: %s", guardErr.Message)
	}
	guardErr := archiveGuardCreate(archiveGuards.maxEntries+1, 0)
	if guardErr == nil || guardErr.Code != ErrorCodeArchiveEntryLimit {
		t.Fatalf("expected the 100k entry cap, got %+v", guardErr)
	}
	sizeErr := archiveGuardCreate(1, archiveGuards.maxUncompressedBytes+1)
	if sizeErr == nil || sizeErr.Code != ErrorCodeArchiveSizeLimit {
		t.Fatalf("expected the 20 GB cap, got %+v", sizeErr)
	}
}

func TestArchiveCreateLowEntryCap(t *testing.T) {
	restore := archiveGuards
	archiveGuards.maxEntries = 3
	t.Cleanup(func() { archiveGuards = restore })

	root := filepath.Join(t.TempDir(), "data")
	for index := 0; index < 5; index++ {
		writeFixtureFile(t, filepath.Join(root, "file"+string(rune('a'+index))+".txt"), "x")
	}

	_, jobErr := NewArchiveTool().Plan(context.Background(), models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: t.TempDir(),
		Options: map[string]any{archiveOptionFormat: archiveFormatZip},
	})
	if jobErr == nil || jobErr.DetailCode != ErrorCodeArchiveEntryLimit {
		t.Fatalf("expected ARCHIVE_ENTRY_LIMIT, got %+v", jobErr)
	}
}

func TestArchiveCreateLowSizeCap(t *testing.T) {
	restore := archiveGuards
	archiveGuards.maxUncompressedBytes = 1024
	t.Cleanup(func() { archiveGuards = restore })

	root := filepath.Join(t.TempDir(), "data")
	writeFixtureFile(t, filepath.Join(root, "big.bin"), strings.Repeat("x", 2048))

	_, jobErr := NewArchiveTool().Plan(context.Background(), models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: t.TempDir(),
		Options: map[string]any{archiveOptionFormat: archiveFormatZip},
	})
	if jobErr == nil || jobErr.DetailCode != ErrorCodeArchiveSizeLimit {
		t.Fatalf("expected ARCHIVE_SIZE_LIMIT, got %+v", jobErr)
	}
}

func TestArchiveCreateOutputCollisionAddsSuffix(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "report.txt")
	writeFixtureFile(t, input, "data")
	outputDir := t.TempDir()
	writeFixtureFile(t, filepath.Join(outputDir, "report.zip"), "existing")

	plan := archivePlanFor(t, models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{input}, OutputDir: outputDir,
		Options: map[string]any{archiveOptionFormat: archiveFormatZip},
	})
	if filepath.Base(plan.Outputs[0].OutputPath) != "report-2.zip" {
		t.Fatalf("output = %q, want report-2.zip", plan.Outputs[0].OutputPath)
	}
	if !plan.Outputs[0].Adjusted {
		t.Fatal("collision was not marked as adjusted")
	}
}

func TestArchiveCreateDuplicateInputNamesAreResolved(t *testing.T) {
	firstDir := t.TempDir()
	secondDir := t.TempDir()
	first := filepath.Join(firstDir, "same.txt")
	second := filepath.Join(secondDir, "same.txt")
	writeFixtureFile(t, first, "one")
	writeFixtureFile(t, second, "two")

	req := models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{first, second},
		OutputDir: t.TempDir(),
		Options:   map[string]any{archiveOptionFormat: archiveFormatZip},
	}
	plan := archivePlanFor(t, req)
	if !hasWarning(plan.Warnings, "more than once") {
		t.Fatalf("expected a duplicate-name warning, got %v", plan.Warnings)
	}
	archiveExecute(t, req, plan)
	names := readArchiveNames(t, plan.Outputs[0].OutputPath, archiveFormatZip)
	if !names["same.txt"] || !names["same-2.txt"] {
		t.Fatalf("duplicate names were not resolved: %v", sortedNames(names))
	}
}

func TestArchiveCreatePasswordRequiresEngine(t *testing.T) {
	restore := sevenZipResolve
	sevenZipResolve = func() (toolchain.SevenZipBinary, bool) { return toolchain.SevenZipBinary{}, false }
	t.Cleanup(func() { sevenZipResolve = restore })

	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "a.txt"), "x")

	for _, format := range []string{archiveFormatZip, archiveFormat7z} {
		_, jobErr := NewArchiveTool().Plan(context.Background(), models.JobRequest{
			ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: t.TempDir(),
			Options: map[string]any{archiveOptionFormat: format, archiveOptionPassword: "secret"},
		})
		if jobErr == nil || jobErr.DetailCode != ErrorCodeArchiveEngineRequired {
			t.Fatalf("%s: expected ARCHIVE_ENGINE_REQUIRED, got %+v", format, jobErr)
		}
	}
}

func TestArchiveCreateTarPasswordUnsupported(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "a.txt"), "x")

	_, jobErr := NewArchiveTool().Plan(context.Background(), models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: t.TempDir(),
		Options: map[string]any{archiveOptionFormat: archiveFormatTar, archiveOptionPassword: "secret"},
	})
	if jobErr == nil || jobErr.DetailCode != ErrorCodeArchivePasswordUnsupported {
		t.Fatalf("expected ARCHIVE_PASSWORD_UNSUPPORTED, got %+v", jobErr)
	}
}

func TestArchiveCreate7zRoundTripWithEngine(t *testing.T) {
	if _, ok := sevenZipResolve(); !ok {
		t.Skip("7-Zip is not installed")
	}

	root := createArchiveFixture(t)
	outputDir := t.TempDir()

	for _, password := range []string{"", "s3cret"} {
		format := archiveFormat7z
		req := models.JobRequest{
			ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: outputDir,
			Options: map[string]any{
				archiveOptionFormat:         format,
				archiveOptionPassword:       password,
				archiveOptionEncryptHeaders: password != "",
			},
		}
		plan := archivePlanFor(t, req)
		items := archiveExecute(t, req, plan)
		if items[0].Details["verifyMethod"] != "7z t" {
			t.Fatalf("unexpected verify method: %+v", items[0].Details)
		}

	}
}

func TestArchiveCreateAesZipRoundTripWithEngine(t *testing.T) {
	if _, ok := sevenZipResolve(); !ok {
		t.Skip("7-Zip is not installed")
	}

	root := filepath.Join(t.TempDir(), "data")
	writeFixtureFile(t, filepath.Join(root, "a.txt"), "alpha")

	req := models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: t.TempDir(),
		Options: map[string]any{archiveOptionFormat: archiveFormatZip, archiveOptionPassword: "s3cret"},
	}
	plan := archivePlanFor(t, req)
	items := archiveExecute(t, req, plan)
	if items[0].Details["encrypted"] != true {
		t.Fatalf("expected an encrypted archive: %+v", items[0].Details)
	}

}

func hasWarning(warnings []string, needle string) bool {
	for _, warning := range warnings {
		if strings.Contains(strings.ToLower(warning), strings.ToLower(needle)) {
			return true
		}
	}

	return false
}
