package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/verify"
)

const (
	// ToolIDFilesChecksum generates and verifies checksum sidecars.
	ToolIDFilesChecksum = "tool.files.checksum"

	checksumOptionMode         = "mode"
	checksumOptionAlgorithms   = "algorithms"
	checksumOptionWriteSidecar = "writeSidecar"
	checksumOptionSidecarPath  = "sidecarPath"
	checksumOptionOutputDir    = "outputDir"

	checksumModeGenerate = "generate"
	checksumModeVerify   = "verify"

	// checksumMaxInputs is the hard per-job input cap. It is enforced in the
	// plan so the UI never discovers it mid-run.
	checksumMaxInputs = 100

	// checksumMaxSidecarBytes bounds reading a sidecar file. A checksum list is
	// small; anything bigger is a mistake or a hostile file, not a sidecar.
	checksumMaxSidecarBytes = 8 << 20

	checksumOutputKindFile = "file"
)

// ChecksumTool writes and verifies checksum sidecars in the GNU coreutils
// format, so `sha256sum -c` and `shasum -c` can read what it produces.
type ChecksumTool struct{}

func NewChecksumTool() *ChecksumTool {
	return &ChecksumTool{}
}

func (t *ChecksumTool) ID() string {
	return ToolIDFilesChecksum
}

func (t *ChecksumTool) Capability() string {
	return ToolIDFilesChecksum
}

func (t *ChecksumTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:      t.ID(),
		Name:        "Checksum",
		Description: "Write SHA-256, SHA-1 or MD5 sidecars and verify files against them",
		Domain:      "files",
		Capability:  t.Capability(),
		Version:     "1.0",
		// Any regular file can be hashed, so the manifest advertises no
		// extension filter; the UI still accepts every file type.
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"*"},
		OutputExtensions: []string{fsx.DigestAlgorithmSHA256, fsx.DigestAlgorithmSHA1, fsx.DigestAlgorithmMD5},
		RuntimeDeps:      []string{},
		Tags:             []string{"checksum", "hash", "sha256", "sha1", "md5", "verify", "integrity"},
		ResourceClass:    "io",
	}
}

