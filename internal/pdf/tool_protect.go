package pdf

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDPDFProtect encrypts, decrypts and changes PDF permissions.
	ToolIDPDFProtect = "tool.pdf.protect"

	protectOutputSuffixProtected = "_protected"
	protectOutputSuffixUnlocked  = "_unlocked"

	protectOptionMode          = "mode"
	protectOptionUserPassword  = "userPassword"
	protectOptionOwnerPassword = "ownerPassword"
	protectOptionEncryption    = "encryption"
	protectOptionPermissions   = "permissions"

	protectPermissionPrint    = "print"
	protectPermissionCopy     = "copy"
	protectPermissionModify   = "modify"
	protectPermissionAnnotate = "annotate"
)

// ProtectTool applies AES encryption, removes it, and rewrites permission
// flags. Passwords are read from the request only: they never enter the plan's
// effective options, a result item, an error, the history or the audit log.
type ProtectTool struct{}

func NewProtectTool() *ProtectTool {
	return &ProtectTool{}
}

func (t *ProtectTool) ID() string {
	return ToolIDPDFProtect
}

func (t *ProtectTool) Capability() string {
	return ToolIDPDFProtect
}

func (t *ProtectTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Protect",
		Description:      "Encrypt with AES-128 or AES-256, remove encryption, or change print/copy/modify permissions",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{"pdfcpu"},
		Tags:             []string{"pdf", "encrypt", "decrypt", "password", "permissions", "aes"},
		ResourceClass:    "cpu",
	}
}

func (t *ProtectTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ProtectTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves `<stem>_protected.pdf` for encrypt and permissions and
// `<stem>_unlocked.pdf` for decrypt, after proving the current password opens
// every input. The effective options never include a password.
func (t *ProtectTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := protectReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	for _, inputPath := range parsed.InputPaths {
		if inputErr := engine.ValidatePageOpInput(inputPath); inputErr != nil {
			return planFailure(plan, mapPageOpError(inputErr))
		}
	}

	for _, inputPath := range parsed.InputPaths {
		if err := validateProtectInput(ctx, inputPath, parsed.Options); err != nil {
			return planFailure(plan, mapPageOpError(err))
		}
	}

	if parsed.OutputDir != "" {
		if destErr := engine.ValidatePageOpDestination(parsed.OutputDir); destErr != nil {
			return planFailure(plan, mapPageOpError(destErr))
		}
	}

	used := make(map[string]struct{}, len(parsed.InputPaths))
	for _, inputPath := range parsed.InputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.InputPaths))
	warnings := make([]string, 0)
	for _, inputPath := range parsed.InputPaths {
		targetDir := parsed.OutputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}

		suffix := protectOutputSuffixProtected
		if parsed.Options.Mode == engine.ProtectModeDecrypt {
			suffix = protectOutputSuffixUnlocked
		}
		planned := planProtectOutput(inputPath, filepath.Clean(targetDir), suffix, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	if parsed.Options.Mode != engine.ProtectModeDecrypt {
		warnings = append(warnings, "Permissions are PDF flags: a conforming reader should honour them, but FileForge cannot force a reader to.")
	}

	plan.Success = true
	plan.Message = protectPlanMessage(parsed.Options.Mode, len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = protectEffectiveOptions(parsed.Options)

	return plan, nil
}

func validateProtectInput(ctx context.Context, inputPath string, opts engine.ProtectOptions) *engine.PageOpError {
	switch opts.Mode {
	case engine.ProtectModeEncrypt:
		pageCount, countErr := engine.PageCountWithPassword(ctx, inputPath, opts.UserPassword)
		if countErr != nil {
			return countErr
		}
		if pageCount > engine.ProtectMaxPageCount {
			return protectPageLimit(inputPath, pageCount)
		}
	case engine.ProtectModeDecrypt:
		if _, plainErr := engine.PageOpPageCount(inputPath); plainErr == nil {
			return &engine.PageOpError{
				Code:    engine.ErrorCodeProtectNotEncrypted,
				Message: fmt.Sprintf("%s is not encrypted; there is nothing to remove", filepath.Base(inputPath)),
			}
		}
		pageCount, countErr := engine.PageCountWithPassword(ctx, inputPath, opts.UserPassword)
		if countErr != nil {
			return countErr
		}
		if pageCount > engine.ProtectMaxPageCount {
			return protectPageLimit(inputPath, pageCount)
		}
	case engine.ProtectModePermissions:
		if _, plainErr := engine.PageOpPageCount(inputPath); plainErr == nil {
			return &engine.PageOpError{
				Code:    engine.ErrorCodeProtectNotEncrypted,
				Message: fmt.Sprintf("%s is not encrypted; encrypt it first to apply permissions", filepath.Base(inputPath)),
			}
		}
		pageCount, countErr := engine.PageCountWithPassword(ctx, inputPath, opts.OwnerPassword)
		if countErr != nil {
			return countErr
		}
		if pageCount > engine.ProtectMaxPageCount {
			return protectPageLimit(inputPath, pageCount)
		}
	}

	return nil
}

func protectPageLimit(inputPath string, pageCount int) *engine.PageOpError {
	return &engine.PageOpError{
		Code:    engine.ErrorCodeProtectPageLimit,
		Message: fmt.Sprintf("%s has %d pages; protect is limited to %d pages", filepath.Base(inputPath), pageCount, engine.ProtectMaxPageCount),
		Details: map[string]any{"pageCount": pageCount, "limit": engine.ProtectMaxPageCount},
	}
}

func planProtectOutput(inputPath, dir, suffix string, used map[string]struct{}) models.PlannedOutput {
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputKind:  pageOpOutputKindFile,
		OutputCount: 1,
	}

	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "document"
	}
	base := stem + suffix
	outputPath, adjusted := outputplan.UniqueFilePath(dir, base, "pdf", used)
	planned.OutputPath = outputPath
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s.pdf already exists. Saving as %s.", base, filepath.Base(outputPath)))
	}

	return planned
}

