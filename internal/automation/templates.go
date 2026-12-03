package automation

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fileforge-desktop/internal/models"
)

const (
	// TemplateIDScannedDocuments is the built-in "Scanned documents" template.
	TemplateIDScannedDocuments = "scanned-documents"

	// scannedDocumentsOutputDir is the subfolder every installed rule writes
	// into, relative to the chosen watch folder. It keeps the intake loop from
	// re-processing its own outputs.
	scannedDocumentsOutputDir = "scanned"

	// Recipe ids the dependency check knows need the local OCR pipeline. They
	// mirror recipes.RecipeIDCleanScan and recipes.RecipeIDScanToPDF; the
	// string constants stay here so automation does not depend on the recipe
	// implementation.
	recipeIDCleanScan = "recipe.clean_scan"
	recipeIDScanToPDF = "recipe.scan_to_pdf"
)

// templateRuleSpec is the data behind one template rule.
type templateRuleSpec struct {
	DefaultName  string
	RecipeID     string
	Extensions   []string
	DeleteSource bool
}

// templateDefinition is one catalog entry and its rule factory.
type templateDefinition struct {
	ID          string
	Name        string
	Description string
	Rules       []templateRuleSpec
}

// templateCatalog is the built-in automation catalog. A template is data plus
// a factory that turns the chosen folder into concrete rules.
var templateCatalog = []templateDefinition{
	{
		ID:          TemplateIDScannedDocuments,
		Name:        "Scanned documents",
		Description: "Watch a folder for new scans and turn them into searchable PDFs under a scanned subfolder, without deleting the originals.",
		Rules: []templateRuleSpec{
			{
				DefaultName: "Scanned images",
				RecipeID:    recipeIDScanToPDF,
				Extensions:  []string{"png", "jpg", "jpeg", "tif", "tiff"},
			},
			{
				DefaultName: "Scanned PDFs",
				RecipeID:    recipeIDCleanScan,
				Extensions:  []string{"pdf"},
			},
		},
	},
}

func templateByID(id string) *templateDefinition {
	trimmed := strings.TrimSpace(id)
	for index := range templateCatalog {
		if templateCatalog[index].ID == trimmed {
			return &templateCatalog[index]
		}
	}

	return nil
}

// model returns the catalog shape sent to the UI. Default names are returned so
// the page can describe the template before a folder is chosen.
func (t templateDefinition) model() models.AutomationTemplate {
	rules := make([]models.AutomationTemplateRule, 0, len(t.Rules))
	for _, spec := range t.Rules {
		rules = append(rules, models.AutomationTemplateRule{
			Name:         spec.DefaultName,
			RecipeID:     spec.RecipeID,
			Extensions:   append([]string{}, spec.Extensions...),
			DeleteSource: spec.DeleteSource,
		})
	}

	return models.AutomationTemplate{
		ID:          t.ID,
		Name:        t.Name,
		Description: t.Description,
		Rules:       rules,
	}
}

// buildRules is the factory: it turns the chosen folder into concrete, disabled
// rules that write into <folder>/scanned. names optionally localizes the rule
// names and is matched by position; a missing entry keeps the default.
func (t templateDefinition) buildRules(folder string, names []string) []models.AutomationRule {
	outputDir := filepath.Join(folder, scannedDocumentsOutputDir)
	rules := make([]models.AutomationRule, 0, len(t.Rules))
	for index, spec := range t.Rules {
		name := spec.DefaultName
		if index < len(names) {
			if trimmed := strings.TrimSpace(names[index]); trimmed != "" {
				name = trimmed
			}
		}

		rules = append(rules, models.AutomationRule{
			Name:         name,
			Enabled:      false,
			WatchDir:     folder,
			Action:       models.AutomationActionRecipe,
			RecipeID:     spec.RecipeID,
			Extensions:   append([]string{}, spec.Extensions...),
			OutputDir:    outputDir,
			DeleteSource: spec.DeleteSource,
			Recursive:    false,
		})
	}

	return rules
}

