import { Injectable } from '@angular/core';

import {
  AutomationService,
  DocumentService,
  DuplicatesService,
  InsightsService,
  MCPService,
  MediaService,
  PresetService,
  PreviewService,
  PrivacyService,
  RecipeService,
  SystemService,
  ToolService,
  ToolchainService,
  UpdateService,
  WindowService,
} from '../../../bindings/fileforge-desktop/internal/app';
import type * as Models from '../../../bindings/fileforge-desktop/internal/models';
import type * as AppModels from '../../../bindings/fileforge-desktop/internal/app/models';
import type * as PreviewModels from '../../../bindings/fileforge-desktop/internal/preview/models';
import type * as UpdateModels from '../../../bindings/fileforge-desktop/internal/update';

/**
 * Typed adapter over the generated Wails bindings.
 *
 * Every RPC exposed by the bound services is routed through this class so the
 * rest of the frontend never depends on numeric method IDs. The `Wails`
 * service adds UI-facing fallbacks and normalizes nullable generated fields.
 */
@Injectable({ providedIn: 'root' })
export class WailsIpc {
  // Tools and jobs.
  listTools(): Promise<Models.ListToolsResponse> {
    return ToolService.ListTools();
  }

  validateJob(
    request: Models.JobRequest,
  ): Promise<Models.ValidateJobResponse> {
    return ToolService.ValidateJob(request);
  }

  planJob(request: Models.JobRequest): Promise<Models.PlanJobResponse> {
    return ToolService.PlanJob(request);
  }

  runJob(request: Models.JobRequest): Promise<Models.RunJobResponse> {
    return ToolService.RunJob(request);
  }

  cancelJob(jobId: string): Promise<Models.CancelJobResponse> {
    return ToolService.CancelJob(jobId);
  }

  getJobStatus(jobId: string): Promise<Models.JobStatusResponse> {
    return ToolService.GetJobStatus(jobId);
  }

  listJobs(limit: number): Promise<Models.JobListResponse> {
    return ToolService.ListJobs(limit);
  }

  getPrivacyState(): Promise<Models.PrivacyState> {
    return PrivacyService.GetPrivacyState();
  }

  setOffline(enabled: boolean): Promise<Models.PrivacyState> {
    return PrivacyService.SetOffline(enabled);
  }

  clearEgressLog(): Promise<Models.PrivacyState> {
    return PrivacyService.ClearEgressLog();
  }

  getMCPConfig(): Promise<AppModels.MCPConfigResult> {
    return MCPService.GetMCPConfig();
  }

  addMCPRoot(path: string): Promise<AppModels.MCPConfigResult> {
    return MCPService.AddMCPRoot(path);
  }

  removeMCPRoot(path: string): Promise<AppModels.MCPConfigResult> {
    return MCPService.RemoveMCPRoot(path);
  }

  allowMCPTool(entry: string): Promise<AppModels.MCPConfigResult> {
    return MCPService.AllowMCPTool(entry);
  }

  denyMCPTool(entry: string): Promise<AppModels.MCPConfigResult> {
    return MCPService.DenyMCPTool(entry);
  }

  resetMCPGrants(): Promise<AppModels.MCPConfigResult> {
    return MCPService.ResetMCPGrants();
  }

  verifyJob(jobId: string): Promise<Models.VerificationReport> {
    return ToolService.VerifyJob(jobId);
  }

  async listJobHistory(): Promise<Models.JobHistoryEntry[]> {
    return (await ToolService.ListJobHistory()) ?? [];
  }

  undoJob(jobId: string): Promise<Models.UndoResult> {
    return ToolService.UndoJob(jobId);
  }

  restoreJob(jobId: string): Promise<Models.UndoResult> {
    return ToolService.RestoreJob(jobId);
  }

  emptyTrash(): Promise<Models.PathActionResponse> {
    return ToolService.EmptyTrash();
  }

  trashInfo(): Promise<Models.TrashInfo> {
    return ToolService.TrashInfo();
  }

  // Recipes.
  listRecipes(): Promise<Models.ListRecipesResponse> {
    return RecipeService.ListRecipes();
  }

  planRecipe(
    request: Models.RecipeRequest,
  ): Promise<Models.RecipePlanResponse> {
    return RecipeService.PlanRecipe(request);
  }

  runRecipe(
    request: Models.RecipeRequest,
  ): Promise<Models.RunRecipeResponse> {
    return RecipeService.RunRecipe(request);
  }

  getRecipeStatus(jobId: string): Promise<Models.RecipeStatusResponse> {
    return RecipeService.GetRecipeStatus(jobId);
  }

