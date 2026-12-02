package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// PDF security: encryption, decryption and permission flags through pdfcpu.
// Passwords live in memory only: the plan's effective options, error details,
// result items and history never carry them. Tests assert that with a sentinel.
//
// Permissions are PDF flags. A conforming reader honours them; FileForge cannot
// prove a specific reader does, so the UI and docs say "readers should honour".

const (
	ProtectModeEncrypt     = "encrypt"
	ProtectModeDecrypt     = "decrypt"
	ProtectModePermissions = "permissions"

	ProtectEncryptionAES128 = "aes-128"
	ProtectEncryptionAES256 = "aes-256"

	ProtectMaxPasswordBytes = 127
	ProtectMaxPageCount     = 2000
)

const (
	ErrorCodeProtectModeInvalid       = "PDF_PROTECT_MODE_INVALID"
	ErrorCodeProtectEncryptionInvalid = "PDF_PROTECT_ENCRYPTION_INVALID"
	ErrorCodeProtectPasswordRequired  = "PDF_PROTECT_PASSWORD_REQUIRED"
	ErrorCodeProtectPasswordInvalid   = "PDF_PROTECT_PASSWORD_INVALID"
	ErrorCodeProtectWrongPassword     = "PDF_PROTECT_WRONG_PASSWORD"
	ErrorCodeProtectNotEncrypted      = "PDF_PROTECT_NOT_ENCRYPTED"
	ErrorCodeProtectPermissionsBad    = "PDF_PROTECT_PERMISSIONS_INVALID"
	ErrorCodeProtectPageLimit         = "PDF_PROTECT_PAGE_LIMIT"
	ErrorCodeProtectFailed            = "PDF_PROTECT_FAILED"
	ErrorCodeProtectVerifyFailed      = "PDF_PROTECT_VERIFY_FAILED"
	ErrorCodeProtectMissingResult     = "PDF_PROTECT_EXECUTION_MISSING_RESULT"
)

// ProtectPermissions is the user-facing permission set. The zero value denies
// everything; the tool defaults to allowing all four.
type ProtectPermissions struct {
	Print    bool `json:"print"`
	Copy     bool `json:"copy"`
	Modify   bool `json:"modify"`
	Annotate bool `json:"annotate"`
}

// ProtectOptions is one validated protect request.
type ProtectOptions struct {
	Mode          string
	UserPassword  string
	OwnerPassword string
	Encryption    string
	Permissions   ProtectPermissions
}

// ProtectOutcome reports what the written document actually is.
type ProtectOutcome struct {
	PageCount        int
	Encryption       string
	PermissionFlags  map[string]bool
	PasswordRequired bool
}

// permissionMask isolates the four user-facing permission bits from the
// reserved bits pdfcpu writes into /P.
const permissionMask = int(model.PermissionPrintRev2) |
	int(model.PermissionPrintRev3) |
	int(model.PermissionExtract) |
	int(model.PermissionExtractRev3) |
	int(model.PermissionModify) |
	int(model.PermissionModAnnFillForm)

// PermissionFlagsFor maps the four checkboxes to pdfcpu's permission set.
func PermissionFlagsFor(permissions ProtectPermissions) model.PermissionFlags {
	flags := model.PermissionsNone
	if permissions.Print {
		flags += model.PermissionPrintRev2 + model.PermissionPrintRev3
	}
	if permissions.Copy {
		flags += model.PermissionExtract + model.PermissionExtractRev3
	}
	if permissions.Modify {
		flags += model.PermissionModify
	}
	if permissions.Annotate {
		flags += model.PermissionModAnnFillForm
	}

	return flags
}

// PermissionFlagsToMap reads the four bits back out of a /P value.
func PermissionFlagsToMap(value int) map[string]bool {
	return map[string]bool{
		"print":    value&int(model.PermissionPrintRev2) != 0 || value&int(model.PermissionPrintRev3) != 0,
		"copy":     value&int(model.PermissionExtract) != 0 || value&int(model.PermissionExtractRev3) != 0,
		"modify":   value&int(model.PermissionModify) != 0,
		"annotate": value&int(model.PermissionModAnnFillForm) != 0,
	}
}