// ListTemplates returns the catalog without touching the filesystem.
func (s *Service) ListTemplates() models.ListAutomationTemplatesResponse {
	templates := make([]models.AutomationTemplate, 0, len(templateCatalog))
	for _, template := range templateCatalog {
		templates = append(templates, template.model())
	}

	message := "Automation templates loaded."
	if len(templates) == 0 {
		message = "No automation templates are available."
	}

	return models.ListAutomationTemplatesResponse{
		Success:   true,
		Message:   message,
		Templates: templates,
	}
}

// PreviewTemplate resolves the rules an install would create, including
// collision-safe names and the resolved folders. It validates the folder but
// writes nothing.
func (s *Service) PreviewTemplate(req models.AutomationTemplateInstallRequest) models.PreviewAutomationTemplateResponse {
	response := models.PreviewAutomationTemplateResponse{
		Success: true,
		Rules:   []models.AutomationRule{},
	}
	if s.recipes == nil || s.store == nil {
		return previewTemplateFailure("Automation templates are not available.", "AUTOMATION_TEMPLATE_UNAVAILABLE", nil)
	}

	template := templateByID(req.TemplateID)
	if template == nil {
		return previewTemplateFailure(
			fmt.Sprintf("Automation template '%s' was not found.", strings.TrimSpace(req.TemplateID)),
			"AUTOMATION_TEMPLATE_NOT_FOUND",
			map[string]any{"templateId": req.TemplateID},
		)
	}

	folder, folderErr := resolveTemplateFolder(req.Folder)
	if folderErr != nil {
		return previewTemplateFailure(folderErr.Message, folderErr.DetailCode, folderErr.Details)
	}

	rules := s.prepareTemplateRules(*template, folder, req.RuleNames)
	if jobErr := s.validateTemplateRuleReferences(rules); jobErr != nil {
		return previewTemplateFailure(jobErr.Message, jobErr.DetailCode, jobErr.Details)
	}

	response.TemplateID = template.ID
	response.Folder = folder
	response.Rules = rules
	response.Warnings = s.templateWarnings(rules)
	response.Message = fmt.Sprintf("Ready to install %d rules into %s.", len(rules), folder)

	return response
}

// InstallTemplate creates the template rules as disabled rules. The output
// subfolder is created when missing. If one rule cannot be saved, the rules
// already created by this install are removed.
func (s *Service) InstallTemplate(req models.AutomationTemplateInstallRequest) models.InstallAutomationTemplateResponse {
	response := models.InstallAutomationTemplateResponse{
		Success: true,
		Rules:   []models.AutomationRule{},
	}
	if s.recipes == nil || s.store == nil {
		return installTemplateFailure("Automation templates are not available.", "AUTOMATION_TEMPLATE_UNAVAILABLE", nil)
	}

	template := templateByID(req.TemplateID)
	if template == nil {
		return installTemplateFailure(
			fmt.Sprintf("Automation template '%s' was not found.", strings.TrimSpace(req.TemplateID)),
			"AUTOMATION_TEMPLATE_NOT_FOUND",
			map[string]any{"templateId": req.TemplateID},
		)
	}

	folder, folderErr := resolveTemplateFolder(req.Folder)
	if folderErr != nil {
		return installTemplateFailure(folderErr.Message, folderErr.DetailCode, folderErr.Details)
	}

	if outputErr := ensureTemplateOutputDir(folder); outputErr != nil {
		return installTemplateFailure(outputErr.Message, outputErr.DetailCode, outputErr.Details)
	}

	rules := s.prepareTemplateRules(*template, folder, req.RuleNames)
	if jobErr := s.validateTemplateRuleReferences(rules); jobErr != nil {
		return installTemplateFailure(jobErr.Message, jobErr.DetailCode, jobErr.Details)
	}

	normalized := make([]models.AutomationRule, 0, len(rules))
	for _, rule := range rules {
		candidate, jobErr := s.validateRule(rule)
		if jobErr != nil {
			return installTemplateFailure(jobErr.Message, jobErr.DetailCode, jobErr.Details)
		}
		normalized = append(normalized, candidate)
	}

	created := make([]models.AutomationRule, 0, len(normalized))
	for _, rule := range normalized {
		saved, jobErr := s.saveTemplateRule(rule)
		if jobErr != nil {
			for _, previous := range created {
				_ = s.store.Delete(previous.ID)
			}

			return installTemplateFailure(jobErr.Message, jobErr.DetailCode, jobErr.Details)
		}
		created = append(created, s.viewOf(*saved))
	}

	response.Template = template.ID
	response.Rules = created
	response.Warnings = s.templateWarnings(created)
	response.Message = fmt.Sprintf("Installed %d disabled rules. Review them and enable each one when you are ready.", len(created))

	return response
}

