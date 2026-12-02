package files

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/toolchain"
)

type zipFixture struct {
	Name string
	Body string
	Mode os.FileMode
}

func writeZipFixture(t *testing.T, path string, entries []zipFixture) {
	t.Helper()

	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	writer := zip.NewWriter(file)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.Name, Method: zip.Store}
		if entry.Mode != 0 {
			header.SetMode(entry.Mode)
		}
		part, createErr := writer.CreateHeader(header)
		if createErr != nil {
			t.Fatalf("create zip entry %s: %v", entry.Name, createErr)
		}
		if _, writeErr := part.Write([]byte(entry.Body)); writeErr != nil {
			t.Fatalf("write zip entry %s: %v", entry.Name, writeErr)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
}

type tarFixture struct {
	Name     string
	Body     string
	Typeflag byte
	Linkname string
}

func writeTarFixture(t *testing.T, path, format string, entries []tarFixture) {
	t.Helper()

	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create tar: %v", err)
	}
	defer file.Close()

	var sink io.Writer = file
	var gzipWriter *gzip.Writer
	if format == archiveFormatTarGz {
		gzipWriter = gzip.NewWriter(file)
		sink = gzipWriter
	}
	writer := tar.NewWriter(sink)

	for _, entry := range entries {
		typeflag := entry.Typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		header := &tar.Header{
			Name:     entry.Name,
			Mode:     0o644,
			Size:     int64(len(entry.Body)),
			Typeflag: typeflag,
			Linkname: entry.Linkname,
		}
		if typeflag != tar.TypeReg {
			header.Size = 0
		}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatalf("write tar header %s: %v", entry.Name, err)
		}
		if typeflag == tar.TypeReg {
			if _, err := writer.Write([]byte(entry.Body)); err != nil {
				t.Fatalf("write tar body %s: %v", entry.Name, err)
			}
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if gzipWriter != nil {
		if err := gzipWriter.Close(); err != nil {
			t.Fatalf("close gzip: %v", err)
		}
	}
}

func corruptZipEntry(t *testing.T, archivePath, entryName string) {
	t.Helper()

	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	offset := int64(-1)
	for _, file := range reader.File {
		if file.Name == entryName {
			dataOffset, dataErr := file.DataOffset()
			if dataErr != nil {
				t.Fatalf("data offset for %s: %v", entryName, dataErr)
			}
			offset = dataOffset
		}
	}
	reader.Close()
	if offset < 0 {
		t.Fatalf("entry %s not found", entryName)
	}

	file, err := os.OpenFile(archivePath, os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("open zip for corruption: %v", err)
	}
	defer file.Close()

	original := make([]byte, 1)
	if _, err := file.ReadAt(original, offset); err != nil {
		t.Fatalf("read zip byte: %v", err)
	}
	original[0] ^= 0xFF
	if _, err := file.WriteAt(original, offset); err != nil {
		t.Fatalf("write zip byte: %v", err)
	}
}

func extractPlanFor(t *testing.T, req models.JobRequest) models.PlanJobResponse {
	t.Helper()

	plan, jobErr := NewExtractTool().Plan(context.Background(), req)
	if jobErr != nil {
		t.Fatalf("extract plan: %s (%s)", jobErr.Message, jobErr.DetailCode)
	}
	if !plan.Success {
		t.Fatalf("extract plan not successful: %+v", plan)
	}

	return plan
}

func extractExecute(t *testing.T, req models.JobRequest, plan models.PlanJobResponse) []models.JobResultItem {
	t.Helper()

	items, jobErr := NewExtractTool().ExecutePlan(context.Background(), req, plan, nil)
	if jobErr != nil {
		t.Fatalf("extract execute: %s (%s)", jobErr.Message, jobErr.DetailCode)
	}

	return items
}

func newExtractJob(archivePath, outputDir string, options map[string]any) models.JobRequest {
	if options == nil {
		options = map[string]any{}
	}

	return models.JobRequest{
		ToolID:     ToolIDFilesExtract,
		Mode:       "single",
		InputPaths: []string{archivePath},
		OutputDir:  outputDir,
		Options:    options,
	}
}

