package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeProtectFixture(t *testing.T, path string) {
	t.Helper()
	writeFormFixturePDF(t, path)
}

func TestEncryptPDFRequiresThePasswordAndKeepsPermissions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_protected.pdf")
	writeProtectFixture(t, input)

	opts := ProtectOptions{
		Mode:          ProtectModeEncrypt,
		UserPassword:  "open-sesame",
		OwnerPassword: "owner-key",
		Encryption:    ProtectEncryptionAES256,
		Permissions:   ProtectPermissions{Print: true},
	}
	outcome, encryptErr := EncryptPDF(context.Background(), input, output, opts)
	if encryptErr != nil {
		t.Fatalf("encrypt: %v", encryptErr)
	}
	if outcome.PageCount != 1 || !outcome.PasswordRequired {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.PermissionFlags["print"] != true || outcome.PermissionFlags["copy"] != false {
		t.Fatalf("permissions = %+v", outcome.PermissionFlags)
	}

	if _, plainErr := PageOpPageCount(output); plainErr == nil {
		t.Fatal("the encrypted output opened without a password")
	}
	pageCount, countErr := PageCountWithPassword(context.Background(), output, "open-sesame")
	if countErr != nil || pageCount != 1 {
		t.Fatalf("open with password: pages=%d err=%v", pageCount, countErr)
	}

	flags, permErr := readPDFPermissions(context.Background(), output, "open-sesame")
	if permErr != nil {
		t.Fatalf("read permissions: %v", permErr)
	}
	if !flags["print"] || flags["copy"] || flags["modify"] || flags["annotate"] {
		t.Fatalf("flags = %+v", flags)
	}
}

func TestEncryptPDFSupportsAES128(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_protected.pdf")
	writeProtectFixture(t, input)

	_, encryptErr := EncryptPDF(context.Background(), input, output, ProtectOptions{
		Mode:         ProtectModeEncrypt,
		UserPassword: "pw",
		Encryption:   ProtectEncryptionAES128,
		Permissions:  ProtectPermissions{Print: true, Copy: true, Modify: true, Annotate: true},
	})
	if encryptErr != nil {
		t.Fatalf("encrypt aes-128: %v", encryptErr)
	}
	if _, countErr := PageCountWithPassword(context.Background(), output, "pw"); countErr != nil {
		t.Fatalf("open aes-128: %v", countErr)
	}
}

func TestDecryptPDFRoundTrip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	encrypted := filepath.Join(dir, "doc_protected.pdf")
	decrypted := filepath.Join(dir, "doc_unlocked.pdf")
	writeProtectFixture(t, input)

	if _, encryptErr := EncryptPDF(context.Background(), input, encrypted, ProtectOptions{
		Mode:         ProtectModeEncrypt,
		UserPassword: "open-sesame",
		Encryption:   ProtectEncryptionAES256,
		Permissions:  ProtectPermissions{Print: true},
	}); encryptErr != nil {
		t.Fatalf("encrypt: %v", encryptErr)
	}

	outcome, decryptErr := DecryptPDF(context.Background(), encrypted, decrypted, ProtectOptions{
		Mode:         ProtectModeDecrypt,
		UserPassword: "open-sesame",
	})
	if decryptErr != nil {
		t.Fatalf("decrypt: %v", decryptErr)
	}
	if outcome.PageCount != 1 || outcome.PasswordRequired {
		t.Fatalf("outcome = %+v", outcome)
	}
	if _, plainErr := PageOpPageCount(decrypted); plainErr != nil {
		t.Fatalf("the decrypted output still needs a password: %v", plainErr)
	}
}

