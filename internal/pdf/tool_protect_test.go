package pdf

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
)

const protectSentinelPassword = "sentinel-Pa55word-do-not-leak"

func protectToolRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		Mode:       mode,
		ToolID:     ToolIDPDFProtect,
		InputPaths: inputs,
		Options:    options,
	}
}

func TestProtectPlanEncryptResolvesOutputAndRedactsPassword(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writePDFFormFixture(t, input)

	tool := NewProtectTool()
	plan, planErr := tool.Plan(context.Background(), protectToolRequest("single", []string{input}, map[string]any{
		"mode":          "encrypt",
		"userPassword":  protectSentinelPassword,
		"ownerPassword": "owner-" + protectSentinelPassword,
		"encryption":    "aes-256",
		"permissions":   map[string]any{"print": true},
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	wantPath := filepath.Join(dir, "doc_protected.pdf")
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if plan.EffectiveOptions["mode"] != "encrypt" || plan.EffectiveOptions["encryption"] != "aes-256" {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}

	payload, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}
	if strings.Contains(string(payload), protectSentinelPassword) {
		t.Fatalf("the plan leaked the password: %s", payload)
	}
}

func TestProtectExecuteEncryptAndDecryptRoundTrip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writePDFFormFixture(t, input)

	tool := NewProtectTool()
	encryptRequest := protectToolRequest("single", []string{input}, map[string]any{
		"mode":         "encrypt",
		"userPassword": protectSentinelPassword,
		"encryption":   "aes-256",
		"permissions":  map[string]any{"print": true, "copy": false},
	})
	encryptPlan, planErr := tool.Plan(context.Background(), encryptRequest)
	if planErr != nil {
		t.Fatalf("encrypt plan: %v", planErr)
	}
	item, execErr := tool.ExecuteSingle(context.Background(), encryptRequest)
	if execErr != nil {
		t.Fatalf("encrypt: %v", execErr)
	}
	if !item.Success {
		t.Fatalf("encrypt item failed: %+v", item)
	}
	for key, value := range item.Details {
		if text, ok := value.(string); ok && strings.Contains(text, protectSentinelPassword) {
			t.Fatalf("result detail %q leaked the password", key)
		}
	}
	if strings.Contains(string(mustJSON(t, item)), protectSentinelPassword) {
		t.Fatal("the result item leaked the password")
	}

	encrypted := encryptPlan.Outputs[0].OutputPath
	if _, plainErr := engine.PageOpPageCount(encrypted); plainErr == nil {
		t.Fatal("the encrypted output opened without a password")
	}
	if _, countErr := engine.PageCountWithPassword(context.Background(), encrypted, protectSentinelPassword); countErr != nil {
		t.Fatalf("open with password: %v", countErr)
	}

	decryptRequest := protectToolRequest("single", []string{encrypted}, map[string]any{
		"mode":         "decrypt",
		"userPassword": protectSentinelPassword,
	})
	decryptPlan, planErr := tool.Plan(context.Background(), decryptRequest)
	if planErr != nil {
		t.Fatalf("decrypt plan: %v", planErr)
	}
	if decryptPlan.Outputs[0].OutputPath != filepath.Join(dir, "doc_protected_unlocked.pdf") {
		t.Fatalf("decrypt output = %q", decryptPlan.Outputs[0].OutputPath)
	}
	if _, execErr := tool.ExecuteSingle(context.Background(), decryptRequest); execErr != nil {
		t.Fatalf("decrypt: %v", execErr)
	}
	if _, plainErr := engine.PageOpPageCount(decryptPlan.Outputs[0].OutputPath); plainErr != nil {
		t.Fatalf("the decrypted output still needs a password: %v", plainErr)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return payload
}

func TestProtectWrongPasswordIsTyped(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	encrypted := filepath.Join(dir, "doc_protected.pdf")
	writePDFFormFixture(t, input)

	if _, encryptErr := engine.EncryptPDF(context.Background(), input, encrypted, engine.ProtectOptions{
		Mode:         engine.ProtectModeEncrypt,
		UserPassword: protectSentinelPassword,
		Encryption:   engine.ProtectEncryptionAES256,
	}); encryptErr != nil {
		t.Fatalf("encrypt fixture: %v", encryptErr)
	}

	tool := NewProtectTool()
	_, planErr := tool.Plan(context.Background(), protectToolRequest("single", []string{encrypted}, map[string]any{
		"mode":         "decrypt",
		"userPassword": "wrong",
	}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeProtectWrongPassword {
		t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeProtectWrongPassword)
	}
}

func TestProtectPlanRejectsUnencryptedDecryptAndMissingPassword(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writePDFFormFixture(t, input)

	tool := NewProtectTool()
	_, decryptErr := tool.Plan(context.Background(), protectToolRequest("single", []string{input}, map[string]any{
		"mode":         "decrypt",
		"userPassword": "x",
	}))
	if decryptErr == nil || decryptErr.DetailCode != engine.ErrorCodeProtectNotEncrypted {
		t.Fatalf("decrypt error = %+v", decryptErr)
	}

	_, passwordErr := tool.Plan(context.Background(), protectToolRequest("single", []string{input}, map[string]any{
		"mode": "encrypt",
	}))
	if passwordErr == nil || passwordErr.DetailCode != engine.ErrorCodeProtectPasswordRequired {
		t.Fatalf("password error = %+v", passwordErr)
	}
}

func TestProtectPermissionsOnlyMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	encrypted := filepath.Join(dir, "doc_protected.pdf")
	writePDFFormFixture(t, input)

	if _, encryptErr := engine.EncryptPDF(context.Background(), input, encrypted, engine.ProtectOptions{
		Mode:         engine.ProtectModeEncrypt,
		UserPassword: protectSentinelPassword,
		Encryption:   engine.ProtectEncryptionAES256,
		Permissions:  engine.ProtectPermissions{Print: true},
	}); encryptErr != nil {
		t.Fatalf("encrypt fixture: %v", encryptErr)
	}

	tool := NewProtectTool()
	request := protectToolRequest("single", []string{encrypted}, map[string]any{
		"mode":          "permissions",
		"userPassword":  protectSentinelPassword,
		"ownerPassword": protectSentinelPassword,
		"permissions":   map[string]any{"copy": true, "annotate": true},
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	item, execErr := tool.ExecuteSingle(context.Background(), request)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success {
		t.Fatalf("item failed: %+v", item)
	}

	flags, permErr := engine.PDFPermissions(context.Background(), plan.Outputs[0].OutputPath, protectSentinelPassword)
	if permErr != nil {
		t.Fatalf("read permissions: %v", permErr)
	}
	mapped := engine.PermissionFlagsToMap(flags)
	if mapped["print"] || !mapped["copy"] || !mapped["annotate"] {
		t.Fatalf("permissions = %+v", mapped)
	}
	if _, plainErr := engine.PageOpPageCount(plan.Outputs[0].OutputPath); plainErr == nil {
		t.Fatal("the permission change removed the encryption")
	}
}

func TestProtectRejectsUnknownPermissionKey(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writePDFFormFixture(t, input)

	tool := NewProtectTool()
	_, planErr := tool.Plan(context.Background(), protectToolRequest("single", []string{input}, map[string]any{
		"mode":         "encrypt",
		"userPassword": "x",
		"permissions":  map[string]any{"sign": true},
	}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeProtectPermissionsBad {
		t.Fatalf("plan error = %+v", planErr)
	}
}

func TestProtectDetailsNeverContainPasswords(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writePDFFormFixture(t, input)

	tool := NewProtectTool()
	request := protectToolRequest("single", []string{input}, map[string]any{
		"mode":         "encrypt",
		"userPassword": protectSentinelPassword,
	})
	item, execErr := tool.ExecuteSingle(context.Background(), request)
	if execErr != nil {
		t.Fatalf("encrypt: %v", execErr)
	}
	payload := string(mustJSON(t, item))
	if strings.Contains(payload, protectSentinelPassword) {
		t.Fatalf("result item leaked the password: %s", payload)
	}

	if _, statErr := os.Stat(filepath.Join(dir, "doc_protected.pdf")); statErr != nil {
		t.Fatalf("output missing: %v", statErr)
	}
}
