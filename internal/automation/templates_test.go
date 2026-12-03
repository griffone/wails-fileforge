package automation

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func newTemplateTestService(t *testing.T) (*Service, *Store, *fakeRecipeRunner) {
	t.Helper()

	runner := newFakeRecipeRunner()
	runner.recipes = []models.Recipe{
		{
			ID:               recipeIDScanToPDF,
			Name:             "Scan to PDF",
			AcceptExtensions: []string{"png", "jpg", "jpeg", "tif", "tiff"},
		},
		{
			ID:               recipeIDCleanScan,
			Name:             "Clean scan",
			AcceptExtensions: []string{"pdf"},
		},
	}

	service, store := newTestService(t, runner, nil)

	return service, store, runner
}

func TestScannedDocumentsTemplateFactory(t *testing.T) {
	template := templateByID(TemplateIDScannedDocuments)
	if template == nil {
		t.Fatal("expected the scanned documents template")
	}

	folder := filepath.Join(t.TempDir(), "inbox")
	rules := template.buildRules(folder, nil)
	if len(rules) != 2 {
		t.Fatalf("expected two rules, got %+v", rules)
	}

	images := rules[0]
	if images.Name != "Scanned images" || images.RecipeID != recipeIDScanToPDF {
		t.Fatalf("unexpected images rule: %+v", images)
	}
	if images.Enabled || images.Recursive || images.DeleteSource {
		t.Fatalf("expected a disabled, non-recursive rule that keeps the source: %+v", images)
	}
	if images.OutputDir != filepath.Join(folder, "scanned") {
		t.Fatalf("expected the scanned output folder, got %q", images.OutputDir)
	}
	if got := strings.Join(images.Extensions, ","); got != "png,jpg,jpeg,tif,tiff" {
		t.Fatalf("unexpected image extensions: %q", got)
	}

	pdfs := rules[1]
	if pdfs.Name != "Scanned PDFs" || pdfs.RecipeID != recipeIDCleanScan {
		t.Fatalf("unexpected PDF rule: %+v", pdfs)
	}
	if got := strings.Join(pdfs.Extensions, ","); got != "pdf" {
		t.Fatalf("unexpected PDF extensions: %q", got)
	}

	localized := template.buildRules(folder, []string{"Imágenes escaneadas", "PDF escaneados"})
	if localized[0].Name != "Imágenes escaneadas" || localized[1].Name != "PDF escaneados" {
		t.Fatalf("expected localized names, got %+v", localized)
	}
}

func TestListTemplatesReturnsTheCatalog(t *testing.T) {
	service, _, _ := newTemplateTestService(t)

	response := service.ListTemplates()
	if !response.Success || len(response.Templates) != 1 {
		t.Fatalf("unexpected template list: %+v", response)
	}

	template := response.Templates[0]
	if template.ID != TemplateIDScannedDocuments || template.Name != "Scanned documents" {
		t.Fatalf("unexpected template: %+v", template)
	}
	if len(template.Rules) != 2 {
		t.Fatalf("expected two rule descriptors, got %+v", template.Rules)
	}
}

func TestInstallTemplateCreatesTwoDisabledRules(t *testing.T) {
	service, store, _ := newTemplateTestService(t)

	folder := t.TempDir()
	preview := service.PreviewTemplate(models.AutomationTemplateInstallRequest{
		TemplateID: TemplateIDScannedDocuments,
		Folder:     folder,
	})
	if !preview.Success || len(preview.Rules) != 2 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if preview.Rules[0].Name != "Scanned images" || preview.Rules[1].Name != "Scanned PDFs" {
		t.Fatalf("unexpected preview names: %+v", preview.Rules)
	}

	response := service.InstallTemplate(models.AutomationTemplateInstallRequest{
		TemplateID: TemplateIDScannedDocuments,
		Folder:     folder,
	})
	if !response.Success || len(response.Rules) != 2 {
		t.Fatalf("unexpected install: %+v", response)
	}

	for _, rule := range response.Rules {
		if rule.Enabled {
			t.Fatalf("template rules must be installed disabled: %+v", rule)
		}
		if rule.WatchDir != filepath.Clean(folder) {
			t.Fatalf("expected watch folder %q, got %q", folder, rule.WatchDir)
		}
		if rule.OutputDir != filepath.Join(folder, "scanned") {
			t.Fatalf("unexpected output folder: %q", rule.OutputDir)
		}
		if rule.DeleteSource {
			t.Fatalf("template rules must keep the source: %+v", rule)
		}
	}

	if info, err := os.Stat(filepath.Join(folder, "scanned")); err != nil || !info.IsDir() {
		t.Fatalf("expected the scanned output folder to exist, info=%v err=%v", info, err)
	}
	if stored := store.List(); len(stored) != 2 {
		t.Fatalf("expected two stored rules, got %+v", stored)
	}
}