  async listRecipeRuns(limit: number): Promise<Models.RecipeResult[]> {
    return (await RecipeService.ListRecipeRuns(limit)) ?? [];
  }

  cancelRecipe(jobId: string): Promise<Models.RecipeStatusResponse> {
    return RecipeService.CancelRecipe(jobId);
  }

  saveUserRecipe(
    request: Models.SaveUserRecipeRequest,
  ): Promise<Models.UserRecipeResponse> {
    return RecipeService.SaveUserRecipe(request);
  }

  renameUserRecipe(
    id: string,
    name: string,
  ): Promise<Models.UserRecipeResponse> {
    return RecipeService.RenameUserRecipe(id, name);
  }

  deleteUserRecipe(id: string): Promise<Models.UserRecipeResponse> {
    return RecipeService.DeleteUserRecipe(id);
  }

  exportUserRecipes(
    path: string,
    ids: string[],
  ): Promise<Models.ExportUserRecipesResponse> {
    return RecipeService.ExportUserRecipes(path, ids);
  }

  importUserRecipes(
    path: string,
    overwrite: boolean,
  ): Promise<Models.ImportUserRecipesResponse> {
    return RecipeService.ImportUserRecipes(path, overwrite);
  }

  // Tool presets.
  listPresets(toolId: string): Promise<Models.ListPresetsResponse> {
    return PresetService.ListPresets(toolId);
  }

  savePreset(
    request: Models.SavePresetRequest,
  ): Promise<Models.PresetResponse> {
    return PresetService.SavePreset(request);
  }

  renamePreset(id: string, name: string): Promise<Models.PresetResponse> {
    return PresetService.RenamePreset(id, name);
  }

  deletePreset(id: string): Promise<Models.PresetResponse> {
    return PresetService.DeletePreset(id);
  }

  applyPreset(
    toolId: string,
    presetId: string,
  ): Promise<Models.ApplyPresetResponse> {
    return PresetService.ApplyPreset(toolId, presetId);
  }

  exportPresets(
    path: string,
    toolId: string,
  ): Promise<Models.ExportPresetsResponse> {
    return PresetService.ExportPresets(path, toolId);
  }

  importPresets(
    path: string,
    overwrite: boolean,
  ): Promise<Models.ImportPresetsResponse> {
    return PresetService.ImportPresets(path, overwrite);
  }

  // Automation.
  listAutomationRules(): Promise<Models.ListAutomationRulesResponse> {
    return AutomationService.ListAutomationRules();
  }

  saveAutomationRule(
    rule: Models.AutomationRule,
  ): Promise<Models.AutomationRuleActionResponse> {
    return AutomationService.SaveAutomationRule(rule);
  }

  deleteAutomationRule(
    id: string,
  ): Promise<Models.AutomationRuleActionResponse> {
    return AutomationService.DeleteAutomationRule(id);
  }

  previewAutomationRule(
    rule: Models.AutomationRule,
  ): Promise<Models.AutomationOrganizePreviewResponse> {
    return AutomationService.PreviewAutomationRule(rule);
  }

  setAutomationRuleEnabled(
    id: string,
    enabled: boolean,
  ): Promise<Models.AutomationRuleActionResponse> {
    return AutomationService.SetAutomationRuleEnabled(id, enabled);
  }

  getAutomationStatus(): Promise<Models.AutomationStatusResponse> {
    return AutomationService.GetAutomationStatus();
  }

  listAutomationRuns(
    limit: number,
  ): Promise<Models.ListAutomationRunsResponse> {
    return AutomationService.ListAutomationRuns(limit);
  }

  clearAutomationRuns(): Promise<Models.AutomationRunsActionResponse> {
    return AutomationService.ClearAutomationRuns();
  }

  listAutomationTemplates(): Promise<Models.ListAutomationTemplatesResponse> {
    return AutomationService.ListAutomationTemplates();
  }

  previewAutomationTemplate(
    request: Models.AutomationTemplateInstallRequest,
  ): Promise<Models.PreviewAutomationTemplateResponse> {
    return AutomationService.PreviewAutomationTemplate(request);
  }

  installAutomationTemplate(
    request: Models.AutomationTemplateInstallRequest,
  ): Promise<Models.InstallAutomationTemplateResponse> {
    return AutomationService.InstallAutomationTemplate(request);
  }

  // Duplicate scans (read-only).
  startDuplicateScan(
    request: Models.DuplicateScanRequest,
  ): Promise<Models.DuplicateStartResponse> {
    return DuplicatesService.StartScan(request);
  }

