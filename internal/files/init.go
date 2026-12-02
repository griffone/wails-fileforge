package files

import "fileforge-desktop/internal/registry"

func init() {
	registry.GetGlobalRegistry().SafeRegisterTool(NewChecksumTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewRenameTool())
	registry.GetGlobalRegistry().SafeRegisterTool(NewArchiveTool())
}