// TestArchiveExtractZipSlipRejected crafts archives with hostile names and
// proves the plan refuses them before any byte is written.
func TestArchiveExtractZipSlipRejected(t *testing.T) {
	hostileNames := []string{
		"../evil.txt",
		"/absolute.txt",
		"C:\\evil.txt",
		"..\\evil.txt",
		"dir/../../evil.txt",
		"a.txt:stream",
		"./../../evil.txt",
	}

	for _, name := range hostileNames {
		t.Run(name, func(t *testing.T) {
			workDir := t.TempDir()
			archivePath := filepath.Join(workDir, "hostile.zip")
			writeZipFixture(t, archivePath, []zipFixture{{Name: name, Body: "owned"}})

			outputDir := t.TempDir()
			_, jobErr := NewExtractTool().Plan(context.Background(), newExtractJob(archivePath, outputDir, nil))
			if jobErr == nil || jobErr.DetailCode != ErrorCodeExtractPathEscape {
				t.Fatalf("expected EXTRACT_PATH_ESCAPE for %q, got %+v", name, jobErr)
			}

			for _, candidate := range []string{
				filepath.Join(workDir, "evil.txt"),
				filepath.Join(filepath.Dir(workDir), "evil.txt"),
				filepath.Join(outputDir, "evil.txt"),
			} {
				if _, statErr := os.Stat(candidate); statErr == nil {
					t.Fatalf("hostile entry wrote %s", candidate)
				}
			}
		})
	}
}

func TestArchiveExtractTarSlipRejected(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "hostile.tar")
	writeTarFixture(t, archivePath, archiveFormatTar, []tarFixture{{Name: "../evil.txt", Body: "owned"}})

	_, jobErr := NewExtractTool().Plan(context.Background(), newExtractJob(archivePath, t.TempDir(), nil))
	if jobErr == nil || jobErr.DetailCode != ErrorCodeExtractPathEscape {
		t.Fatalf("expected EXTRACT_PATH_ESCAPE, got %+v", jobErr)
	}
}

func TestArchiveExtractRoundTrip(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "bundle.zip")
	writeZipFixture(t, archivePath, []zipFixture{
		{Name: "one.txt", Body: "alpha"},
		{Name: "sub/two.txt", Body: "beta"},
		{Name: "caf\u00e9.txt", Body: "nfc"},
		{Name: "cafe\u0301.txt", Body: "nfd"},
	})

	outputDir := t.TempDir()
	req := newExtractJob(archivePath, outputDir, nil)
	plan := extractPlanFor(t, req)
	items := extractExecute(t, req, plan)

	if !items[0].Success {
		t.Fatalf("extract failed: %+v", items[0])
	}
	if items[0].Details["files"] != 4 {
		t.Fatalf("files = %v, want 4", items[0].Details["files"])
	}
	destination := plan.Outputs[0].OutputPath
	for name, want := range map[string]string{
		"one.txt":        "alpha",
		"sub/two.txt":    "beta",
		"caf\u00e9.txt":  "nfc",
		"cafe\u0301.txt": "nfd",
	} {
		got, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("%s was not extracted: %v", name, err)
		}
		if string(got) != want {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestArchiveExtractDuplicateNamesResolvedDeterministically(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "dupes.zip")
	writeZipFixture(t, archivePath, []zipFixture{
		{Name: "a.txt", Body: "first"},
		{Name: "a.txt", Body: "second"},
	})

	outputDir := t.TempDir()
	req := newExtractJob(archivePath, outputDir, nil)
	plan := extractPlanFor(t, req)
	if !hasWarning(plan.Warnings, "more than once") {
		t.Fatalf("expected a duplicate warning, got %v", plan.Warnings)
	}
	extractExecute(t, req, plan)

	destination := plan.Outputs[0].OutputPath
	first, firstErr := os.ReadFile(filepath.Join(destination, "a.txt"))
	second, secondErr := os.ReadFile(filepath.Join(destination, "a-2.txt"))
	if firstErr != nil || secondErr != nil {
		t.Fatalf("duplicate names were not resolved: %v %v", firstErr, secondErr)
	}
	if string(first) != "first" || string(second) != "second" {
		t.Fatalf("contents swapped: %q %q", first, second)
	}
}