// ValidateProtectOptions checks every mode-independent rule without touching a
// file. An unknown mode or encryption level is a typed validation error.
func ValidateProtectOptions(opts ProtectOptions) *PageOpError {
	switch opts.Mode {
	case ProtectModeEncrypt, ProtectModeDecrypt, ProtectModePermissions:
	default:
		return &PageOpError{
			Code:    ErrorCodeProtectModeInvalid,
			Message: "mode must be encrypt, decrypt or permissions",
		}
	}

	switch opts.Encryption {
	case "", ProtectEncryptionAES128, ProtectEncryptionAES256:
	default:
		return &PageOpError{
			Code:    ErrorCodeProtectEncryptionInvalid,
			Message: "encryption must be aes-128 or aes-256",
			Details: map[string]any{"encryption": opts.Encryption},
		}
	}

	if opts.Mode == ProtectModeEncrypt || opts.Mode == ProtectModeDecrypt {
		if opts.UserPassword == "" {
			return &PageOpError{
				Code:    ErrorCodeProtectPasswordRequired,
				Message: "a user password is required to encrypt or decrypt",
			}
		}
	}
	if opts.Mode == ProtectModePermissions && opts.OwnerPassword == "" {
		return &PageOpError{
			Code:    ErrorCodeProtectPasswordRequired,
			Message: "the current owner password is required to change permissions",
		}
	}
	if len(opts.UserPassword) > ProtectMaxPasswordBytes {
		return &PageOpError{
			Code:    ErrorCodeProtectPasswordInvalid,
			Message: fmt.Sprintf("the user password must be at most %d bytes", ProtectMaxPasswordBytes),
		}
	}
	if len(opts.OwnerPassword) > ProtectMaxPasswordBytes {
		return &PageOpError{
			Code:    ErrorCodeProtectPasswordInvalid,
			Message: fmt.Sprintf("the owner password must be at most %d bytes", ProtectMaxPasswordBytes),
		}
	}

	return nil
}

func protectKeyLength(encryption string) int {
	if encryption == ProtectEncryptionAES128 {
		return 128
	}

	return 256
}

// EncryptPDF writes an AES-encrypted copy of inputPath. A non-empty user
// password is mandatory; an empty owner password defaults to the user password.
func EncryptPDF(ctx context.Context, inputPath, outputPath string, opts ProtectOptions) (ProtectOutcome, *PageOpError) {
	outcome := ProtectOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("encrypt canceled", err)
	}
	if optionErr := ValidateProtectOptions(opts); optionErr != nil {
		return outcome, optionErr
	}
	if opts.Mode != ProtectModeEncrypt {
		return outcome, &PageOpError{Code: ErrorCodeProtectModeInvalid, Message: "mode must be encrypt"}
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	pageCount, countErr := PageCountWithPassword(ctx, inputPath, opts.UserPassword)
	if countErr != nil {
		return outcome, countErr
	}
	if pageCount > ProtectMaxPageCount {
		return outcome, protectPageLimitError(inputPath, pageCount)
	}

	ownerPassword := opts.OwnerPassword
	if ownerPassword == "" {
		ownerPassword = opts.UserPassword
	}
	conf := model.NewAESConfiguration(opts.UserPassword, ownerPassword, protectKeyLength(opts.Encryption))
	conf.Permissions = PermissionFlagsFor(opts.Permissions)

	if err := api.EncryptFile(pdfCPUContext(ctx), inputPath, outputPath, conf); err != nil {
		_ = os.Remove(outputPath)
		return outcome, mapProtectOpenError(inputPath, err)
	}

	if verifyErr := verifyEncryptedOutput(ctx, outputPath, opts, pageCount); verifyErr != nil {
		_ = os.Remove(outputPath)
		return outcome, verifyErr
	}

	outcome.PageCount = pageCount
	outcome.Encryption = normalizedEncryption(opts.Encryption)
	outcome.PermissionFlags = PermissionFlagsToMap(int(PermissionFlagsFor(opts.Permissions)))
	outcome.PasswordRequired = true

	return outcome, nil
}

// DecryptPDF removes the encryption when the user password is correct.
func DecryptPDF(ctx context.Context, inputPath, outputPath string, opts ProtectOptions) (ProtectOutcome, *PageOpError) {
	outcome := ProtectOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("decrypt canceled", err)
	}
	if optionErr := ValidateProtectOptions(opts); optionErr != nil {
		return outcome, optionErr
	}
	if opts.Mode != ProtectModeDecrypt {
		return outcome, &PageOpError{Code: ErrorCodeProtectModeInvalid, Message: "mode must be decrypt"}
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	if _, statErr := os.Stat(inputPath); statErr != nil {
		return outcome, &PageOpError{Code: ErrorCodeInvalidInputPDF, Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(inputPath)), Cause: statErr}
	}
	if plainErr := probeUnencrypted(inputPath); plainErr == nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeProtectNotEncrypted,
			Message: fmt.Sprintf("%s is not encrypted; there is nothing to remove", filepath.Base(inputPath)),
		}
	}

	pageCount, countErr := PageCountWithPassword(ctx, inputPath, opts.UserPassword)
	if countErr != nil {
		return outcome, countErr
	}
	if pageCount > ProtectMaxPageCount {
		return outcome, protectPageLimitError(inputPath, pageCount)
	}

	conf := model.NewDefaultConfiguration()
	conf.UserPW = opts.UserPassword
	if err := api.DecryptFile(pdfCPUContext(ctx), inputPath, outputPath, conf); err != nil {
		_ = os.Remove(outputPath)
		return outcome, mapProtectOpenError(inputPath, err)
	}

	verifiedPages, verifyErr := PageOpPageCount(outputPath)
	if verifyErr != nil || verifiedPages != pageCount {
		_ = os.Remove(outputPath)
		return outcome, &PageOpError{
			Code:    ErrorCodeProtectVerifyFailed,
			Message: fmt.Sprintf("the decrypted PDF could not be read back: %s", filepath.Base(outputPath)),
			Cause:   errorOrNil(verifyErr),
			Details: map[string]any{"expected": pageCount, "actual": verifiedPages},
		}
	}
	if plainErr := probeUnencrypted(outputPath); plainErr != nil {
		_ = os.Remove(outputPath)
		return outcome, &PageOpError{
			Code:    ErrorCodeProtectVerifyFailed,
			Message: fmt.Sprintf("the output is still encrypted: %s", filepath.Base(outputPath)),
		}
	}

	outcome.PageCount = pageCount
	outcome.PasswordRequired = false

	return outcome, nil
}