func (t *ChecksumTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

// Validate delegates to Plan, so the UI can never run a job whose plan was not
// shown first (R1).
func (t *ChecksumTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

func (t *ChecksumTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := checksumRequestFields(req)
	if parseErr != nil {
		return checksumPlanFailure(plan, parseErr)
	}

	for _, inputPath := range parsed.inputPaths {
		if _, inputErr := checksumInputSize(inputPath); inputErr != nil {
			return checksumPlanFailure(plan, checksumJobError(inputErr))
		}
	}

	if parsed.mode == checksumModeGenerate && parsed.outputDir != "" {
		if dirErr := checksumValidateOutputDir(parsed.outputDir); dirErr != nil {
			return checksumPlanFailure(plan, checksumJobError(dirErr))
		}
	}

	if parsed.mode == checksumModeVerify {
		return checksumPlanVerify(parsed)
	}

	return checksumPlanGenerate(parsed)
}

func (t *ChecksumTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := checksumRequestFields(req)
	if parseErr != nil {
		return nil, parseErr
	}

	mode := planStringOption(plan.EffectiveOptions, checksumOptionMode)
	if mode == "" {
		mode = parsed.mode
	}
	algorithms := planStringSliceOption(plan.EffectiveOptions, checksumOptionAlgorithms)
	if len(algorithms) == 0 {
		algorithms = parsed.algorithms
	}
	writeSidecar := parsed.writeSidecar
	if value, ok := planBoolOption(plan.EffectiveOptions, checksumOptionWriteSidecar); ok {
		writeSidecar = value
	}

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	fileErrors := make([]map[string]any, 0)
	total := len(plan.Outputs)

	for index, planned := range plan.Outputs {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return items, &models.JobError{Code: "CANCELED", Message: ctxErr.Error()}
		}

		item := executeChecksumItem(ctx, planned, mode, algorithms, writeSidecar)
		items = append(items, item)
		if !item.Success && item.Error != nil {
			fileErrors = append(fileErrors, map[string]any{
				"path":    item.InputPath,
				"code":    item.Error.DetailCode,
				"message": item.Error.Message,
			})
		}

		if onProgress != nil {
			onProgress(models.JobProgress{
				Current: index + 1,
				Total:   total,
				Stage:   "checksum",
				Message: checksumProgressMessage(mode, planned.InputPath),
			})
		}
	}

	if len(fileErrors) > 0 {
		return items, models.NewCanonicalJobError(ErrorCodeBatchItem, "one or more files failed the checksum job", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

// checksumPlanGenerate resolves one collision-safe sidecar per input and
// algorithm. A digest-only run has no artifact, so its planned output is the
// input it hashes: that is what the plan card lists and what the engine uses to
// address each item.
func checksumPlanGenerate(parsed checksumRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	used := make(map[string]struct{}, len(parsed.inputPaths))
	for _, inputPath := range parsed.inputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.inputPaths)*len(parsed.algorithms))
	warnings := make([]string, 0)
	if !parsed.writeSidecar {
		warnings = append(warnings, "No sidecar will be written; the digests appear in the results only.")
	}

	for _, inputPath := range parsed.inputPaths {
		sizeBytes, _ := checksumInputSize(inputPath)
		targetDir := parsed.outputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}

		for _, algorithm := range parsed.algorithms {
			planned := models.PlannedOutput{
				InputPath:  inputPath,
				OutputKind: checksumOutputKindFile,
			}

			if parsed.writeSidecar {
				base := checksumSidecarStem(inputPath)
				outputPath, adjusted := outputplan.UniqueFilePath(targetDir, base, algorithm, used)
				planned.OutputPath = outputPath
				planned.OutputCount = 1

				if adjusted {
					planned.Adjusted = true
					planned.Warnings = append(planned.Warnings, fmt.Sprintf(
						"%s.%s already exists. Saving as %s.",
						base, algorithm, filepath.Base(outputPath),
					))
				}
			} else {
				// Digest-only runs write nothing. The plan still carries one
				// entry per input because the engine executes plan outputs, and
				// the input path is the only file the plan refers to.
				planned.OutputPath = inputPath
			}

			if sizeBytes == 0 {
				planned.Warnings = append(planned.Warnings, fmt.Sprintf(
					"%s is 0 bytes; its %s digest covers an empty file.",
					filepath.Base(inputPath), fsx.DigestAlgorithmLabel(algorithm),
				))
			}

			outputs = append(outputs, planned)
			warnings = append(warnings, planned.Warnings...)
		}
	}

	plan.Success = true
	plan.Message = checksumPlanMessage(parsed)
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = checksumEffectiveOptions(parsed)

	return plan, nil
}

// checksumPlanVerify resolves the sidecar each input is compared against. A
// missing conventional sidecar is a warning here and a typed per-item failure
// at execution, so one broken file never hides the rest of the batch.
func checksumPlanVerify(parsed checksumRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	warnings := []string{"Verify mode reads checksum sidecars and writes nothing."}

	var explicitSidecar ParsedSidecar
	if parsed.sidecarPath != "" {
		read, readErr := readChecksumSidecar(parsed.sidecarPath)
		if readErr != nil {
			return checksumPlanFailure(plan, checksumJobError(readErr))
		}
		explicitSidecar = read
		warnings = append(warnings, read.Warnings...)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.inputPaths)*len(parsed.algorithms))
	for _, inputPath := range parsed.inputPaths {
		sizeBytes, _ := checksumInputSize(inputPath)

		for _, algorithm := range parsed.algorithms {
			sidecarPath := parsed.sidecarPath
			if sidecarPath == "" {
				sidecarPath = SidecarPathFor(inputPath, algorithm)
			}

			planned := models.PlannedOutput{
				InputPath:  inputPath,
				OutputPath: sidecarPath,
				OutputKind: checksumOutputKindFile,
			}

			if info, statErr := os.Stat(sidecarPath); statErr == nil && !info.IsDir() {
				planned.Exists = info.Size() > 0
				if info.Size() == 0 {
					planned.Warnings = append(planned.Warnings, fmt.Sprintf(
						"%s is empty.", filepath.Base(sidecarPath),
					))
				}
			} else {
				planned.Warnings = append(planned.Warnings, fmt.Sprintf(
					"%s was not found; this file will fail verification unless a sidecar is generated first.",
					filepath.Base(sidecarPath),
				))
			}

			if parsed.sidecarPath != "" {
				if _, found := LookupSidecarEntry(explicitSidecar.Entries, inputPath); !found {
					planned.Warnings = append(planned.Warnings, fmt.Sprintf(
						"%s has no line for %s.",
						filepath.Base(sidecarPath), filepath.Base(inputPath),
					))
				}
			}

			if sizeBytes == 0 {
				planned.Warnings = append(planned.Warnings, fmt.Sprintf(
					"%s is 0 bytes; its %s digest covers an empty file.",
					filepath.Base(inputPath), fsx.DigestAlgorithmLabel(algorithm),
				))
			}

			outputs = append(outputs, planned)
			warnings = append(warnings, planned.Warnings...)
		}
	}

	plan.Success = true
	plan.Message = checksumPlanMessage(parsed)
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = checksumEffectiveOptions(parsed)

	return plan, nil
}