// prepareTemplateRules builds the rules and makes their names unique against
// the saved rules and within the batch, so a second install suffixes names
// instead of duplicating them.
func (s *Service) prepareTemplateRules(template templateDefinition, folder string, names []string) []models.AutomationRule {
	rules := template.buildRules(folder, names)

	used := make(map[string]struct{}, len(rules))
	for _, existing := range s.store.List() {
		used[strings.ToLower(strings.TrimSpace(existing.Name))] = struct{}{}
	}
	for index := range rules {
		rules[index].Name = uniqueTemplateRuleName(rules[index].Name, used)
	}

	return rules
}

func uniqueTemplateRuleName(base string, used map[string]struct{}) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "Template rule"
	}

	candidate := base
	for suffix := 2; ; suffix++ {
		if _, exists := used[strings.ToLower(candidate)]; !exists {
			break
		}
		candidate = fmt.Sprintf("%s (%d)", base, suffix)
	}
	used[strings.ToLower(candidate)] = struct{}{}

	return candidate
}

// validateTemplateRuleReferences checks that every recipe exists and accepts the
// declared extensions before anything is written.
func (s *Service) validateTemplateRuleReferences(rules []models.AutomationRule) *models.JobError {
	for _, rule := range rules {
		recipe := findRecipe(s.recipes.List(), rule.RecipeID)
		if recipe == nil {
			return automationError(
				"AUTOMATION_TEMPLATE_RECIPE_MISSING",
				fmt.Sprintf("Recipe '%s' is not available, so its template rule cannot be installed.", rule.RecipeID),
			)
		}

		accepted := make(map[string]struct{}, len(recipe.AcceptExtensions))
		for _, extension := range normalizeExtensions(recipe.AcceptExtensions) {
			accepted[extension] = struct{}{}
		}
		for _, extension := range rule.Extensions {
			if _, ok := accepted[normalizeExtension(extension)]; !ok {
				return automationError(
					"AUTOMATION_TEMPLATE_RECIPE_MISMATCH",
					fmt.Sprintf("The %s recipe does not accept .%s files.", recipe.Name, extension),
				)
			}
		}
	}

	return nil
}

// saveTemplateRule persists one template rule with a generated id. It mirrors
// SaveRule without the preview gate, which only applies to organize rules.
func (s *Service) saveTemplateRule(rule models.AutomationRule) (*models.AutomationRule, *models.JobError) {
	now := time.Now()
	rule.ID = fmt.Sprintf("rule_%d", now.UnixNano())
	rule.CreatedAt = now.UnixMilli()
	rule.UpdatedAt = rule.CreatedAt

	saved, err := s.store.Save(rule)
	if err != nil {
		return nil, automationError(
			"AUTOMATION_TEMPLATE_INSTALL_FAILED",
			fmt.Sprintf("The template rule could not be saved: %v", err),
		)
	}
	view := s.viewOf(saved)

	return &view, nil
}