func TestDecryptPDFWrongPasswordIsTyped(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	encrypted := filepath.Join(dir, "doc_protected.pdf")
	decrypted := filepath.Join(dir, "doc_unlocked.pdf")
	writeProtectFixture(t, input)

	if _, encryptErr := EncryptPDF(context.Background(), input, encrypted, ProtectOptions{
		Mode:         ProtectModeEncrypt,
		UserPassword: "open-sesame",
		Encryption:   ProtectEncryptionAES256,
	}); encryptErr != nil {
		t.Fatalf("encrypt: %v", encryptErr)
	}

	_, decryptErr := DecryptPDF(context.Background(), encrypted, decrypted, ProtectOptions{
		Mode:         ProtectModeDecrypt,
		UserPassword: "wrong",
	})
	if decryptErr == nil || decryptErr.Code != ErrorCodeProtectWrongPassword {
		t.Fatalf("error = %+v, want %s", decryptErr, ErrorCodeProtectWrongPassword)
	}
	if _, statErr := os.Stat(decrypted); !os.IsNotExist(statErr) {
		t.Fatal("a wrong password wrote an output")
	}
}

func TestDecryptPDFRejectsUnencryptedInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeProtectFixture(t, input)

	_, err := DecryptPDF(context.Background(), input, filepath.Join(dir, "out.pdf"), ProtectOptions{
		Mode:         ProtectModeDecrypt,
		UserPassword: "x",
	})
	if err == nil || err.Code != ErrorCodeProtectNotEncrypted {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeProtectNotEncrypted)
	}
}

func TestSetPDFPermissionsKeepsThePassword(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	encrypted := filepath.Join(dir, "doc_protected.pdf")
	changed := filepath.Join(dir, "doc_permissions.pdf")
	writeProtectFixture(t, input)

	if _, encryptErr := EncryptPDF(context.Background(), input, encrypted, ProtectOptions{
		Mode:         ProtectModeEncrypt,
		UserPassword: "open-sesame",
		Encryption:   ProtectEncryptionAES256,
		Permissions:  ProtectPermissions{Print: true},
	}); encryptErr != nil {
		t.Fatalf("encrypt: %v", encryptErr)
	}

	outcome, permErr := SetPDFPermissions(context.Background(), encrypted, changed, ProtectOptions{
		Mode:          ProtectModePermissions,
		UserPassword:  "open-sesame",
		OwnerPassword: "open-sesame",
		Permissions:   ProtectPermissions{Copy: true, Annotate: true},
	})
	if permErr != nil {
		t.Fatalf("set permissions: %v", permErr)
	}
	if outcome.PermissionFlags["print"] || !outcome.PermissionFlags["copy"] || !outcome.PermissionFlags["annotate"] {
		t.Fatalf("flags = %+v", outcome.PermissionFlags)
	}
	if !outcome.PasswordRequired {
		t.Fatal("changing permissions dropped the password requirement")
	}
	if _, plainErr := PageOpPageCount(changed); plainErr == nil {
		t.Fatal("the permission change removed the encryption")
	}
}

func TestSetPDFPermissionsRejectsUnencryptedInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeProtectFixture(t, input)

	_, err := SetPDFPermissions(context.Background(), input, filepath.Join(dir, "out.pdf"), ProtectOptions{
		Mode:          ProtectModePermissions,
		OwnerPassword: "x",
		Permissions:   ProtectPermissions{Copy: true},
	})
	if err == nil || err.Code != ErrorCodeProtectNotEncrypted {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeProtectNotEncrypted)
	}
}

func TestValidateProtectOptions(t *testing.T) {
	cases := []struct {
		name string
		opts ProtectOptions
		code string
	}{
		{name: "mode", opts: ProtectOptions{Mode: "nope", UserPassword: "x"}, code: ErrorCodeProtectModeInvalid},
		{name: "encryption", opts: ProtectOptions{Mode: ProtectModeEncrypt, UserPassword: "x", Encryption: "rc4"}, code: ErrorCodeProtectEncryptionInvalid},
		{name: "missing password", opts: ProtectOptions{Mode: ProtectModeEncrypt}, code: ErrorCodeProtectPasswordRequired},
		{name: "long password", opts: ProtectOptions{Mode: ProtectModeEncrypt, UserPassword: string(make([]byte, ProtectMaxPasswordBytes+1))}, code: ErrorCodeProtectPasswordInvalid},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := ValidateProtectOptions(testCase.opts)
			if err == nil || err.Code != testCase.code {
				t.Fatalf("error = %+v, want %s", err, testCase.code)
			}
		})
	}
}