func executeChecksumItem(ctx context.Context, planned models.PlannedOutput, mode string, algorithms []string, writeSidecar bool) models.JobResultItem {
	algorithm, algorithmErr := checksumAlgorithmFor(planned, algorithms)
	if algorithmErr != nil {
		return checksumFailureItem(planned.InputPath, planned.OutputPath, nil, "", 0, algorithmErr)
	}

	if mode == checksumModeVerify {
		return executeChecksumVerify(planned, algorithm)
	}

	return executeChecksumGenerate(ctx, planned, algorithm, writeSidecar)
}

// executeChecksumGenerate hashes the input, writes the sidecar through an
// atomic rename and then asks the verifier to re-read the file: the digest in
// the results is proven by the verifier, not taken from the writer's word.
func executeChecksumGenerate(ctx context.Context, planned models.PlannedOutput, algorithm string, writeSidecar bool) models.JobResultItem {
	digest, sizeBytes, err := fsx.DigestFile(ctx, planned.InputPath, algorithm)
	if err != nil {
		if ctx.Err() != nil {
			return checksumFailureItem(planned.InputPath, planned.OutputPath, nil, "", 0, &models.JobError{
				Code: "CANCELED", Message: ctx.Err().Error(),
			})
		}

		return checksumFailureItem(planned.InputPath, planned.OutputPath, nil, "", 0, checksumJobError(checksumError(
			ErrorCodeReadFailed,
			fmt.Sprintf("%s could not be read", filepath.Base(planned.InputPath)),
			map[string]any{"algorithm": algorithm},
		)))
	}

	details := map[string]any{
		"digest":    digest,
		"algorithm": algorithm,
		"sizeBytes": sizeBytes,
	}

	if !writeSidecar {
		return models.JobResultItem{
			InputPath: planned.InputPath,
			Success:   true,
			Message:   fmt.Sprintf("%s digest computed", fsx.DigestAlgorithmLabel(algorithm)),
			Details:   details,
		}
	}

	if filepath.Clean(planned.OutputPath) == filepath.Clean(planned.InputPath) {
		return checksumFailureItem(planned.InputPath, "", details, digest, sizeBytes, checksumJobError(checksumError(
			ErrorCodeSidecarWriteFailed,
			"the sidecar path would overwrite the input file",
			map[string]any{"sidecarPath": planned.OutputPath, "algorithm": algorithm},
		)))
	}

	line := FormatSidecarLine(digest, filepath.Base(planned.InputPath))
	if writeErr := fsx.WriteAtomic(planned.OutputPath, []byte(line), 0o644); writeErr != nil {
		return checksumFailureItem(planned.InputPath, planned.OutputPath, details, digest, sizeBytes, checksumJobError(checksumError(
			ErrorCodeSidecarWriteFailed,
			fmt.Sprintf("%s could not be written", filepath.Base(planned.OutputPath)),
			map[string]any{"sidecarPath": planned.OutputPath, "algorithm": algorithm},
		)))
	}

	// Round-trip through the file on disk, then let the verifier recompute the
	// digest. This proves the sidecar holds what the filesystem actually stored.
	written, readErr := readChecksumSidecar(planned.OutputPath)
	if readErr != nil {
		return checksumFailureItem(planned.InputPath, planned.OutputPath, details, digest, sizeBytes, checksumJobError(readErr))
	}
	entry, found := LookupSidecarEntry(written.Entries, planned.InputPath)
	if !found {
		return checksumFailureItem(planned.InputPath, planned.OutputPath, details, digest, sizeBytes, checksumJobError(checksumError(
			ErrorCodeSidecarEntryMissing,
			fmt.Sprintf("%s has no line for %s", filepath.Base(planned.OutputPath), filepath.Base(planned.InputPath)),
			map[string]any{"sidecarPath": planned.OutputPath, "algorithm": algorithm},
		)))
	}

	check, checkFound := runChecksumCheck(planned.InputPath, algorithm, entry.Digest)
	if !checkFound {
		return checksumFailureItem(planned.InputPath, planned.OutputPath, details, digest, sizeBytes, checksumJobError(checksumError(
			ErrorCodeVerifyFailed,
			"the written digest could not be verified",
			map[string]any{"sidecarPath": planned.OutputPath, "algorithm": algorithm},
		)))
	}
	if !check.Passed {
		verified := copyDetails(details)
		verified["digest"] = check.Value
		return checksumFailureItem(planned.InputPath, planned.OutputPath, verified, check.Value, sizeBytes, checksumJobError(checksumError(
			ErrorCodeVerifyFailed,
			"the written digest does not match the file",
			map[string]any{
				"sidecarPath":    planned.OutputPath,
				"algorithm":      algorithm,
				"expectedDigest": entry.Digest,
				"actualDigest":   check.Value,
			},
		)))
	}

	details["digest"] = check.Value

	return models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  planned.OutputPath,
		Outputs:     []string{planned.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message:     fmt.Sprintf("%s digest written to %s", fsx.DigestAlgorithmLabel(algorithm), filepath.Base(planned.OutputPath)),
		Details:     details,
	}
}