func TestArchiveExtractNeverOverwritesExistingFiles(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "bundle.zip")
	writeZipFixture(t, archivePath, []zipFixture{{Name: "a.txt", Body: "from-archive"}})

	outputDir := t.TempDir()
	req := newExtractJob(archivePath, outputDir, nil)
	plan := extractPlanFor(t, req)
	extractExecute(t, req, plan)

	destination := plan.Outputs[0].OutputPath
	existing := filepath.Join(destination, "a.txt")
	if err := os.WriteFile(existing, []byte("keep-me"), 0o644); err != nil {
		t.Fatalf("write existing file: %v", err)
	}

	items := extractExecute(t, req, plan)
	if !items[0].Success {
		t.Fatalf("second extraction failed: %+v", items[0])
	}
	got, err := os.ReadFile(existing)
	if err != nil {
		t.Fatalf("read existing file: %v", err)
	}
	if string(got) != "keep-me" {
		t.Fatalf("existing file was overwritten: %q", got)
	}
	if items[0].Details["skippedEntries"] != 1 {
		t.Fatalf("skipped = %v, want 1", items[0].Details["skippedEntries"])
	}
}

func TestArchiveExtractEmptyArchive(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "empty.zip")
	writeZipFixture(t, archivePath, nil)

	req := newExtractJob(archivePath, t.TempDir(), nil)
	plan := extractPlanFor(t, req)
	if !hasWarning(plan.Warnings, "no extractable entries") {
		t.Fatalf("expected an empty-archive warning, got %v", plan.Warnings)
	}
	items := extractExecute(t, req, plan)
	if !items[0].Success {
		t.Fatalf("empty extraction failed: %+v", items[0])
	}
	if info, err := os.Stat(plan.Outputs[0].OutputPath); err != nil || !info.IsDir() {
		t.Fatalf("destination folder was not created: %v", err)
	}
}

func TestArchiveExtractSymlinkPolicy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixtures need privileges on Windows")
	}

	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "links.tar")
	writeTarFixture(t, archivePath, archiveFormatTar, []tarFixture{
		{Name: "real.txt", Body: "real"},
		{Name: "link.txt", Typeflag: tar.TypeSymlink, Linkname: "real.txt"},
	})

	t.Run("refused by default", func(t *testing.T) {
		req := newExtractJob(archivePath, t.TempDir(), nil)
		plan := extractPlanFor(t, req)
		if !hasWarning(plan.Warnings, "symbolic link") {
			t.Fatalf("expected a symlink warning, got %v", plan.Warnings)
		}
		items := extractExecute(t, req, plan)
		if !items[0].Success {
			t.Fatalf("extract failed: %+v", items[0])
		}
		if _, err := os.Lstat(filepath.Join(plan.Outputs[0].OutputPath, "link.txt")); err == nil {
			t.Fatal("a symlink must not be created by default")
		}
	})

	t.Run("created on request", func(t *testing.T) {
		req := newExtractJob(archivePath, t.TempDir(), map[string]any{extractOptionExtractSymlinks: true})
		plan := extractPlanFor(t, req)
		items := extractExecute(t, req, plan)
		if !items[0].Success {
			t.Fatalf("extract failed: %+v", items[0])
		}
		target, err := os.Readlink(filepath.Join(plan.Outputs[0].OutputPath, "link.txt"))
		if err != nil {
			t.Fatalf("symlink was not created: %v", err)
		}
		if target != "real.txt" {
			t.Fatalf("symlink target = %q, want real.txt", target)
		}
	})

	t.Run("absolute target refused", func(t *testing.T) {
		absolutePath := filepath.Join(workDir, "absolute-link.tar")
		writeTarFixture(t, absolutePath, archiveFormatTar, []tarFixture{
			{Name: "outside.txt", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
		})
		req := newExtractJob(absolutePath, t.TempDir(), map[string]any{extractOptionExtractSymlinks: true})
		plan := extractPlanFor(t, req)
		if !hasWarning(plan.Warnings, "absolute target") {
			t.Fatalf("expected an absolute-target warning, got %v", plan.Warnings)
		}
		extractExecute(t, req, plan)
	})
}