// SetPDFPermissions rewrites the permission flags of an already encrypted PDF.
// The passwords do not change.
func SetPDFPermissions(ctx context.Context, inputPath, outputPath string, opts ProtectOptions) (ProtectOutcome, *PageOpError) {
	outcome := ProtectOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("permissions canceled", err)
	}
	if optionErr := ValidateProtectOptions(opts); optionErr != nil {
		return outcome, optionErr
	}
	if opts.Mode != ProtectModePermissions {
		return outcome, &PageOpError{Code: ErrorCodeProtectModeInvalid, Message: "mode must be permissions"}
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	if plainErr := probeUnencrypted(inputPath); plainErr == nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeProtectNotEncrypted,
			Message: fmt.Sprintf("%s is not encrypted; encrypt it first to apply permissions", filepath.Base(inputPath)),
		}
	}

	pageCount, countErr := PageCountWithPassword(ctx, inputPath, opts.OwnerPassword)
	if countErr != nil {
		return outcome, countErr
	}
	if pageCount > ProtectMaxPageCount {
		return outcome, protectPageLimitError(inputPath, pageCount)
	}

	conf := model.NewDefaultConfiguration()
	conf.UserPW = opts.UserPassword
	conf.OwnerPW = opts.OwnerPassword
	conf.Permissions = PermissionFlagsFor(opts.Permissions)

	if err := api.SetPermissionsFile(pdfCPUContext(ctx), inputPath, outputPath, conf); err != nil {
		_ = os.Remove(outputPath)
		return outcome, mapProtectOpenError(inputPath, err)
	}

	openPassword := opts.UserPassword
	if openPassword == "" {
		openPassword = opts.OwnerPassword
	}
	flags, verifyErr := readPDFPermissions(ctx, outputPath, openPassword)
	if verifyErr != nil {
		_ = os.Remove(outputPath)
		return outcome, verifyErr
	}
	expected := PermissionFlagsToMap(int(PermissionFlagsFor(opts.Permissions)))
	if flags["print"] != expected["print"] || flags["copy"] != expected["copy"] ||
		flags["modify"] != expected["modify"] || flags["annotate"] != expected["annotate"] {
		_ = os.Remove(outputPath)
		return outcome, &PageOpError{
			Code:    ErrorCodeProtectVerifyFailed,
			Message: "the written permission flags do not match the request",
			Details: map[string]any{"expected": expected, "actual": flags},
		}
	}
	if plainErr := probeUnencrypted(outputPath); plainErr == nil {
		_ = os.Remove(outputPath)
		return outcome, &PageOpError{
			Code:    ErrorCodeProtectVerifyFailed,
			Message: "changing permissions removed the encryption",
		}
	}

	outcome.PageCount = pageCount
	outcome.PermissionFlags = flags
	outcome.PasswordRequired = true

	return outcome, nil
}

// PageCountWithPassword opens inputPath with userPassword. A wrong or missing
// password is a typed error, never a silent pass-through.
func PageCountWithPassword(ctx context.Context, inputPath, userPassword string) (int, *PageOpError) {
	file, err := os.Open(inputPath)
	if err != nil {
		return 0, &PageOpError{Code: ErrorCodeInvalidInputPDF, Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(inputPath)), Cause: err}
	}
	defer func() { _ = file.Close() }()

	conf := model.NewDefaultConfiguration()
	conf.UserPW = userPassword
	readCtx, readErr := api.ReadContext(pdfCPUContext(ctx), file, conf)
	if readErr != nil {
		return 0, mapProtectOpenError(inputPath, readErr)
	}
	if validateErr := api.ValidateContext(pdfCPUContext(ctx), readCtx); validateErr != nil {
		return 0, mapProtectOpenError(inputPath, validateErr)
	}
	if readCtx == nil || readCtx.PageCount < 1 {
		return 0, &PageOpError{Code: ErrorCodeInvalidInputPDF, Message: fmt.Sprintf("the PDF has no pages: %s", filepath.Base(inputPath))}
	}

	return readCtx.PageCount, nil
}