// executeChecksumVerify reads the expected digest from the sidecar and lets the
// verifier recompute the file's digest. The tool never reports a digest it did
// not see the verifier measure.
func executeChecksumVerify(planned models.PlannedOutput, algorithm string) models.JobResultItem {
	parsed, readErr := readChecksumSidecar(planned.OutputPath)
	if readErr != nil {
		return checksumFailureItem(planned.InputPath, "", nil, "", 0, checksumJobError(readErr))
	}

	entry, found := LookupSidecarEntry(parsed.Entries, planned.InputPath)
	if !found {
		return checksumFailureItem(planned.InputPath, "", nil, "", 0, checksumJobError(checksumError(
			ErrorCodeSidecarEntryMissing,
			fmt.Sprintf("%s has no line for %s", filepath.Base(planned.OutputPath), filepath.Base(planned.InputPath)),
			map[string]any{"sidecarPath": planned.OutputPath, "algorithm": algorithm},
		)))
	}

	expected := strings.ToLower(strings.TrimSpace(entry.Digest))
	if !fsx.IsDigestHex(algorithm, expected) {
		return checksumFailureItem(planned.InputPath, "", nil, "", 0, checksumJobError(checksumError(
			ErrorCodeSidecarInvalid,
			fmt.Sprintf("%s is not a valid %s digest", entry.Digest, fsx.DigestAlgorithmLabel(algorithm)),
			map[string]any{"sidecarPath": planned.OutputPath, "algorithm": algorithm, "expectedDigest": entry.Digest},
		)))
	}

	sizeBytes, sizeErr := checksumInputSize(planned.InputPath)
	if sizeErr != nil {
		return checksumFailureItem(planned.InputPath, "", nil, "", 0, checksumJobError(sizeErr))
	}

	check, checkFound := runChecksumCheck(planned.InputPath, algorithm, expected)
	if !checkFound || check.Value == "" {
		return checksumFailureItem(planned.InputPath, "", nil, "", sizeBytes, checksumJobError(checksumError(
			ErrorCodeVerifyFailed,
			fmt.Sprintf("%s could not be verified", filepath.Base(planned.InputPath)),
			map[string]any{"sidecarPath": planned.OutputPath, "algorithm": algorithm, "expectedDigest": expected},
		)))
	}

	details := map[string]any{
		"digest":         check.Value,
		"algorithm":      algorithm,
		"sizeBytes":      sizeBytes,
		"expectedDigest": expected,
		"sidecarPath":    planned.OutputPath,
	}

	if !check.Passed {
		return checksumFailureItem(planned.InputPath, "", details, check.Value, sizeBytes, checksumJobError(checksumError(
			ErrorCodeMismatch,
			fmt.Sprintf("%s checksum mismatch: expected %s, got %s", fsx.DigestAlgorithmLabel(algorithm), expected, check.Value),
			map[string]any{
				"sidecarPath":    planned.OutputPath,
				"algorithm":      algorithm,
				"expectedDigest": expected,
				"actualDigest":   check.Value,
			},
		)))
	}

	return models.JobResultItem{
		InputPath: planned.InputPath,
		Success:   true,
		Message:   fmt.Sprintf("%s digest verified", fsx.DigestAlgorithmLabel(algorithm)),
		Details:   details,
	}
}

