package files

import (
	"context"

	"fileforge-desktop/internal/models"
)

const (
	// ToolIDFilesArchive creates archives from files and folders.
	ToolIDFilesArchive = "tool.files.archive"
)

// ArchiveTool creates ZIP, TAR, TAR.GZ and (with 7-Zip) 7z or AES-256 ZIP
// archives. ZIP/TAR/TAR.GZ are native; the optional engine only gates the
// formats the standard library cannot write.
type ArchiveTool struct{}

func NewArchiveTool() *ArchiveTool {
	return &ArchiveTool{}
}

func (t *ArchiveTool) ID() string {
	return ToolIDFilesArchive
}

func (t *ArchiveTool) Capability() string {
	return ToolIDFilesArchive
}

func (t *ArchiveTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:      t.ID(),
		Name:        "Create Archive",
		Description: "Create ZIP, TAR, TAR.GZ or 7z archives from files and folders",
		Domain:      "files",
		Capability:  t.Capability(),
		Version:     "1.0",
		// Any regular file can be archived; folders enter through the folder
		// picker, not through the extension filter.
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"*"},
		OutputExtensions: []string{archiveFormatZip, archiveFormatTar, archiveFormatTarGz, archiveFormat7z},
		// 7-Zip is optional, so it is not a hard runtime dependency.
		RuntimeDeps:   []string{},
		Tags:          []string{"archive", "zip", "tar", "7z", "compress", "encrypt", "backup"},
		ResourceClass: "io",
	}
}

// RuntimeState reports the native tool as enabled. The optional 7-Zip engine is
// surfaced as a reason, not as a disabled tool: ZIP, TAR and TAR.GZ still work.
func (t *ArchiveTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	state := models.ToolRuntimeState{Status: "enabled", Healthy: true}
	if _, available := sevenZipResolve(); !available {
		state.Reason = "7z and AES-256 ZIP creation need 7-Zip installed; ZIP, TAR and TAR.GZ work natively."
	}

	return state
}

func (t *ArchiveTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

func (t *ArchiveTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	return archiveCreatePlan(req)
}

func (t *ArchiveTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	return archiveExecutePlan(ctx, req, plan, onProgress)
}