func TestInstallTemplateSuffixesNamesOnSecondInstall(t *testing.T) {
	service, store, _ := newTemplateTestService(t)
	folder := t.TempDir()

	first := service.InstallTemplate(models.AutomationTemplateInstallRequest{
		TemplateID: TemplateIDScannedDocuments,
		Folder:     folder,
	})
	if !first.Success {
		t.Fatalf("first install failed: %+v", first)
	}

	second := service.InstallTemplate(models.AutomationTemplateInstallRequest{
		TemplateID: TemplateIDScannedDocuments,
		Folder:     folder,
	})
	if !second.Success || len(second.Rules) != 2 {
		t.Fatalf("second install failed: %+v", second)
	}
	if second.Rules[0].Name != "Scanned images (2)" || second.Rules[1].Name != "Scanned PDFs (2)" {
		t.Fatalf("expected suffixed names, got %+v", second.Rules)
	}

	stored := store.List()
	if len(stored) != 4 {
		t.Fatalf("expected four rules after two installs, got %+v", stored)
	}
	names := make(map[string]struct{}, len(stored))
	for _, rule := range stored {
		key := strings.ToLower(rule.Name)
		if _, exists := names[key]; exists {
			t.Fatalf("duplicate rule name %q after two installs", rule.Name)
		}
		names[key] = struct{}{}
	}
}

func TestInstallTemplateRefusesInvalidFolder(t *testing.T) {
	service, store, _ := newTemplateTestService(t)

	filePath := filepath.Join(t.TempDir(), "not-a-folder.txt")
	if err := os.WriteFile(filePath, []byte("file"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	cases := []struct {
		name       string
		folder     string
		wantDetail string
	}{
		{name: "missing folder", folder: filepath.Join(t.TempDir(), "missing"), wantDetail: "AUTOMATION_TEMPLATE_FOLDER_MISSING"},
		{name: "folder is a file", folder: filePath, wantDetail: "AUTOMATION_TEMPLATE_FOLDER_NOT_DIRECTORY"},
		{name: "no folder", folder: "   ", wantDetail: "AUTOMATION_TEMPLATE_FOLDER_REQUIRED"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			response := service.InstallTemplate(models.AutomationTemplateInstallRequest{
				TemplateID: TemplateIDScannedDocuments,
				Folder:     testCase.folder,
			})
			if response.Success || response.Error == nil {
				t.Fatalf("expected a typed refusal, got %+v", response)
			}
			if response.Error.DetailCode != testCase.wantDetail {
				t.Fatalf("expected %q, got %q (%s)", testCase.wantDetail, response.Error.DetailCode, response.Error.Message)
			}
		})
	}

	if stored := store.List(); len(stored) != 0 {
		t.Fatalf("a refused install must not store rules, got %+v", stored)
	}
}

func TestInstallTemplateRefusesReadOnlyFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only folder probe cannot fail as root")
	}

	service, _, _ := newTemplateTestService(t)
	folder := t.TempDir()
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatalf("make folder read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })

	response := service.InstallTemplate(models.AutomationTemplateInstallRequest{
		TemplateID: TemplateIDScannedDocuments,
		Folder:     folder,
	})
	if response.Success || response.Error == nil {
		t.Fatalf("expected a writable refusal, got %+v", response)
	}
	if response.Error.DetailCode != "AUTOMATION_TEMPLATE_FOLDER_NOT_WRITABLE" {
		t.Fatalf("expected AUTOMATION_TEMPLATE_FOLDER_NOT_WRITABLE, got %q", response.Error.DetailCode)
	}
}

func TestInstallTemplateWarnsAboutMissingOCRAndBlocksEnable(t *testing.T) {
	service, _, _ := newTemplateTestService(t)
	service.content.lookPath = func(string) (string, error) {
		return "", exec.ErrNotFound
	}

	folder := t.TempDir()
	response := service.InstallTemplate(models.AutomationTemplateInstallRequest{
		TemplateID: TemplateIDScannedDocuments,
		Folder:     folder,
	})
	if !response.Success || len(response.Rules) != 2 {
		t.Fatalf("expected the install to succeed with warnings, got %+v", response)
	}
	if len(response.Warnings) == 0 || !strings.Contains(strings.ToLower(response.Warnings[0]), "tesseract") {
		t.Fatalf("expected a tesseract warning, got %+v", response.Warnings)
	}

	imagesRule := response.Rules[0]
	if imagesRule.Enabled {
		t.Fatalf("the rule must stay disabled: %+v", imagesRule)
	}

	enabled := service.SetRuleEnabled(imagesRule.ID, true)
	if enabled.Success || enabled.Error == nil {
		t.Fatalf("expected enabling to be blocked, got %+v", enabled)
	}
	if enabled.Error.DetailCode != "AUTOMATION_DEPENDENCY_MISSING" {
		t.Fatalf("expected AUTOMATION_DEPENDENCY_MISSING, got %q", enabled.Error.DetailCode)
	}
}

func TestInstallTemplateRejectsUnknownTemplate(t *testing.T) {
	service, _, _ := newTemplateTestService(t)

	response := service.InstallTemplate(models.AutomationTemplateInstallRequest{
		TemplateID: "missing-template",
		Folder:     t.TempDir(),
	})
	if response.Success || response.Error == nil {
		t.Fatalf("expected an unknown-template refusal, got %+v", response)
	}
	if response.Error.DetailCode != "AUTOMATION_TEMPLATE_NOT_FOUND" {
		t.Fatalf("expected AUTOMATION_TEMPLATE_NOT_FOUND, got %q", response.Error.DetailCode)
	}
}