type checksumRequest struct {
	mode         string
	inputPaths   []string
	outputDir    string
	algorithms   []string
	writeSidecar bool
	sidecarPath  string
}

func checksumRequestFields(req models.JobRequest) (checksumRequest, *models.JobError) {
	mode := strings.ToLower(optionString(req.Options, checksumOptionMode))
	if mode == "" {
		mode = checksumModeGenerate
	}
	if mode != checksumModeGenerate && mode != checksumModeVerify {
		return checksumRequest{}, checksumJobError(checksumError(
			ErrorCodeModeInvalid,
			fmt.Sprintf("options.mode must be %q or %q", checksumModeGenerate, checksumModeVerify),
			map[string]any{"mode": mode},
		))
	}

	requestMode := strings.TrimSpace(req.Mode)
	if requestMode != "single" && requestMode != "batch" {
		return checksumRequest{}, checksumJobError(checksumError(
			ErrorCodeOptionInvalid, "mode must be single or batch", nil,
		))
	}
	if requestMode == "single" && len(req.InputPaths) != 1 {
		return checksumRequest{}, checksumJobError(checksumError(
			ErrorCodeInputRequired, "exactly 1 input file is required", nil,
		))
	}
	if requestMode == "batch" && len(req.InputPaths) < 1 {
		return checksumRequest{}, checksumJobError(checksumError(
			ErrorCodeInputRequired, "at least 1 input file is required", nil,
		))
	}
	if len(req.InputPaths) > checksumMaxInputs {
		return checksumRequest{}, checksumJobError(checksumError(
			ErrorCodeInputLimit,
			fmt.Sprintf("a checksum job accepts at most %d files", checksumMaxInputs),
			map[string]any{"count": len(req.InputPaths), "limit": checksumMaxInputs},
		))
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawInput := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInput)
		if inputPath == "" {
			return checksumRequest{}, checksumJobError(checksumError(
				ErrorCodeInputRequired, "inputPath is required", nil,
			))
		}
		inputPaths = append(inputPaths, inputPath)
	}

	algorithms, algorithmErr := checksumAlgorithms(req.Options)
	if algorithmErr != nil {
		return checksumRequest{}, algorithmErr
	}

	writeSidecar, sidecarErr := checksumWriteSidecar(req.Options)
	if sidecarErr != nil {
		return checksumRequest{}, sidecarErr
	}

	sidecarPath := optionString(req.Options, checksumOptionSidecarPath)
	if sidecarPath != "" {
		if mode != checksumModeVerify {
			return checksumRequest{}, checksumJobError(checksumError(
				ErrorCodeOptionInvalid, "options.sidecarPath is only supported in verify mode", nil,
			))
		}
		if len(algorithms) != 1 {
			return checksumRequest{}, checksumJobError(checksumError(
				ErrorCodeAlgorithmsConflict,
				"an explicit sidecar file verifies one algorithm at a time",
				map[string]any{"algorithms": algorithms},
			))
		}
		sidecarPath = filepath.Clean(sidecarPath)
		if info, statErr := os.Stat(sidecarPath); statErr == nil && info.IsDir() {
			return checksumRequest{}, checksumJobError(checksumError(
				ErrorCodeSidecarPathInvalid,
				fmt.Sprintf("%s is a directory, not a checksum file", filepath.Base(sidecarPath)),
				map[string]any{"sidecarPath": sidecarPath},
			))
		}
	}

	if !writeSidecar && len(algorithms) > 1 {
		return checksumRequest{}, checksumJobError(checksumError(
			ErrorCodeAlgorithmsConflict,
			"options.algorithms accepts one algorithm when options.writeSidecar is false",
			map[string]any{"algorithms": algorithms},
		))
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, checksumOptionOutputDir)
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	return checksumRequest{
		mode:         mode,
		inputPaths:   inputPaths,
		outputDir:    outputDir,
		algorithms:   algorithms,
		writeSidecar: writeSidecar,
		sidecarPath:  sidecarPath,
	}, nil
}

