package files

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
)

func renameFixture(t *testing.T, dir, name, content string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture %s: %v", name, err)
	}

	return path
}

func setRenameFixtureTime(t *testing.T, path string, moment time.Time) {
	t.Helper()

	if err := os.Chtimes(path, moment, moment); err != nil {
		t.Fatalf("set mtime %s: %v", path, err)
	}
}

func renameTestRequest(mode string, paths []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDFilesRename,
		Mode:       mode,
		InputPaths: paths,
		Options:    options,
	}
}

func renamePreview(t *testing.T, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	t.Helper()

	return NewRenameTool().Plan(context.Background(), req)
}

func renamePreviewOK(t *testing.T, req models.JobRequest) models.PlanJobResponse {
	t.Helper()

	plan, planErr := renamePreview(t, req)
	if planErr != nil {
		t.Fatalf("plan failed: %s (%s)", planErr.Message, planErr.DetailCode)
	}
	if !plan.Success {
		t.Fatalf("plan not successful: %s", plan.Message)
	}

	return plan
}

func renameExecutePlan(t *testing.T, plan models.PlanJobResponse, options map[string]any) ([]models.JobResultItem, *models.JobError) {
	t.Helper()

	hash, _ := plan.EffectiveOptions[renameOptionConfirmPlan].(string)
	merged := make(map[string]any, len(options)+1)
	for key, value := range options {
		merged[key] = value
	}
	merged[renameOptionConfirmPlan] = hash

	req := models.JobRequest{
		ToolID:  ToolIDFilesRename,
		Mode:    "batch",
		Options: merged,
	}

	return NewRenameTool().ExecutePlan(context.Background(), req, plan, nil)
}

func listRenameTemps(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	temps := make([]string, 0)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), renameTempPrefix) || strings.HasPrefix(entry.Name(), ".fileforge-undo-") {
			temps = append(temps, entry.Name())
		}
	}

	return temps
}

func TestRenameTemplateTokensRenderDeterministically(t *testing.T) {
	dir := t.TempDir()
	path := renameFixture(t, dir, "photo.JPG", "image-bytes")
	moment := time.Date(2024, 1, 2, 3, 4, 5, 0, time.Local)
	setRenameFixtureTime(t, path, moment)

	plan := renamePreviewOK(t, renameTestRequest("single", []string{path}, map[string]any{
		"template": "{name}_{counter}_{date}_{time}{ext}",
		"start":    7,
		"step":     2,
		"pad":      4,
	}))

	rows := renameEffectiveRows(t, plan)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if got, want := rows[0]["targetName"], "photo_0007_2024-01-02_03-04-05.JPG"; got != want {
		t.Fatalf("targetName = %q, want %q", got, want)
	}
}

func TestRenameExtRetainsTheDot(t *testing.T) {
	dir := t.TempDir()
	path := renameFixture(t, dir, "photo.jpg", "image-bytes")

	plan := renamePreviewOK(t, renameTestRequest("single", []string{path}, map[string]any{
		"template": "{name}{ext}",
	}))

	rows := renameEffectiveRows(t, plan)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0]["changed"] != false {
		t.Fatalf("a name that rebuilds the original must be a no-op: %#v", rows[0])
	}
	if len(plan.Outputs) != 0 {
		t.Fatalf("a no-op rename must not be a planned output: %#v", plan.Outputs)
	}
}

func TestRenameRejectsUnknownTokenWithPosition(t *testing.T) {
	dir := t.TempDir()
	path := renameFixture(t, dir, "a.txt", "a")

	_, planErr := renamePreview(t, renameTestRequest("single", []string{path}, map[string]any{
		"template": "pre-{nope}{ext}",
	}))
	if planErr == nil || planErr.DetailCode != ErrorCodeRenameTokenUnknown {
		t.Fatalf("expected RENAME_TOKEN_UNKNOWN, got %#v", planErr)
	}
	if planErr.Details["position"] != 4 {
		t.Fatalf("position = %#v, want 4", planErr.Details["position"])
	}
}

func TestRenameRejectsEmptyRenderedName(t *testing.T) {
	dir := t.TempDir()
	path := renameFixture(t, dir, "a.txt", "a")

	_, planErr := renamePreview(t, renameTestRequest("single", []string{path}, map[string]any{
		"template": "{exifModel}",
	}))
	if planErr == nil || planErr.DetailCode != ErrorCodeRenameNameEmpty {
		t.Fatalf("expected RENAME_NAME_EMPTY, got %#v", planErr)
	}
}

