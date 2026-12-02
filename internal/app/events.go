package app

import (
	"fileforge-desktop/internal/automation"
	"fileforge-desktop/internal/duplicates"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/recipes"
	"fileforge-desktop/internal/services"
	"fileforge-desktop/internal/toolchain"
	"fileforge-desktop/internal/update"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Registering the emitted events with their payload types lets the binding
// generator emit typed event names and payload interfaces for the frontend.
// Event names are unversioned and stable for the frontend.
func init() {
	application.RegisterEvent[models.JobProgressEvent](services.JobProgressEventName)
	application.RegisterEvent[models.JobResult](services.JobStateEventName)
	application.RegisterEvent[models.RecipeProgressEvent](recipes.ProgressEventName)
	application.RegisterEvent[models.RecipeResult](recipes.StateEventName)
	application.RegisterEvent[models.AutomationRunEvent](automation.RunEventName)
	application.RegisterEvent[models.ToolchainInstallEvent](toolchain.InstallEventName)
	application.RegisterEvent[models.DuplicateScanProgressEvent](duplicates.ProgressEventName)
	application.RegisterEvent[models.DuplicateScanState](duplicates.StateEventName)
	application.RegisterEvent[update.ProgressEvent](update.ProgressEventName)
	application.RegisterEvent[update.Status](update.StateEventName)
	application.RegisterEvent[update.ErrorEvent](update.ErrorEventName)
	application.RegisterEvent[OpenFilesPayload](OpenFilesEventName)
}