func checksumAlgorithms(options map[string]any) ([]string, *models.JobError) {
	raw, present := options[checksumOptionAlgorithms]
	if !present || raw == nil {
		return []string{fsx.DigestAlgorithmSHA256}, nil
	}

	values := make([]string, 0, 3)
	switch typed := raw.(type) {
	case string:
		values = append(values, typed)
	case []string:
		values = append(values, typed...)
	case []any:
		for _, item := range typed {
			text, ok := item.(string)
			if !ok {
				return nil, checksumJobError(checksumError(
					ErrorCodeAlgorithmInvalid, "options.algorithms must be a list of algorithm names", nil,
				))
			}
			values = append(values, text)
		}
	default:
		return nil, checksumJobError(checksumError(
			ErrorCodeOptionInvalid, "options.algorithms must be a list of algorithm names", nil,
		))
	}

	if len(values) == 0 {
		return nil, checksumJobError(checksumError(
			ErrorCodeAlgorithmRequired, "options.algorithms must name at least one algorithm", nil,
		))
	}

	seen := make(map[string]struct{}, len(values))
	algorithms := make([]string, 0, len(values))
	for _, value := range values {
		algorithm, ok := fsx.NormalizeDigestAlgorithm(value)
		if !ok {
			return nil, checksumJobError(checksumError(
				ErrorCodeAlgorithmInvalid,
				fmt.Sprintf("unsupported checksum algorithm %q; use sha256, sha1 or md5", strings.TrimSpace(value)),
				map[string]any{"algorithm": strings.TrimSpace(value)},
			))
		}
		if _, duplicate := seen[algorithm]; duplicate {
			continue
		}
		seen[algorithm] = struct{}{}
		algorithms = append(algorithms, algorithm)
	}

	return algorithms, nil
}

func checksumWriteSidecar(options map[string]any) (bool, *models.JobError) {
	raw, present := options[checksumOptionWriteSidecar]
	if !present || raw == nil {
		return true, nil
	}

	switch typed := raw.(type) {
	case bool:
		return typed, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
	}

	return false, checksumJobError(checksumError(
		ErrorCodeOptionInvalid, "options.writeSidecar must be true or false", nil,
	))
}