// templateWarnings explains missing runtime dependencies. The rules are still
// installed (disabled) so the user can install the tool and enable them later.
func (s *Service) templateWarnings(rules []models.AutomationRule) []string {
	missing := make([]string, 0, 2)
	seen := make(map[string]struct{}, 2)
	for _, rule := range rules {
		contentMissing, recipeMissing := s.missingRuleDependencies(rule)
		for _, binary := range append(contentMissing, recipeMissing...) {
			if _, exists := seen[binary]; exists {
				continue
			}
			seen[binary] = struct{}{}
			missing = append(missing, binary)
		}
	}

	if len(missing) == 0 {
		return nil
	}

	return []string{fmt.Sprintf(
		"Missing %s. The rules were installed disabled; install it from Settings → Tools & Models before enabling them.",
		strings.Join(missing, ", "),
	)}
}

// resolveTemplateFolder validates the chosen watch folder before any rule or
// subfolder is created.
func resolveTemplateFolder(raw string) (string, *models.JobError) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", automationError("AUTOMATION_TEMPLATE_FOLDER_REQUIRED", "Choose the folder to watch.")
	}

	absolute, err := filepath.Abs(trimmed)
	if err != nil {
		return "", automationError("AUTOMATION_TEMPLATE_FOLDER_INVALID", "The folder path is not valid.")
	}
	absolute = filepath.Clean(absolute)

	info, statErr := os.Stat(absolute)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return "", automationError(
				"AUTOMATION_TEMPLATE_FOLDER_MISSING",
				fmt.Sprintf("The watch folder does not exist: %s", absolute),
			)
		}

		return "", automationError("AUTOMATION_TEMPLATE_FOLDER_UNREADABLE", "The watch folder cannot be accessed.")
	}
	if !info.IsDir() {
		return "", automationError("AUTOMATION_TEMPLATE_FOLDER_NOT_DIRECTORY", "The watch folder must be a directory.")
	}
	if probeErr := probeWritableDirectory(absolute); probeErr != nil {
		return "", automationError(
			"AUTOMATION_TEMPLATE_FOLDER_NOT_WRITABLE",
			fmt.Sprintf("The watch folder is not writable: %v", probeErr),
		)
	}

	return absolute, nil
}

// ensureTemplateOutputDir creates <folder>/scanned so the rule's output folder
// exists before save-time validation runs.
func ensureTemplateOutputDir(folder string) *models.JobError {
	outputDir := filepath.Join(folder, scannedDocumentsOutputDir)
	info, err := os.Stat(outputDir)
	if err == nil {
		if !info.IsDir() {
			return automationError(
				"AUTOMATION_TEMPLATE_OUTPUT_NOT_DIRECTORY",
				fmt.Sprintf("%s exists and is not a folder.", outputDir),
			)
		}

		return nil
	}
	if !os.IsNotExist(err) {
		return automationError(
			"AUTOMATION_TEMPLATE_OUTPUT_FAILED",
			fmt.Sprintf("The output folder cannot be accessed: %v", err),
		)
	}
	if mkdirErr := os.MkdirAll(outputDir, 0o755); mkdirErr != nil {
		return automationError(
			"AUTOMATION_TEMPLATE_OUTPUT_FAILED",
			fmt.Sprintf("The output folder could not be created: %v", mkdirErr),
		)
	}

	return nil
}

func previewTemplateFailure(message, detailCode string, details map[string]any) models.PreviewAutomationTemplateResponse {
	return models.PreviewAutomationTemplateResponse{
		Success: false,
		Message: message,
		Rules:   []models.AutomationRule{},
		Error:   models.NewCanonicalJobError(detailCode, message, details),
	}
}

func installTemplateFailure(message, detailCode string, details map[string]any) models.InstallAutomationTemplateResponse {
	return models.InstallAutomationTemplateResponse{
		Success: false,
		Message: message,
		Rules:   []models.AutomationRule{},
		Error:   models.NewCanonicalJobError(detailCode, message, details),
	}
}