func TestRenameRejectsSeparatorsAndDotDot(t *testing.T) {
	dir := t.TempDir()
	path := renameFixture(t, dir, "a.txt", "a")

	for _, template := range []string{"sub/a{ext}", `sub\a{ext}`, "a..b{ext}"} {
		_, planErr := renamePreview(t, renameTestRequest("single", []string{path}, map[string]any{
			"template": template,
		}))
		if planErr == nil || planErr.DetailCode != ErrorCodeRenameNameInvalid {
			t.Fatalf("template %q: expected RENAME_NAME_INVALID, got %#v", template, planErr)
		}
	}
}

func TestRenameRefusesReservedWindowsNames(t *testing.T) {
	dir := t.TempDir()
	path := renameFixture(t, dir, "a.txt", "a")

	for _, template := range []string{"CON.txt", "prn.log", "AUX", "NUL.txt", "COM1.txt", "LPT9.txt"} {
		_, planErr := renamePreview(t, renameTestRequest("single", []string{path}, map[string]any{
			"template": template,
		}))
		if planErr == nil || planErr.DetailCode != ErrorCodeRenameNameReserved {
			t.Fatalf("template %q: expected RENAME_NAME_RESERVED, got %#v", template, planErr)
		}
	}
}

func TestRenameRefusesNameOver255Bytes(t *testing.T) {
	dir := t.TempDir()
	path := renameFixture(t, dir, "a.txt", "a")

	_, planErr := renamePreview(t, renameTestRequest("single", []string{path}, map[string]any{
		"template": strings.Repeat("x", 260) + "{ext}",
	}))
	if planErr == nil || planErr.DetailCode != ErrorCodeRenameNameTooLong {
		t.Fatalf("expected RENAME_NAME_TOO_LONG, got %#v", planErr)
	}
}

func TestRenameRefusesExistingTarget(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "alpha.txt", "alpha")
	renameFixture(t, dir, "beta.txt", "beta")

	plan, planErr := renamePreview(t, renameTestRequest("batch", []string{source}, map[string]any{
		"template": "beta{ext}",
	}))
	if planErr == nil || planErr.DetailCode != ErrorCodeRenameTargetExists {
		t.Fatalf("expected RENAME_TARGET_EXISTS, got %#v", planErr)
	}
	if plan.Success {
		t.Fatal("a colliding plan must not succeed")
	}

	if content, err := os.ReadFile(source); err != nil || string(content) != "alpha" {
		t.Fatalf("source must be untouched, content=%q err=%v", content, err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "beta.txt")); err != nil || string(content) != "beta" {
		t.Fatalf("existing target must be untouched, content=%q err=%v", content, err)
	}
}

func TestRenameDetectsCaseInsensitiveCollision(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "alpha.txt", "alpha")
	renameFixture(t, dir, "Photo.jpg", "photo")

	_, planErr := renamePreview(t, renameTestRequest("single", []string{source}, map[string]any{
		"template": "PHOTO.JPG",
	}))
	if planErr == nil || planErr.DetailCode != ErrorCodeRenameTargetExists {
		t.Fatalf("expected a case-insensitive RENAME_TARGET_EXISTS, got %#v", planErr)
	}
}

func TestRenameDetectsNormalizationCollision(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "alpha.txt", "alpha")
	// U+00E9 (NFC) in the existing file.
	renameFixture(t, dir, "caf\u00e9.jpg", "photo")

	// The template spells the same name in NFD (e + combining acute).
	_, planErr := renamePreview(t, renameTestRequest("single", []string{source}, map[string]any{
		"template": "cafe\u0301.jpg",
	}))
	if planErr == nil || planErr.DetailCode != ErrorCodeRenameTargetExists {
		t.Fatalf("expected a normalization RENAME_TARGET_EXISTS, got %#v", planErr)
	}
}