func checksumInputSize(inputPath string) (int64, *ChecksumError) {
	info, err := os.Stat(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, checksumError(
				ErrorCodeInputNotFound,
				fmt.Sprintf("%s was not found", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}

		return 0, checksumError(
			ErrorCodeInputNotFound,
			fmt.Sprintf("%s is not accessible", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}
	if info.IsDir() {
		return 0, checksumError(
			ErrorCodeInputIsDirectory,
			fmt.Sprintf("%s is a directory; checksums only accept files", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}

	return info.Size(), nil
}

// checksumValidateOutputDir proves the resolved destination accepts a write
// before the plan promises a path inside it.
func checksumValidateOutputDir(dir string) *ChecksumError {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return checksumError(
			ErrorCodeOutputDirInvalid,
			fmt.Sprintf("%s is not a usable output folder", filepath.Base(dir)),
			map[string]any{"outputDir": dir},
		)
	}

	probe, probeErr := os.CreateTemp(dir, ".checksum-probe-*")
	if probeErr != nil {
		return checksumError(
			ErrorCodeOutputDirInvalid,
			fmt.Sprintf("%s is not writable", filepath.Base(dir)),
			map[string]any{"outputDir": dir},
		)
	}
	probePath := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probePath)

	return nil
}

func readChecksumSidecar(path string) (ParsedSidecar, *ChecksumError) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return ParsedSidecar{}, checksumError(ErrorCodeSidecarMissing, "no checksum sidecar was provided", nil)
	}

	info, err := os.Stat(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ParsedSidecar{}, checksumError(
				ErrorCodeSidecarMissing,
				fmt.Sprintf("%s was not found", filepath.Base(trimmed)),
				map[string]any{"sidecarPath": trimmed},
			)
		}

		return ParsedSidecar{}, checksumError(
			ErrorCodeSidecarInvalid,
			fmt.Sprintf("%s could not be read", filepath.Base(trimmed)),
			map[string]any{"sidecarPath": trimmed},
		)
	}
	if info.IsDir() {
		return ParsedSidecar{}, checksumError(
			ErrorCodeSidecarInvalid,
			fmt.Sprintf("%s is a directory, not a checksum file", filepath.Base(trimmed)),
			map[string]any{"sidecarPath": trimmed},
		)
	}
	if info.Size() > checksumMaxSidecarBytes {
		return ParsedSidecar{}, checksumError(
			ErrorCodeSidecarInvalid,
			fmt.Sprintf("%s is too large to be a checksum file", filepath.Base(trimmed)),
			map[string]any{"sidecarPath": trimmed, "sizeBytes": info.Size(), "limitBytes": checksumMaxSidecarBytes},
		)
	}

	data, readErr := os.ReadFile(trimmed)
	if readErr != nil {
		return ParsedSidecar{}, checksumError(
			ErrorCodeSidecarInvalid,
			fmt.Sprintf("%s could not be read", filepath.Base(trimmed)),
			map[string]any{"sidecarPath": trimmed},
		)
	}

	parsed := ParseSidecar(data)
	if len(parsed.Entries) == 0 {
		return parsed, checksumError(
			ErrorCodeSidecarInvalid,
			fmt.Sprintf("%s has no checksum line", filepath.Base(trimmed)),
			map[string]any{"sidecarPath": trimmed, "warnings": parsed.Warnings},
		)
	}

	return parsed, nil
}

// runChecksumCheck asks the verifier to recompute the digest and returns its
// check. found is false when the verifier produced no checksum check at all,
// which callers must treat as a failure instead of a pass.
func runChecksumCheck(path, algorithm, expected string) (models.VerificationCheck, bool) {
	report := verify.VerifyPathsWithExpectations(
		[]string{path},
		map[string]verify.ChecksumExpectation{path: {Algorithm: algorithm, Digest: expected}},
	)

	for _, output := range report.Outputs {
		for _, check := range output.Checks {
			if check.Key == verify.CheckKindChecksum {
				return check, true
			}
		}
	}

	return models.VerificationCheck{}, false
}