  previewDuplicateScan(
    request: Models.DuplicateScanRequest,
  ): Promise<Models.DuplicateScanPlanResponse> {
    return DuplicatesService.PreviewScan(request);
  }

  getDuplicateScan(scanId: string): Promise<Models.DuplicateScanStatusResponse> {
    return DuplicatesService.GetScan(scanId);
  }

  cancelDuplicateScan(
    scanId: string,
  ): Promise<Models.DuplicateScanActionResponse> {
    return DuplicatesService.CancelScan(scanId);
  }

  listDuplicateScans(): Promise<Models.DuplicateScanListResponse> {
    return DuplicatesService.ListScans();
  }

  // Insights.
  getInsights(range: string): Promise<Models.InsightsResponse> {
    return InsightsService.GetInsights(range);
  }

  getInsightsRecap(period: string): Promise<Models.RecapResponse> {
    return InsightsService.GetRecap(period);
  }

  getInsightsMethodology(): Promise<Models.TimeSavedMethodologyResponse> {
    return InsightsService.GetTimeSavedMethodology();
  }

  getInsightsSettings(): Promise<Models.InsightsSettingsResponse> {
    return InsightsService.GetSettings();
  }

  setInsightsEnabled(enabled: boolean): Promise<Models.InsightsActionResponse> {
    return InsightsService.SetEnabled(enabled);
  }

  clearInsightsData(): Promise<Models.InsightsActionResponse> {
    return InsightsService.ClearData();
  }

  exportInsights(
    range: string,
    format: string,
  ): Promise<Models.InsightsActionResponse> {
    return InsightsService.ExportInsights(range, format);
  }

  saveRecapImage(
    dataBase64: string,
    suggestedName: string,
  ): Promise<Models.InsightsActionResponse> {
    return InsightsService.SaveRecapImage(dataBase64, suggestedName);
  }

  // Capabilities and toolchain.
  getOcrCapabilities(): Promise<Models.OCRCapabilitiesResponse> {
    return SystemService.GetOCRCapabilities();
  }

  getTranscriptionCapabilities(
    whisperPath: string,
    modelPath: string,
  ): Promise<Models.TranscriptionCapabilitiesResponse> {
    return SystemService.GetTranscriptionCapabilities(whisperPath, modelPath);
  }

  getLocalCapabilities(): Promise<Models.LocalCapabilitiesResponse> {
    return SystemService.GetLocalCapabilities();
  }

  getAppInfo(): Promise<Models.AppInfoResponse> {
    return SystemService.GetAppInfo();
  }

  // Updates. The backend owns gating and consent; these are pass-throughs.
  getUpdateStatus(): Promise<UpdateModels.Status> {
    return UpdateService.GetUpdateStatus();
  }

  checkForUpdates(): Promise<UpdateModels.Status> {
    return UpdateService.CheckForUpdates();
  }

  downloadUpdate(): Promise<UpdateModels.Status> {
    return UpdateService.DownloadUpdate();
  }

  grantInstallConsent(): Promise<UpdateModels.Status> {
    return UpdateService.GrantInstallConsent();
  }

  installUpdate(): Promise<UpdateModels.Status> {
    return UpdateService.InstallUpdate();
  }

  getToolchainStatus(): Promise<Models.ToolchainStatus> {
    return ToolchainService.GetToolchainStatus();
  }

  getToolchainInstallState(): Promise<Models.ToolchainStatus> {
    return ToolchainService.GetToolchainInstallState();
  }

  startToolchainInstall(
    options: Models.ToolchainInstallOptions,
  ): Promise<Models.ToolchainStatus> {
    return ToolchainService.StartToolchainInstall(options);
  }

  cancelToolchainInstall(): Promise<Models.ToolchainStatus> {
    return ToolchainService.CancelToolchainInstall();
  }

  // Secondary windows. The backend owns route validation and de-duplication by
  // route, so the frontend only forwards the route it wants opened.
  openToolWindow(route: string): Promise<Models.ToolWindowResponse> {
    return WindowService.OpenToolWindow(route);
  }

  // Inspection, dialogs, and system actions.
  inspectFiles(paths: string[]): Promise<Models.InspectFilesResponse> {
    return SystemService.InspectFiles(paths);
  }

  notify(title: string, body: string): Promise<Models.PathActionResponse> {
    return SystemService.Notify(title, body);
  }

  openPath(path: string): Promise<Models.PathActionResponse> {
    return SystemService.OpenPath(path);
  }

  revealInFolder(path: string): Promise<Models.PathActionResponse> {
    return SystemService.RevealInFolder(path);
  }