func TestRenameCaseOnlyChangeUsesTempHop(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "Photo.JPG", "image-bytes")
	moment := time.Date(2024, 5, 6, 7, 8, 9, 0, time.Local)
	setRenameFixtureTime(t, source, moment)
	before, _ := os.Stat(source)

	plan := renamePreviewOK(t, renameTestRequest("single", []string{source}, map[string]any{
		"template": "{name}{ext}",
		"case":     "lower",
	}))
	rows := renameEffectiveRows(t, plan)
	if len(rows) != 1 || rows[0]["needsHop"] != true {
		t.Fatalf("a case-only rename must be planned through a hop: %#v", rows)
	}

	items, jobErr := renameExecutePlan(t, plan, map[string]any{
		"template": "{name}{ext}",
		"case":     "lower",
	})
	if jobErr != nil {
		t.Fatalf("execute failed: %s (%s)", jobErr.Message, jobErr.DetailCode)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %#v", items)
	}

	target := filepath.Join(dir, "photo.jpg")
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatalf("old name must be gone, got %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("new name missing: %v", err)
	}
	if info.Size() != before.Size() || !info.ModTime().Equal(before.ModTime()) {
		t.Fatalf("fingerprint changed: size %d/%d mtime %s/%s", info.Size(), before.Size(), info.ModTime(), before.ModTime())
	}
	if temps := listRenameTemps(t, dir); len(temps) != 0 {
		t.Fatalf("temporary names left behind: %v", temps)
	}
}

func TestRenameSwapPermutationIsTwoPhase(t *testing.T) {
	dir := t.TempDir()
	first := renameFixture(t, dir, "002.txt", "second-file")
	second := renameFixture(t, dir, "001.txt", "first-file")

	// Input order [002, 001] with a counter starting at 1 swaps the names.
	plan := renamePreviewOK(t, renameTestRequest("batch", []string{first, second}, map[string]any{
		"template": "{counter}{ext}",
		"start":    1,
		"step":     1,
		"pad":      3,
	}))

	items, jobErr := renameExecutePlan(t, plan, map[string]any{
		"template": "{counter}{ext}",
		"start":    1,
		"step":     1,
		"pad":      3,
	})
	if jobErr != nil {
		t.Fatalf("execute failed: %s (%s)", jobErr.Message, jobErr.DetailCode)
	}
	if len(items) != 2 || !items[0].Success || !items[1].Success {
		t.Fatalf("items = %#v", items)
	}

	if got := readRenameFile(t, filepath.Join(dir, "001.txt")); got != "second-file" {
		t.Fatalf("001.txt = %q, want the file that was 002.txt", got)
	}
	if got := readRenameFile(t, filepath.Join(dir, "002.txt")); got != "first-file" {
		t.Fatalf("002.txt = %q, want the file that was 001.txt", got)
	}
	if temps := listRenameTemps(t, dir); len(temps) != 0 {
		t.Fatalf("temporary names left behind: %v", temps)
	}
}

func TestRenameRestoresTempOnFailure(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "a.txt", "content")

	item := &renamePending{
		entry:   renameExecutionEntry{Source: source, Target: filepath.Join(dir, "b.txt"), SourceName: "a.txt", TargetName: "b.txt"},
		current: source,
	}
	if hopErr := renameToTemp(item); hopErr != nil {
		t.Fatalf("hop failed: %v", hopErr)
	}
	if !item.atTemp {
		t.Fatal("expected the file to be parked at a temporary name")
	}

	renameRestoreTemp(item, newRenameDirIndex(dir))

	if item.atTemp || item.tempPath != "" {
		t.Fatalf("temp state not cleared: %#v", item)
	}
	if got := readRenameFile(t, source); got != "content" {
		t.Fatalf("source = %q", got)
	}
	if temps := listRenameTemps(t, dir); len(temps) != 0 {
		t.Fatalf("temporary names left behind: %v", temps)
	}
}

func TestRenameRefusesSymlinkAndDirectory(t *testing.T) {
	dir := t.TempDir()
	target := renameFixture(t, dir, "real.txt", "a")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	directory := filepath.Join(dir, "folder")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	for _, path := range []string{link, directory} {
		_, planErr := renamePreview(t, renameTestRequest("single", []string{path}, map[string]any{
			"template": "renamed{ext}",
		}))
		if planErr == nil || planErr.DetailCode != ErrorCodeRenameInputUnsupported {
			t.Fatalf("path %s: expected RENAME_INPUT_UNSUPPORTED, got %#v", path, planErr)
		}
	}
}