func TestArchiveExtractTestMode(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "bundle.zip")
	writeZipFixture(t, archivePath, []zipFixture{
		{Name: "a.txt", Body: "alpha"},
		{Name: "b.txt", Body: "beta"},
	})

	req := newExtractJob(archivePath, t.TempDir(), map[string]any{extractOptionMode: extractModeTest})
	plan := extractPlanFor(t, req)
	if plan.Outputs[0].OutputPath != "" {
		t.Fatalf("test mode planned an output: %q", plan.Outputs[0].OutputPath)
	}
	items := extractExecute(t, req, plan)
	if !items[0].Success || items[0].Details["verified"] != true {
		t.Fatalf("integrity test failed: %+v", items[0])
	}
	if items[0].Details["entries"] != 2 {
		t.Fatalf("checked entries = %v, want 2", items[0].Details["entries"])
	}
}

func TestArchiveExtractTestModeDetectsCorruption(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "corrupt.zip")
	writeZipFixture(t, archivePath, []zipFixture{{Name: "a.txt", Body: "alpha"}})
	corruptZipEntry(t, archivePath, "a.txt")

	req := newExtractJob(archivePath, t.TempDir(), map[string]any{extractOptionMode: extractModeTest})
	plan := extractPlanFor(t, req)
	items, jobErr := NewExtractTool().ExecutePlan(context.Background(), req, plan, nil)
	if jobErr == nil || jobErr.DetailCode != ErrorCodeExtractIntegrityFailed {
		t.Fatalf("expected EXTRACT_INTEGRITY_FAILED, got %+v", jobErr)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("corrupt archive reported success: %+v", items)
	}
}

func TestArchiveExtractPartialFailureReportsWrittenFiles(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "partial.zip")
	writeZipFixture(t, archivePath, []zipFixture{
		{Name: "a.txt", Body: "alpha"},
		{Name: "b.txt", Body: "beta"},
	})
	corruptZipEntry(t, archivePath, "b.txt")

	req := newExtractJob(archivePath, t.TempDir(), nil)
	plan := extractPlanFor(t, req)
	items, jobErr := NewExtractTool().ExecutePlan(context.Background(), req, plan, nil)
	if jobErr == nil || jobErr.DetailCode != ErrorCodeExtractEntryFailed {
		t.Fatalf("expected EXTRACT_ENTRY_FAILED, got %+v", jobErr)
	}
	if items[0].Success {
		t.Fatal("partial failure must not be reported as success")
	}
	if items[0].Details["files"] != 1 {
		t.Fatalf("files = %v, want 1", items[0].Details["files"])
	}
	destination := plan.Outputs[0].OutputPath
	if _, err := os.Stat(filepath.Join(destination, "a.txt")); err != nil {
		t.Fatalf("the good entry was not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destination, "b.txt")); err == nil {
		t.Fatal("the corrupt entry left a file behind")
	}
}

func TestArchiveExtractGuardBoundaries(t *testing.T) {
	entries := make([]extractEntry, archiveGuards.maxEntries+1)
	for index := range entries {
		entries[index] = extractEntry{Name: "e"}
	}
	if _, jobErr := extractGuards(entries, 0); jobErr == nil || jobErr.Code != ErrorCodeExtractEntryLimit {
		t.Fatalf("expected the entry cap at 100,001 entries, got %+v", jobErr)
	}

	sizeEntries := []extractEntry{{Name: "big", Size: archiveGuards.maxUncompressedBytes + 1}}
	if _, jobErr := extractGuards(sizeEntries, 0); jobErr == nil || jobErr.Code != ErrorCodeExtractSizeLimit {
		t.Fatalf("expected the 20 GB cap, got %+v", jobErr)
	}
}