  openFileDialog(): Promise<string> {
    return SystemService.OpenFileDialog();
  }

  async openMultipleFilesDialog(): Promise<string[]> {
    return (await SystemService.OpenMultipleFilesDialog()) ?? [];
  }

  openDirectoryDialog(): Promise<string> {
    return SystemService.OpenDirectoryDialog();
  }

  openImportFileDialog(): Promise<string> {
    return SystemService.OpenImportFileDialog();
  }

  saveFileDialog(defaultFilename: string): Promise<string> {
    return SystemService.SaveFileDialog(defaultFilename);
  }

  // Preview and media.
  getPdfPreviewSource(
    inputPath: string,
  ): Promise<Models.PDFPreviewSourceResponse> {
    return SystemService.GetPDFPreviewSource(inputPath);
  }

  registerMediaPath(path: string): Promise<Models.MediaSourceResponse> {
    return SystemService.RegisterMediaPath(path);
  }

  // Media metadata. Read-only: it never downloads or writes anything.
  probeDownloadLink(url: string): Promise<Models.DownloadLinkInfoResponse> {
    return MediaService.ProbeLink(url);
  }

  // Sync editor: waveform peaks, stream metadata, offset detection and the
  // short preview render. Every call returns a DTO, never a Go error.
  analyzeMediaPeaks(
    req: Models.MediaPeaksRequest,
  ): Promise<Models.MediaPeaksResponse> {
    return MediaService.AnalyzePeaks(req);
  }

  probeMedia(path: string): Promise<Models.MediaProbeResponse> {
    return MediaService.ProbeMedia(path);
  }

  detectMediaSync(
    req: Models.MediaSyncRequest,
  ): Promise<Models.MediaSyncResponse> {
    return MediaService.DetectSync(req);
  }

  renderSyncPreview(
    req: Models.MediaSyncPreviewRequest,
  ): Promise<Models.MediaSourceResponse> {
    return MediaService.RenderSyncPreview(req);
  }

  startPreview(
    request: PreviewModels.PreviewRequest,
  ): Promise<PreviewModels.PreviewStartResponse> {
    return PreviewService.StartPreview(request);
  }

  getPreviewStatus(jobId: string): Promise<PreviewModels.JobStatus> {
    return PreviewService.GetPreviewStatus(jobId);
  }

  getPreview(jobId: string): Promise<PreviewModels.PreviewResult> {
    return PreviewService.GetPreview(jobId);
  }

  cancelPreview(jobId: string): Promise<PreviewModels.PreviewStartResponse> {
    return PreviewService.CancelPreview(jobId);
  }

  getImagePreviewSource(
    inputPath: string,
  ): Promise<Models.ImagePreviewSourceResponse> {
    return ToolService.GetImagePreviewSource(inputPath);
  }

  getImageCropPreview(
    request: Models.ImageCropPreviewRequest,
  ): Promise<Models.ImageCropPreviewResponse> {
    return ToolService.GetImageCropPreview(request);
  }

  getImageCropSuggestion(
    inputPath: string,
  ): Promise<Models.ImageCropSuggestionResponse> {
    return ToolService.GetImageCropSuggestion(inputPath);
  }

  suggestOutputName(
    toolId: string,
    inputPath: string,
  ): Promise<Models.OutputNameSuggestionResponse> {
    return ToolService.SuggestOutputName(toolId, inputPath);
  }

  getImageAnnotatePreview(
    request: Models.ImageAnnotatePreviewRequest,
  ): Promise<Models.ImageAnnotatePreviewResponse> {
    return ToolService.GetImageAnnotatePreview(request);
  }

  // Documents. The backend owns validation, native dialogs and file writes, so
  // every call resolves to a DTO instead of throwing.
  openDocument(): Promise<Models.DocumentOpenResponse> {
    return DocumentService.OpenDocument();
  }

  importMarkdownDocument(): Promise<Models.DocumentOpenResponse> {
    return DocumentService.ImportMarkdown();
  }

  importDOCXDocument(): Promise<Models.DocumentOpenResponse> {
    return DocumentService.ImportDOCX();
  }

  saveDocument(
    request: Models.DocumentSaveRequest,
  ): Promise<Models.DocumentSaveResponse> {
    return DocumentService.SaveDocument(request);
  }

  exportDocument(
    request: Models.DocumentExportRequest,
  ): Promise<Models.DocumentExportResponse> {
    return DocumentService.ExportDocument(request);
  }

  pickDocumentImage(): Promise<Models.DocumentImageResponse> {
    return DocumentService.PickImage();
  }
}