func TestRenameRefusesMixedDirectories(t *testing.T) {
	firstDir := t.TempDir()
	secondDir := t.TempDir()
	first := renameFixture(t, firstDir, "a.txt", "a")
	second := renameFixture(t, secondDir, "b.txt", "b")

	_, planErr := renamePreview(t, renameTestRequest("batch", []string{first, second}, map[string]any{
		"template": "x{ext}",
	}))
	if planErr == nil || planErr.DetailCode != ErrorCodeRenameMixedDirectories {
		t.Fatalf("expected RENAME_MIXED_DIRECTORIES, got %#v", planErr)
	}
}

func TestRenameRejectsStaleOrMissingConfirmation(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "a.txt", "a")
	options := map[string]any{"template": "b{ext}"}

	plan := renamePreviewOK(t, renameTestRequest("single", []string{source}, options))

	stale := map[string]any{"template": "b{ext}", "confirmPlan": "not-the-plan"}
	_, planErr := renamePreview(t, renameTestRequest("single", []string{source}, stale))
	if planErr == nil || planErr.DetailCode != ErrorCodeRenamePlanStale {
		t.Fatalf("expected RENAME_PLAN_STALE, got %#v", planErr)
	}

	_, execErr := NewRenameTool().ExecutePlan(
		context.Background(),
		renameTestRequest("single", []string{source}, map[string]any{"template": "b{ext}"}),
		plan,
		nil,
	)
	if execErr == nil || execErr.DetailCode != ErrorCodeRenamePlanNotConfirmed {
		t.Fatalf("expected RENAME_PLAN_NOT_CONFIRMED, got %#v", execErr)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("an unconfirmed plan must not touch files: %v", err)
	}
}

func TestRenamePlanHashChangesWithOptions(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "a.txt", "a")

	first := renamePreviewOK(t, renameTestRequest("single", []string{source}, map[string]any{
		"template": "{counter}{ext}",
		"start":    1,
	}))
	second := renamePreviewOK(t, renameTestRequest("single", []string{source}, map[string]any{
		"template": "{counter}{ext}",
		"start":    2,
	}))

	if first.EffectiveOptions[renameOptionConfirmPlan] == second.EffectiveOptions[renameOptionConfirmPlan] {
		t.Fatal("a different start must change the plan hash")
	}
}

func TestRenamePartialFailureKeepsSuccessfulRenames(t *testing.T) {
	dir := t.TempDir()
	first := renameFixture(t, dir, "alpha.txt", "alpha")
	second := renameFixture(t, dir, "beta.txt", "beta")

	plan := renamePreviewOK(t, renameTestRequest("batch", []string{first, second}, map[string]any{
		"template": "{name}-x{ext}",
	}))

	// A file appears at the second target after the preview.
	renameFixture(t, dir, "beta-x.txt", "intruder")

	items, jobErr := renameExecutePlan(t, plan, map[string]any{"template": "{name}-x{ext}"})
	// The batch-level error names the first failure; the successful item still
	// keeps its rename and the engine reports partial success.
	if jobErr == nil || jobErr.DetailCode != ErrorCodeRenameTargetExists {
		t.Fatalf("expected the first item failure as the batch error, got %#v", jobErr)
	}
	if len(items) != 2 {
		t.Fatalf("items = %#v", items)
	}
	if !items[0].Success {
		t.Fatalf("first rename should succeed: %#v", items[0])
	}
	if items[1].Success || items[1].Error == nil || items[1].Error.DetailCode != ErrorCodeRenameTargetExists {
		t.Fatalf("second rename should fail with RENAME_TARGET_EXISTS: %#v", items[1])
	}

	if got := readRenameFile(t, filepath.Join(dir, "alpha-x.txt")); got != "alpha" {
		t.Fatalf("successful rename was lost, content=%q", got)
	}
	if got := readRenameFile(t, second); got != "beta" {
		t.Fatalf("failed rename must leave the source, content=%q", got)
	}
	if got := readRenameFile(t, filepath.Join(dir, "beta-x.txt")); got != "intruder" {
		t.Fatalf("an existing target must never be overwritten, content=%q", got)
	}
}