func TestArchiveExtractLowCaps(t *testing.T) {
	t.Run("entry cap", func(t *testing.T) {
		restore := archiveGuards
		archiveGuards.maxEntries = 2
		t.Cleanup(func() { archiveGuards = restore })

		archivePath := filepath.Join(t.TempDir(), "three.zip")
		writeZipFixture(t, archivePath, []zipFixture{
			{Name: "a.txt", Body: "a"}, {Name: "b.txt", Body: "b"}, {Name: "c.txt", Body: "c"},
		})
		if _, jobErr := NewExtractTool().Plan(context.Background(), newExtractJob(archivePath, t.TempDir(), nil)); jobErr == nil || jobErr.DetailCode != ErrorCodeExtractEntryLimit {
			t.Fatalf("expected EXTRACT_ENTRY_LIMIT, got %+v", jobErr)
		}
	})

	t.Run("size cap", func(t *testing.T) {
		restore := archiveGuards
		archiveGuards.maxUncompressedBytes = 1024
		t.Cleanup(func() { archiveGuards = restore })

		archivePath := filepath.Join(t.TempDir(), "big.zip")
		writeZipFixture(t, archivePath, []zipFixture{{Name: "big.bin", Body: strings.Repeat("x", 2048)}})
		if _, jobErr := NewExtractTool().Plan(context.Background(), newExtractJob(archivePath, t.TempDir(), nil)); jobErr == nil || jobErr.DetailCode != ErrorCodeExtractSizeLimit {
			t.Fatalf("expected EXTRACT_SIZE_LIMIT, got %+v", jobErr)
		}
	})

	t.Run("ratio cap", func(t *testing.T) {
		archivePath := filepath.Join(t.TempDir(), "bomb.zip")
		file, err := os.Create(archivePath)
		if err != nil {
			t.Fatalf("create bomb: %v", err)
		}
		writer := zip.NewWriter(file)
		part, createErr := writer.CreateHeader(&zip.FileHeader{Name: "zeros.bin", Method: zip.Deflate})
		if createErr != nil {
			t.Fatalf("create bomb entry: %v", createErr)
		}
		if _, writeErr := part.Write(make([]byte, 1<<20)); writeErr != nil {
			t.Fatalf("write bomb: %v", writeErr)
		}
		_ = writer.Close()
		_ = file.Close()

		_, jobErr := NewExtractTool().Plan(context.Background(), newExtractJob(archivePath, t.TempDir(), nil))
		if jobErr == nil || jobErr.DetailCode != ErrorCodeExtractRatioLimit {
			t.Fatalf("expected EXTRACT_RATIO_LIMIT, got %+v", jobErr)
		}
	})
}

func TestArchiveExtractEngineAbsentIsTypedDependencyError(t *testing.T) {
	restore := sevenZipResolve
	sevenZipResolve = func() (toolchain.SevenZipBinary, bool) { return toolchain.SevenZipBinary{}, false }
	t.Cleanup(func() { sevenZipResolve = restore })

	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "legacy.7z")
	if err := os.WriteFile(archivePath, []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C, 0, 0}, 0o644); err != nil {
		t.Fatalf("write 7z fixture: %v", err)
	}

	_, jobErr := NewExtractTool().Plan(context.Background(), newExtractJob(archivePath, t.TempDir(), nil))
	if jobErr == nil || jobErr.DetailCode != ErrorCodeExtractEngineRequired {
		t.Fatalf("expected EXTRACT_ENGINE_REQUIRED, got %+v", jobErr)
	}
}

func TestArchiveExtractEncryptedZipNeedsEngine(t *testing.T) {
	if _, ok := sevenZipResolve(); !ok {
		t.Skip("7-Zip is not installed")
	}

	root := filepath.Join(t.TempDir(), "data")
	writeFixtureFile(t, filepath.Join(root, "a.txt"), "alpha")

	createReq := models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: t.TempDir(),
		Options: map[string]any{archiveOptionFormat: archiveFormatZip, archiveOptionPassword: "s3cret"},
	}
	createPlan := archivePlanFor(t, createReq)
	archiveExecute(t, createReq, createPlan)

	restore := sevenZipResolve
	sevenZipResolve = func() (toolchain.SevenZipBinary, bool) { return toolchain.SevenZipBinary{}, false }
	t.Cleanup(func() { sevenZipResolve = restore })

	_, jobErr := NewExtractTool().Plan(context.Background(), newExtractJob(createPlan.Outputs[0].OutputPath, t.TempDir(), map[string]any{extractOptionPassword: "s3cret"}))
	if jobErr == nil || jobErr.DetailCode != ErrorCodeExtractEngineRequired {
		t.Fatalf("expected EXTRACT_ENGINE_REQUIRED, got %+v", jobErr)
	}
}