func checksumAlgorithmFor(planned models.PlannedOutput, algorithms []string) (string, *models.JobError) {
	if extension := outputplan.NormalizeExtension(filepath.Ext(planned.OutputPath)); extension != "" {
		if algorithm, ok := fsx.NormalizeDigestAlgorithm(extension); ok {
			return algorithm, nil
		}
	}
	if len(algorithms) == 1 {
		return algorithms[0], nil
	}

	return "", checksumJobError(checksumError(
		ErrorCodeSidecarInvalid,
		"the planned output does not name its checksum algorithm",
		map[string]any{"outputPath": planned.OutputPath},
	))
}

func checksumPlanMessage(parsed checksumRequest) string {
	count := len(parsed.inputPaths) * len(parsed.algorithms)
	if parsed.mode == checksumModeVerify {
		if count == 1 {
			return "Ready to verify 1 checksum."
		}

		return fmt.Sprintf("Ready to verify %d checksums.", count)
	}

	if !parsed.writeSidecar {
		if count == 1 {
			return "Ready to compute 1 digest."
		}

		return fmt.Sprintf("Ready to compute %d digests.", count)
	}

	if count == 1 {
		return fmt.Sprintf("Ready to write 1 %s sidecar.", fsx.DigestAlgorithmLabel(parsed.algorithms[0]))
	}

	return fmt.Sprintf("Ready to write %d checksum sidecars.", count)
}

func checksumProgressMessage(mode, inputPath string) string {
	action := "Hashing"
	if mode == checksumModeVerify {
		action = "Verifying"
	}

	return fmt.Sprintf("%s %s", action, filepath.Base(inputPath))
}

func checksumEffectiveOptions(parsed checksumRequest) map[string]any {
	effective := map[string]any{
		checksumOptionMode:         parsed.mode,
		checksumOptionAlgorithms:   append([]string(nil), parsed.algorithms...),
		checksumOptionWriteSidecar: parsed.writeSidecar,
	}
	if parsed.sidecarPath != "" {
		effective[checksumOptionSidecarPath] = parsed.sidecarPath
	}
	if parsed.outputDir != "" {
		effective[checksumOptionOutputDir] = parsed.outputDir
	}

	return effective
}

func checksumFailureItem(inputPath, outputPath string, details map[string]any, digest string, sizeBytes int64, jobErr *models.JobError) models.JobResultItem {
	item := models.JobResultItem{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Success:    false,
		Message:    jobErr.Message,
		Error:      jobErr,
	}

	merged := copyDetails(details)
	if digest != "" {
		merged["digest"] = digest
	}
	if sizeBytes > 0 {
		merged["sizeBytes"] = sizeBytes
	}
	if len(merged) > 0 {
		item.Details = merged
	}

	return item
}

func checksumPlanFailure(plan models.PlanJobResponse, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr

	return plan, jobErr
}

func checksumJobError(err *ChecksumError) *models.JobError {
	if err == nil {
		return nil
	}

	return models.NewCanonicalJobError(err.Code, err.Message, err.Details)
}

func copyDetails(source map[string]any) map[string]any {
	copied := make(map[string]any, len(source)+3)
	for key, value := range source {
		copied[key] = value
	}

	return copied
}

func optionString(options map[string]any, key string) string {
	if options == nil {
		return ""
	}

	value, ok := options[key].(string)
	if !ok {
		return ""
	}

	return strings.TrimSpace(value)
}

func planStringOption(options map[string]any, key string) string {
	return optionString(options, key)
}

func planBoolOption(options map[string]any, key string) (bool, bool) {
	if options == nil {
		return false, false
	}

	switch value := options[key].(type) {
	case bool:
		return value, true
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}

	return false, false
}

func planStringSliceOption(options map[string]any, key string) []string {
	if options == nil {
		return nil
	}

	switch value := options[key].(type) {
	case []string:
		return append([]string(nil), value...)
	case []any:
		result := make([]string, 0, len(value))
		for _, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil
			}
			result = append(result, text)
		}
		return result
	case string:
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return []string{trimmed}
		}
	}

	return nil
}