func TestRenameCancelLeavesFilesAndNoTemps(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "a.txt", "a")

	plan := renamePreviewOK(t, renameTestRequest("single", []string{source}, map[string]any{
		"template": "b{ext}",
	}))

	hash, _ := plan.EffectiveOptions[renameOptionConfirmPlan].(string)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, jobErr := NewRenameTool().ExecutePlan(
		ctx,
		renameTestRequest("single", []string{source}, map[string]any{"template": "b{ext}", "confirmPlan": hash}),
		plan,
		nil,
	)
	if jobErr == nil || jobErr.DetailCode != ErrorCodeRenameCancelled {
		t.Fatalf("expected RENAME_CANCELLED, got %#v", jobErr)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("cancel must leave the source in place: %v", err)
	}
	if temps := listRenameTemps(t, dir); len(temps) != 0 {
		t.Fatalf("cancel left temporary names: %v", temps)
	}
}

func TestRenameRefusesOutputDir(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "a.txt", "a")

	req := renameTestRequest("single", []string{source}, map[string]any{"template": "b{ext}"})
	req.OutputDir = t.TempDir()

	_, planErr := renamePreview(t, req)
	if planErr == nil || planErr.DetailCode != ErrorCodeRenameOptionInvalid {
		t.Fatalf("expected RENAME_OPTION_INVALID, got %#v", planErr)
	}
}

func TestRenameOptionValidation(t *testing.T) {
	dir := t.TempDir()
	source := renameFixture(t, dir, "a.txt", "a")

	cases := []struct {
		name    string
		options map[string]any
		code    string
	}{
		{name: "missing template", options: map[string]any{}, code: ErrorCodeRenameTemplateRequired},
		{name: "bad case", options: map[string]any{"template": "x{ext}", "case": "title"}, code: ErrorCodeRenameCaseInvalid},
		{name: "bad normalize", options: map[string]any{"template": "x{ext}", "normalize": "NFKC"}, code: ErrorCodeRenameNormalizeInvalid},
		{name: "bad step", options: map[string]any{"template": "x{ext}", "step": 0}, code: ErrorCodeRenameCounterInvalid},
		{name: "bad pad", options: map[string]any{"template": "x{ext}", "pad": 40}, code: ErrorCodeRenameCounterInvalid},
		{name: "fractional start", options: map[string]any{"template": "x{ext}", "start": 1.5}, code: ErrorCodeRenameCounterInvalid},
		{name: "folder scope", options: map[string]any{"template": "x{ext}", "scope": "filesAndFolders"}, code: ErrorCodeRenameOptionInvalid},
	}

	for _, testCase := range cases {
		_, planErr := renamePreview(t, renameTestRequest("single", []string{source}, testCase.options))
		if planErr == nil || planErr.DetailCode != testCase.code {
			t.Fatalf("%s: expected %s, got %#v", testCase.name, testCase.code, planErr)
		}
	}
}

func TestRenameRejectsDuplicateInputAndDuplicateTarget(t *testing.T) {
	dir := t.TempDir()
	first := renameFixture(t, dir, "a.txt", "a")
	second := renameFixture(t, dir, "b.txt", "b")

	_, duplicateInput := renamePreview(t, renameTestRequest("batch", []string{first, first}, map[string]any{
		"template": "{name}-x{ext}",
	}))
	if duplicateInput == nil || duplicateInput.DetailCode != ErrorCodeRenameDuplicateInput {
		t.Fatalf("expected RENAME_DUPLICATE_INPUT, got %#v", duplicateInput)
	}

	_, duplicateTarget := renamePreview(t, renameTestRequest("batch", []string{first, second}, map[string]any{
		"template": "same{ext}",
	}))
	if duplicateTarget == nil || duplicateTarget.DetailCode != ErrorCodeRenameDuplicateTarget {
		t.Fatalf("expected RENAME_DUPLICATE_TARGET, got %#v", duplicateTarget)
	}
}

func renameEffectiveRows(t *testing.T, plan models.PlanJobResponse) []map[string]any {
	t.Helper()

	raw, ok := plan.EffectiveOptions[renameOptionRenames].([]map[string]any)
	if !ok {
		t.Fatalf("effective renames missing: %#v", plan.EffectiveOptions[renameOptionRenames])
	}

	return raw
}

func readRenameFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(content)
}