func TestArchiveExtract7zTestModeWithEngine(t *testing.T) {
	if _, ok := sevenZipResolve(); !ok {
		t.Skip("7-Zip is not installed")
	}

	root := filepath.Join(t.TempDir(), "data")
	writeFixtureFile(t, filepath.Join(root, "a.txt"), "alpha")
	createReq := models.JobRequest{
		ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: t.TempDir(),
		Options: map[string]any{archiveOptionFormat: archiveFormat7z},
	}
	createPlan := archivePlanFor(t, createReq)
	archiveExecute(t, createReq, createPlan)

	req := newExtractJob(createPlan.Outputs[0].OutputPath, t.TempDir(), map[string]any{extractOptionMode: extractModeTest})
	plan := extractPlanFor(t, req)
	items := extractExecute(t, req, plan)
	if !items[0].Success || items[0].Details["engineTested"] != true {
		t.Fatalf("7z test mode failed: %+v", items[0])
	}
}

func TestArchiveExtractSplitVolumesWithEngine(t *testing.T) {
	if _, ok := sevenZipResolve(); !ok {
		t.Skip("7-Zip is not installed")
	}
	if _, err := exec.LookPath("7z"); err != nil {
		t.Skip("the 7z CLI used to build the split fixture is not installed")
	}

	workDir := t.TempDir()
	sourceDir := filepath.Join(workDir, "source")
	writeFixtureFile(t, filepath.Join(sourceDir, "payload.bin"), strings.Repeat("split-volume-", 200))
	base := filepath.Join(workDir, "split.7z")

	command := exec.Command("7z", "a", "-t7z", "-v1k", base, "payload.bin")
	command.Dir = sourceDir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build split fixture: %v (%s)", err, output)
	}

	firstVolume := base + ".001"
	if _, err := os.Stat(firstVolume); err != nil {
		t.Fatalf("split fixture has no .001 volume: %v", err)
	}

	req := newExtractJob(firstVolume, t.TempDir(), nil)
	plan := extractPlanFor(t, req)
	items := extractExecute(t, req, plan)
	if !items[0].Success {
		t.Fatalf("split extraction failed: %+v", items[0])
	}
	got, err := os.ReadFile(filepath.Join(plan.Outputs[0].OutputPath, "payload.bin"))
	if err != nil {
		t.Fatalf("split payload missing: %v", err)
	}
	if len(got) != len(strings.Repeat("split-volume-", 200)) {
		t.Fatalf("split payload size = %d", len(got))
	}
}

func TestArchiveExtractNothingOutsideDestination(t *testing.T) {
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, "bundle.zip")
	writeZipFixture(t, archivePath, []zipFixture{
		{Name: "one.txt", Body: "alpha"},
		{Name: "sub/two.txt", Body: "beta"},
	})

	outputDir := t.TempDir()
	req := newExtractJob(archivePath, outputDir, nil)
	plan := extractPlanFor(t, req)
	extractExecute(t, req, plan)

	destination := plan.Outputs[0].OutputPath
	entries, err := os.ReadDir(outputDir)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(destination) {
		t.Fatalf("unexpected entries next to the destination: %v", entries)
	}

	parentEntries, err := os.ReadDir(filepath.Dir(workDir))
	if err != nil {
		t.Fatalf("read parent dir: %v", err)
	}
	for _, entry := range parentEntries {
		if entry.Name() == "one.txt" || entry.Name() == "sub" {
			t.Fatalf("extraction leaked %s outside the destination", entry.Name())
		}
	}
}

func TestArchiveExtractWrongPasswordIsTyped(t *testing.T) {
	if _, ok := sevenZipResolve(); !ok {
		t.Skip("7-Zip is not installed")
	}
	if _, err := exec.LookPath("7z"); err != nil {
		t.Skip("the 7z CLI is not installed")
	}

	workDir := t.TempDir()
	sourcePath := filepath.Join(workDir, "secret.txt")
	writeFixtureFile(t, sourcePath, "classified")
	archivePath := filepath.Join(workDir, "secret.7z")

	command := exec.Command("7z", "a", "-t7z", "-pcorrect-horse", archivePath, "secret.txt")
	command.Dir = workDir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build encrypted fixture: %v (%s)", err, output)
	}

	_, jobErr := NewExtractTool().Plan(context.Background(), newExtractJob(archivePath, t.TempDir(), map[string]any{extractOptionPassword: "wrong"}))
	if jobErr == nil || jobErr.DetailCode != ErrorCodeExtractPasswordInvalid {
		t.Fatalf("expected EXTRACT_PASSWORD_INVALID, got %+v", jobErr)
	}
	if jobErr != nil && strings.Contains(jobErr.Message, "wrong") {
		// The message may say the password is not correct; it must never echo it.
		if strings.Contains(jobErr.Message, "wrong\"") {
			t.Fatalf("the message echoed the password: %q", jobErr.Message)
		}
	}
}

