package files

import (
	"context"

	"fileforge-desktop/internal/models"
)

// ToolIDFilesExtract extracts or integrity-tests archives.
const ToolIDFilesExtract = "tool.files.extract"

// ExtractTool extracts or integrity-tests archives. ZIP, TAR and TAR.GZ are
// native; 7z, RAR, split volumes, AES-256 ZIP and `7z t` need the optional
// engine.
type ExtractTool struct{}

func NewExtractTool() *ExtractTool {
	return &ExtractTool{}
}

func (t *ExtractTool) ID() string {
	return ToolIDFilesExtract
}

func (t *ExtractTool) Capability() string {
	return ToolIDFilesExtract
}

func (t *ExtractTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Extract Archive",
		Description:      "Extract or integrity-test ZIP, TAR, TAR.GZ, 7z and RAR archives",
		Domain:           "files",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"zip", "tar", "gz", "tgz", "7z", "rar", "001", "z01"},
		OutputExtensions: []string{"*"},
		RuntimeDeps:      []string{},
		Tags:             []string{"archive", "extract", "unzip", "untar", "7z", "rar", "integrity"},
		ResourceClass:    "io",
	}
}

func (t *ExtractTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	state := models.ToolRuntimeState{Status: "enabled", Healthy: true}
	if _, available := sevenZipResolve(); !available {
		state.Reason = "7z, RAR, split volumes and encrypted ZIP extraction need 7-Zip installed; ZIP, TAR and TAR.GZ work natively."
	}

	return state
}

func (t *ExtractTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

func (t *ExtractTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	return extractPlan(req)
}

func (t *ExtractTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	return extractExecutePlan(ctx, req, plan, onProgress)
}