func (t *ProtectTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := protectReqFields(req)
	if parseErr != nil {
		return pageOpFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}
	if parsed.Mode != "single" {
		jobErr := pageOpRequestError(engine.ErrorCodeValidation, "mode must be single")
		return pageOpFailureItem(parsed.InputPath, "", jobErr), jobErr
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, nil)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeProtectMissingResult, "protect execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *ProtectTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := protectReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	if parsed.Mode != "batch" {
		return nil, pageOpRequestError(engine.ErrorCodeValidation, "mode must be batch")
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan applies the planned security operation per input. The result
// Details carry the page count and the permission flags; no password.
func (t *ProtectTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := protectReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}

	items := make([]models.JobResultItem, len(plan.Outputs))
	itemErrors := make([]*models.JobError, len(plan.Outputs))
	completed := make([]bool, len(plan.Outputs))
	progress := newPDFBatchProgress(len(plan.Outputs), onProgress)

	runErr := utils.ParallelForIndex(ctx, len(plan.Outputs), pdfBatchWorkerCount(), func(ctx context.Context, i int) error {
		planned := plan.Outputs[i]
		item := models.JobResultItem{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
		}

		details, opErr := runProtectOperation(ctx, planned, parsed.Options)
		if opErr != nil {
			jobErr := mapPageOpError(opErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = protectSuccessMessage(parsed.Options.Mode)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = details
		}

		items[i] = item
		completed[i] = true
		progress.itemCompleted()

		return nil
	})

	if runErr != nil {
		if ctx.Err() != nil {
			return completedPDFBatchItems(items, completed), &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		}
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeProtectFailed, "batch protect operation failed", map[string]any{"cause": runErr.Error()})
	}

	fileErrors := make([]map[string]any, 0)
	for i, jobErr := range itemErrors {
		if jobErr == nil {
			continue
		}
		fileErrors = append(fileErrors, map[string]any{
			"path":    plan.Outputs[i].InputPath,
			"code":    jobErr.DetailCode,
			"message": jobErr.Message,
		})
	}
	if len(fileErrors) > 0 {
		return items, models.NewCanonicalJobError(engine.ErrorCodeProtectFailed, "one or more files failed in the batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

func runProtectOperation(ctx context.Context, planned models.PlannedOutput, opts engine.ProtectOptions) (map[string]any, *engine.PageOpError) {
	var (
		outcome engine.ProtectOutcome
		err     *engine.PageOpError
	)
	switch opts.Mode {
	case engine.ProtectModeEncrypt:
		outcome, err = engine.EncryptPDF(ctx, planned.InputPath, planned.OutputPath, opts)
	case engine.ProtectModeDecrypt:
		outcome, err = engine.DecryptPDF(ctx, planned.InputPath, planned.OutputPath, opts)
	case engine.ProtectModePermissions:
		outcome, err = engine.SetPDFPermissions(ctx, planned.InputPath, planned.OutputPath, opts)
	default:
		return nil, &engine.PageOpError{Code: engine.ErrorCodeProtectModeInvalid, Message: "mode must be encrypt, decrypt or permissions"}
	}
	if err != nil {
		return nil, err
	}

	details := map[string]any{
		"pageCount":        outcome.PageCount,
		"passwordRequired": outcome.PasswordRequired,
	}
	if outcome.Encryption != "" {
		details["encryption"] = outcome.Encryption
	}
	if outcome.PermissionFlags != nil {
		details["permissions"] = outcome.PermissionFlags
	}

	return details, nil
}

type protectRequestFields struct {
	pageOpRequestFields
	Mode    string
	Options engine.ProtectOptions
}

func protectReqFields(req models.JobRequest) (protectRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return protectRequestFields{}, parseErr
	}

	mode := strings.ToLower(strings.TrimSpace(optionString(req.Options, protectOptionMode)))
	if mode == "" {
		mode = engine.ProtectModeEncrypt
	}

	opts := engine.ProtectOptions{
		Mode:       mode,
		Encryption: strings.ToLower(strings.TrimSpace(optionString(req.Options, protectOptionEncryption))),
	}
	if opts.Encryption == "" {
		opts.Encryption = engine.ProtectEncryptionAES256
	}

	userPassword, userErr := protectPasswordOption(req.Options, protectOptionUserPassword)
	if userErr != nil {
		return protectRequestFields{}, userErr
	}
	ownerPassword, ownerErr := protectPasswordOption(req.Options, protectOptionOwnerPassword)
	if ownerErr != nil {
		return protectRequestFields{}, ownerErr
	}
	opts.UserPassword = userPassword
	opts.OwnerPassword = ownerPassword

	permissions, permErr := protectPermissionsOption(req.Options, mode)
	if permErr != nil {
		return protectRequestFields{}, permErr
	}
	opts.Permissions = permissions

	if optionErr := engine.ValidateProtectOptions(opts); optionErr != nil {
		return protectRequestFields{}, mapPageOpError(optionErr)
	}

	return protectRequestFields{
		pageOpRequestFields: base,
		Mode:                base.Mode,
		Options:             opts,
	}, nil
}

func protectPasswordOption(options map[string]any, key string) (string, *models.JobError) {
	raw, ok := options[key]
	if !ok || raw == nil {
		return "", nil
	}
	value, isString := raw.(string)
	if !isString {
		return "", pageOpRequestError(engine.ErrorCodeValidation, fmt.Sprintf("options.%s must be a string", key))
	}

	return value, nil
}

// protectPermissionsOption parses the permission checkboxes. Encrypt defaults to
// allowing everything (no restriction); permissions mode requires an explicit
// set so a missing object cannot silently deny everything.
func protectPermissionsOption(options map[string]any, mode string) (engine.ProtectPermissions, *models.JobError) {
	raw, present := options[protectOptionPermissions]
	if !present || raw == nil {
		if mode == engine.ProtectModePermissions {
			return engine.ProtectPermissions{}, pageOpRequestError(engine.ErrorCodeProtectPermissionsBad, "options.permissions is required for permissions mode")
		}
		if mode == engine.ProtectModeEncrypt {
			return engine.ProtectPermissions{Print: true, Copy: true, Modify: true, Annotate: true}, nil
		}
		return engine.ProtectPermissions{}, nil
	}

	object, ok := raw.(map[string]any)
	if !ok {
		return engine.ProtectPermissions{}, pageOpRequestError(engine.ErrorCodeProtectPermissionsBad, "options.permissions must be an object")
	}

	known := map[string]struct{}{
		protectPermissionPrint:    {},
		protectPermissionCopy:     {},
		protectPermissionModify:   {},
		protectPermissionAnnotate: {},
	}
	for key := range object {
		if _, allowed := known[strings.ToLower(key)]; !allowed {
			return engine.ProtectPermissions{}, pageOpRequestError(engine.ErrorCodeProtectPermissionsBad, fmt.Sprintf("options.permissions.%s is not a permission", key))
		}
	}

	read := func(key string) (bool, *models.JobError) {
		value, exists := object[key]
		if !exists || value == nil {
			return false, nil
		}
		flag, isBool := value.(bool)
		if !isBool {
			return false, pageOpRequestError(engine.ErrorCodeProtectPermissionsBad, fmt.Sprintf("options.permissions.%s must be a boolean", key))
		}
		return flag, nil
	}

	result := engine.ProtectPermissions{}
	for key, target := range map[string]*bool{
		protectPermissionPrint:    &result.Print,
		protectPermissionCopy:     &result.Copy,
		protectPermissionModify:   &result.Modify,
		protectPermissionAnnotate: &result.Annotate,
	} {
		value, err := read(key)
		if err != nil {
			return engine.ProtectPermissions{}, err
		}
		*target = value
	}

	return result, nil
}

// protectEffectiveOptions is the plan echo shown to the UI and MCP. It is
// deliberately built from a fixed allowlist so a password can never be added by
// accident when a new option is introduced.
func protectEffectiveOptions(opts engine.ProtectOptions) map[string]any {
	effective := map[string]any{
		protectOptionMode:       opts.Mode,
		protectOptionEncryption: opts.Encryption,
	}
	if opts.Mode != engine.ProtectModeDecrypt {
		effective[protectOptionPermissions] = map[string]any{
			protectPermissionPrint:    opts.Permissions.Print,
			protectPermissionCopy:     opts.Permissions.Copy,
			protectPermissionModify:   opts.Permissions.Modify,
			protectPermissionAnnotate: opts.Permissions.Annotate,
		}
	}

	return effective
}

func protectPlanMessage(mode string, count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}

	switch mode {
	case engine.ProtectModeDecrypt:
		return fmt.Sprintf("Ready to remove encryption from %s.", noun)
	case engine.ProtectModePermissions:
		return fmt.Sprintf("Ready to update the permissions of %s.", noun)
	default:
		return fmt.Sprintf("Ready to encrypt %s.", noun)
	}
}

func protectSuccessMessage(mode string) string {
	switch mode {
	case engine.ProtectModeDecrypt:
		return "PDF encryption removed"
	case engine.ProtectModePermissions:
		return "PDF permissions updated"
	default:
		return "PDF encrypted"
	}
}