func TestArchiveExtractEncryptedRoundTrip(t *testing.T) {
	if _, ok := sevenZipResolve(); !ok {
		t.Skip("7-Zip is not installed")
	}

	for _, format := range []string{archiveFormatZip, archiveFormat7z} {
		t.Run(format, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "data")
			writeFixtureFile(t, filepath.Join(root, "sub", "a.txt"), "classified")

			createReq := models.JobRequest{
				ToolID: ToolIDFilesArchive, Mode: "single", InputPaths: []string{root}, OutputDir: t.TempDir(),
				Options: map[string]any{archiveOptionFormat: format, archiveOptionPassword: "s3cret"},
			}
			createPlan := archivePlanFor(t, createReq)
			createItems := archiveExecute(t, createReq, createPlan)
			if createItems[0].Details["encrypted"] != true {
				t.Fatalf("expected an encrypted archive: %+v", createItems[0].Details)
			}
			archivePath := createPlan.Outputs[0].OutputPath

			noPassword := newExtractJob(archivePath, t.TempDir(), nil)
			if _, planErr := NewExtractTool().Plan(context.Background(), noPassword); planErr == nil || planErr.DetailCode != ErrorCodeExtractPasswordRequired {
				t.Fatalf("expected EXTRACT_PASSWORD_REQUIRED, got %+v", planErr)
			}
			wrongPassword := newExtractJob(archivePath, t.TempDir(), map[string]any{extractOptionPassword: "wrong"})
			if _, planErr := NewExtractTool().Plan(context.Background(), wrongPassword); planErr == nil || planErr.DetailCode != ErrorCodeExtractPasswordInvalid {
				t.Fatalf("expected EXTRACT_PASSWORD_INVALID, got %+v", planErr)
			}

			correct := newExtractJob(archivePath, t.TempDir(), map[string]any{extractOptionPassword: "s3cret"})
			plan := extractPlanFor(t, correct)
			items := extractExecute(t, correct, plan)
			if !items[0].Success {
				t.Fatalf("extract failed: %+v", items[0])
			}
			body, err := os.ReadFile(filepath.Join(plan.Outputs[0].OutputPath, "sub", "a.txt"))
			if err != nil || string(body) != "classified" {
				t.Fatalf("extracted content = %q, %v", body, err)
			}
		})
	}
}

func TestArchiveExtractTarAndTarGzRoundTrip(t *testing.T) {
	for _, format := range []string{archiveFormatTar, archiveFormatTarGz} {
		t.Run(format, func(t *testing.T) {
			workDir := t.TempDir()
			archivePath := filepath.Join(workDir, "bundle."+strings.ReplaceAll(format, ".", ""))
			writeTarFixture(t, archivePath, format, []tarFixture{
				{Name: "one.txt", Body: "alpha"},
				{Name: "sub/two.txt", Body: "beta"},
				{Name: "caf\u00e9.txt", Body: "nfc"},
				{Name: "cafe\u0301.txt", Body: "nfd"},
				{Name: "empty/", Typeflag: tar.TypeDir},
			})

			outputDir := t.TempDir()
			req := newExtractJob(archivePath, outputDir, nil)
			plan := extractPlanFor(t, req)
			items := extractExecute(t, req, plan)
			if !items[0].Success {
				t.Fatalf("extract failed: %+v", items[0])
			}
			if items[0].Details["files"] != 4 {
				t.Fatalf("files = %v, want 4", items[0].Details["files"])
			}
			destination := plan.Outputs[0].OutputPath
			for name, want := range map[string]string{
				"one.txt":        "alpha",
				"sub/two.txt":    "beta",
				"caf\u00e9.txt":  "nfc",
				"cafe\u0301.txt": "nfd",
			} {
				got, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(name)))
				if err != nil {
					t.Fatalf("%s was not extracted: %v", name, err)
				}
				if string(got) != want {
					t.Fatalf("%s = %q, want %q", name, got, want)
				}
			}
			if info, err := os.Stat(filepath.Join(destination, "empty")); err != nil || !info.IsDir() {
				t.Fatalf("empty folder was not extracted: %v", err)
			}
		})
	}
}