// PDFPermissions reads the user permission bits with userPassword.
func PDFPermissions(ctx context.Context, inputPath, userPassword string) (int, *PageOpError) {
	file, err := os.Open(inputPath)
	if err != nil {
		return 0, &PageOpError{Code: ErrorCodeInvalidInputPDF, Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(inputPath)), Cause: err}
	}
	defer func() { _ = file.Close() }()

	conf := model.NewDefaultConfiguration()
	conf.UserPW = userPassword
	value, err := api.Permissions(pdfCPUContext(ctx), file, conf)
	if err != nil {
		return 0, mapProtectOpenError(inputPath, err)
	}

	return value, nil
}

func readPDFPermissions(ctx context.Context, inputPath, userPassword string) (map[string]bool, *PageOpError) {
	value, permErr := PDFPermissions(ctx, inputPath, userPassword)
	if permErr != nil {
		return nil, permErr
	}

	return PermissionFlagsToMap(value), nil
}

// probeUnencrypted reports nil when the document opens without a password.
func probeUnencrypted(inputPath string) *PageOpError {
	_, err := PageOpPageCount(inputPath)

	return err
}

func verifyEncryptedOutput(ctx context.Context, outputPath string, opts ProtectOptions, wantPages int) *PageOpError {
	if probeErr := probeUnencrypted(outputPath); probeErr == nil {
		return &PageOpError{
			Code:    ErrorCodeProtectVerifyFailed,
			Message: "the encrypted output opened without a password",
		}
	}

	pageCount, countErr := PageCountWithPassword(ctx, outputPath, opts.UserPassword)
	if countErr != nil {
		if countErr.Code == ErrorCodeProtectWrongPassword {
			return &PageOpError{
				Code:    ErrorCodeProtectVerifyFailed,
				Message: "the user password does not open the encrypted output",
				Cause:   countErr,
			}
		}
		return countErr
	}
	if pageCount != wantPages {
		return &PageOpError{
			Code:    ErrorCodeProtectVerifyFailed,
			Message: fmt.Sprintf("the encrypted output has %d pages; expected %d", pageCount, wantPages),
			Details: map[string]any{"expected": wantPages, "actual": pageCount},
		}
	}

	flags, permErr := readPDFPermissions(ctx, outputPath, opts.UserPassword)
	if permErr != nil {
		return permErr
	}
	expected := PermissionFlagsToMap(int(PermissionFlagsFor(opts.Permissions)))
	if flags["print"] != expected["print"] || flags["copy"] != expected["copy"] ||
		flags["modify"] != expected["modify"] || flags["annotate"] != expected["annotate"] {
		return &PageOpError{
			Code:    ErrorCodeProtectVerifyFailed,
			Message: "the written permission flags do not match the request",
			Details: map[string]any{"expected": expected, "actual": flags},
		}
	}

	return nil
}

func mapProtectOpenError(inputPath string, err error) *PageOpError {
	if errors.Is(err, pdfcpu.ErrWrongPassword) || strings.Contains(strings.ToLower(err.Error()), "correct password") {
		return &PageOpError{
			Code:    ErrorCodeProtectWrongPassword,
			Message: fmt.Sprintf("the password does not open %s", filepath.Base(inputPath)),
			Cause:   err,
		}
	}
	if pageOpErrorIsProtected(err) {
		return &PageOpError{
			Code:    ErrorCodeProtectPasswordRequired,
			Message: fmt.Sprintf("%s is encrypted; enter its user password", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	return &PageOpError{
		Code:    ErrorCodeProtectFailed,
		Message: fmt.Sprintf("the security operation failed for %s", filepath.Base(inputPath)),
		Cause:   err,
	}
}

func protectPageLimitError(inputPath string, pageCount int) *PageOpError {
	return &PageOpError{
		Code:    ErrorCodeProtectPageLimit,
		Message: fmt.Sprintf("%s has %d pages; protect is limited to %d pages", filepath.Base(inputPath), pageCount, ProtectMaxPageCount),
		Details: map[string]any{"pageCount": pageCount, "limit": ProtectMaxPageCount},
	}
}

func normalizedEncryption(encryption string) string {
	if encryption == ProtectEncryptionAES128 {
		return ProtectEncryptionAES128
	}

	return ProtectEncryptionAES256
}

func errorOrNil(pageErr *PageOpError) error {
	if pageErr == nil {
		return nil
	}

	return pageErr
}
