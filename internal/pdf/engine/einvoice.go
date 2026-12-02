package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"fileforge-desktop/internal/platform/fsx"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// Factur-X / ZUGFeRD invoice inspection.
//
// The tool reads the CII XML embedded in a PDF/A-3 file, parses the invoice
// header, parties, lines, tax breakdown and totals, and checks the arithmetic
// that real mistakes break. It is a structural and arithmetic inspection, not
// an EN 16931 or Schematron certification, and it never rewrites the input.

const (
	EinvoiceProfileMinimum  = "minimum"
	EinvoiceProfileBasicWL  = "basic-wl"
	EinvoiceProfileBasic    = "basic"
	EinvoiceProfileEN16931  = "en16931"
	EinvoiceProfileExtended = "extended"

	EinvoiceStatusPass = "pass"
	EinvoiceStatusFail = "fail"
	EinvoiceStatusWarn = "warn"

	ErrorCodeEinvoiceNotFound        = "EINVOICE_NOT_FOUND"
	ErrorCodeEinvoiceXMLInvalid      = "EINVOICE_XML_INVALID"
	ErrorCodeEinvoiceNotCII          = "EINVOICE_NOT_CII"
	ErrorCodeEinvoiceProfileUnknown  = "EINVOICE_PROFILE_UNKNOWN"
	ErrorCodeEinvoiceFailed          = "EINVOICE_FAILED"
	ErrorCodeEinvoiceReportWriteFail = "EINVOICE_REPORT_WRITE_FAILED"
	ErrorCodeEinvoiceVerifyFailed    = "EINVOICE_VERIFY_FAILED"
)

const (
	// einvoiceTolerance is the absolute difference accepted on every monetary
	// comparison. CII amounts carry two decimals; 0.01 absorbs representation
	// noise without hiding a real mis-total.
	einvoiceTolerance = 0.01
	// einvoiceMaxXMLBytes bounds one embedded XML before it is parsed, so an
	// adversarial attachment cannot exhaust memory.
	einvoiceMaxXMLBytes = 32 << 20
	// einvoiceMaxScannedAttachments bounds the root-based fallback scan.
	einvoiceMaxScannedAttachments = 64
)

// EinvoiceNote is the honest boundary shown in the report, the UI and the docs.
const EinvoiceNote = "Structural and arithmetic inspection only; this is not an EN 16931 or Schematron certification."

// einvoiceAttachmentNames are the well-known Factur-X and ZUGFeRD file names.
// The name is a hint, never proof: the XML root decides.
var einvoiceAttachmentNames = []string{
	"factur-x.xml",
	"zugferd-invoice.xml",
}

// EinvoiceCheck is one structural or arithmetic check in the report.
type EinvoiceCheck struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
}

// EinvoiceSummary counts the checks by status.
type EinvoiceSummary struct {
	Pass int `json:"pass"`
	Fail int `json:"fail"`
	Warn int `json:"warn"`
}

// EinvoiceLine is one IncludedSupplyChainTradeLineItem.
type EinvoiceLine struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Quantity  string `json:"quantity"`
	UnitCode  string `json:"unitCode,omitempty"`
	UnitPrice string `json:"unitPrice,omitempty"`
	LineTotal string `json:"lineTotal,omitempty"`
}

// EinvoiceTax is one ApplicableTradeTax in the header settlement.
type EinvoiceTax struct {
	Category   string `json:"category"`
	TypeCode   string `json:"typeCode,omitempty"`
	Rate       string `json:"rate,omitempty"`
	Basis      string `json:"basis,omitempty"`
	Calculated string `json:"calculated,omitempty"`
}

// EinvoiceTotals is the SpecifiedTradeSettlementHeaderMonetarySummation block.
type EinvoiceTotals struct {
	LineTotal  string `json:"lineTotal,omitempty"`
	TaxBasis   string `json:"taxBasis,omitempty"`
	TaxTotal   string `json:"taxTotal,omitempty"`
	GrandTotal string `json:"grandTotal,omitempty"`
	DuePayable string `json:"duePayable,omitempty"`
	Prepaid    string `json:"prepaid,omitempty"`
	Allowance  string `json:"allowance,omitempty"`
	Charge     string `json:"charge,omitempty"`
}

// EinvoiceInvoice is the CII data the inspector parsed.
type EinvoiceInvoice struct {
	Number    string         `json:"number"`
	IssueDate string         `json:"issueDate,omitempty"`
	TypeCode  string         `json:"typeCode,omitempty"`
	Currency  string         `json:"currency,omitempty"`
	Seller    string         `json:"seller,omitempty"`
	Buyer     string         `json:"buyer,omitempty"`
	Lines     []EinvoiceLine `json:"lines"`
	Taxes     []EinvoiceTax  `json:"taxes"`
	Totals    EinvoiceTotals `json:"totals"`
}

// EinvoiceReport is the JSON document written next to the input PDF.
type EinvoiceReport struct {
	FileName       string          `json:"fileName"`
	AttachmentName string          `json:"attachmentName"`
	Profile        string          `json:"profile"`
	ProfileURN     string          `json:"profileUrn,omitempty"`
	Invoice        EinvoiceInvoice `json:"invoice"`
	PDFA3          bool            `json:"pdfa3"`
	Checks         []EinvoiceCheck `json:"checks"`
	Summary        EinvoiceSummary `json:"summary"`
	Note           string          `json:"note"`
}

// AnalyzeEinvoice reads the embedded CII XML and builds the inspection report.
// A missing, invalid or non-CII attachment and an unknown profile URN are typed
// errors; a failed arithmetic check is a normal, successful inspection.
func AnalyzeEinvoice(ctx context.Context, inputPath string) (EinvoiceReport, *PageOpError) {
	report := EinvoiceReport{
		FileName: filepath.Base(strings.TrimSpace(inputPath)),
		Invoice: EinvoiceInvoice{
			Lines: []EinvoiceLine{},
			Taxes: []EinvoiceTax{},
		},
		Checks: []EinvoiceCheck{},
		Note:   EinvoiceNote,
	}

	file, err := os.Open(strings.TrimSpace(inputPath))
	if err != nil {
		return report, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(strings.TrimSpace(inputPath))),
			Cause:   err,
		}
	}
	defer func() { _ = file.Close() }()

	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	pdfCtx, readErr := api.ReadValidateAndOptimize(pdfCPUContext(ctx), file, conf, nil)
	if readErr != nil {
		if pageOpErrorIsProtected(readErr) {
			return report, &PageOpError{
				Code:    ErrorCodeProtectedInputPDF,
				Message: fmt.Sprintf("%s is password-protected; unlock it before inspecting its e-invoice data", filepath.Base(strings.TrimSpace(inputPath))),
				Cause:   readErr,
			}
		}
		return report, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the PDF structure of %s could not be read", filepath.Base(strings.TrimSpace(inputPath))),
			Cause:   readErr,
		}
	}

	stubs, listErr := pdfCtx.ListAttachments(pdfCPUContext(ctx))
	if listErr != nil {
		return report, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the embedded files of %s could not be read", filepath.Base(strings.TrimSpace(inputPath))),
			Cause:   listErr,
		}
	}
	if len(stubs) == 0 {
		return report, &PageOpError{
			Code:    ErrorCodeEinvoiceNotFound,
			Message: fmt.Sprintf("%s has no embedded files, so there is no Factur-X or ZUGFeRD invoice to inspect", filepath.Base(strings.TrimSpace(inputPath))),
			Details: map[string]any{"attachments": []string{}},
		}
	}

	contents, extractErr := pdfCtx.ExtractAttachments(pdfCPUContext(ctx), nil)
	if extractErr != nil {
		return report, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the embedded files of %s could not be extracted", filepath.Base(strings.TrimSpace(inputPath))),
			Cause:   extractErr,
		}
	}
	byID := make(map[string]EinvoiceAttachment, len(contents))
	names := make([]string, 0, len(stubs))
	for _, stub := range stubs {
		names = append(names, stub.FileName)
	}
	for _, attachment := range contents {
		payload, readErr := io.ReadAll(attachment)
		if readErr != nil {
			continue
		}
		byID[attachment.ID] = EinvoiceAttachment{Name: attachment.FileName, Content: payload}
	}
	sort.Strings(names)

	candidate, candidateErr := pickEinvoiceAttachment(stubs, byID)
	if candidateErr != nil {
		candidateErr.Details = map[string]any{"attachments": names}
		return report, candidateErr
	}
	report.AttachmentName = candidate.Name

	parsed, parseErr := parseCIIInvoice(candidate.Content)
	if parseErr != nil {
		return report, parseErr
	}

	profileID, profileURN, profileErr := resolveEinvoiceProfile(parsed.Context.Guideline.ID)
	if profileErr != nil {
		return report, profileErr
	}
	report.Profile = profileID
	report.ProfileURN = profileURN
	report.Invoice = toEinvoiceInvoice(parsed)

	// The catalog is read after the XML so a file without XMP metadata still
	// gets its invoice report; PDF/A-3 is a warning, not a failure.
	catalog, catalogErr := pdfCtx.Catalog()
	if catalogErr != nil {
		report.Checks = append(report.Checks, EinvoiceCheck{
			ID:     "pdfa3-wrapper",
			Label:  "PDF/A-3 wrapper (pdfaid:part=3)",
			Status: EinvoiceStatusWarn,
			Reason: "the document catalog could not be read, so the PDF/A-3 wrapper could not be checked",
		})
	} else {
		xmp, xmpProblem := readCatalogXMP(pdfCtx, catalog)
		report.PDFA3 = pdfA3WrapperPresent(xmp, xmpProblem)
		report.Checks = append(report.Checks, pdfA3Check(xmp, xmpProblem))
	}

	report.Checks = append(report.Checks, requiredIdentifierCheck(report.Invoice, profileID))
	report.Checks = append(report.Checks, lineTotalCheck(parsed))
	report.Checks = append(report.Checks, taxAmountCheck(parsed))
	report.Checks = append(report.Checks, taxTotalCheck(parsed))
	report.Checks = append(report.Checks, grandTotalCheck(parsed))
	report.Checks = append(report.Checks, duePayableCheck(parsed))
	report.Checks = append(report.Checks, currencyConsistencyCheck(parsed))
	report.Summary = summarizeEinvoiceChecks(report.Checks)

	return report, nil
}

// EinvoiceAttachment is one extracted embedded file.
type EinvoiceAttachment struct {
	Name    string
	Content []byte
}

// pickEinvoiceAttachment prefers a well-known file name, then falls back to any
// attachment whose XML root is CrossIndustryInvoice. A name is a hint; the root
// decides.
func pickEinvoiceAttachment(stubs []model.Attachment, byID map[string]EinvoiceAttachment) (EinvoiceAttachment, *PageOpError) {
	for _, stub := range stubs {
		if !isEinvoiceAttachmentName(stub.FileName) && !isEinvoiceAttachmentName(stub.ID) {
			continue
		}
		attachment, found := byID[stub.ID]
		if !found {
			continue
		}
		return validateEinvoiceAttachment(attachment)
	}

	scanned := 0
	for _, stub := range stubs {
		if scanned >= einvoiceMaxScannedAttachments {
			break
		}
		scanned++
		attachment, found := byID[stub.ID]
		if !found || len(attachment.Content) == 0 {
			continue
		}
		root, wellFormed := xmlRootLocalName(attachment.Content)
		if wellFormed && root == ciiRootElement {
			return attachment, nil
		}
	}

	return EinvoiceAttachment{}, &PageOpError{
		Code:    ErrorCodeEinvoiceNotFound,
		Message: "no embedded Factur-X or ZUGFeRD invoice XML was found; the attachments are not CII invoices",
	}
}

// validateEinvoiceAttachment enforces the XML and root requirements for a
// name-matched attachment, so a broken file reports the real problem instead of
// a generic "not found".
func validateEinvoiceAttachment(attachment EinvoiceAttachment) (EinvoiceAttachment, *PageOpError) {
	name := attachment.Name
	if strings.TrimSpace(name) == "" {
		name = "the embedded invoice"
	}
	if len(attachment.Content) == 0 {
		return EinvoiceAttachment{}, &PageOpError{
			Code:    ErrorCodeEinvoiceXMLInvalid,
			Message: fmt.Sprintf("%s is empty, so it is not a readable CII invoice", name),
		}
	}
	if len(attachment.Content) > einvoiceMaxXMLBytes {
		return EinvoiceAttachment{}, &PageOpError{
			Code:    ErrorCodeEinvoiceXMLInvalid,
			Message: fmt.Sprintf("%s is larger than 32 MiB, so it is not parsed", name),
		}
	}

	root, wellFormed := xmlRootLocalName(attachment.Content)
	if !wellFormed {
		return EinvoiceAttachment{}, &PageOpError{
			Code:    ErrorCodeEinvoiceXMLInvalid,
			Message: fmt.Sprintf("%s is not well-formed XML", name),
		}
	}
	if root != ciiRootElement {
		return EinvoiceAttachment{}, &PageOpError{
			Code:    ErrorCodeEinvoiceNotCII,
			Message: fmt.Sprintf("%s is XML but its root is %q, not CrossIndustryInvoice", name, root),
		}
	}

	return attachment, nil
}

func isEinvoiceAttachmentName(name string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(name))
	if trimmed == "" {
		return false
	}
	// pdfcpu stores the base name, but a writer can keep a path in /F.
	trimmed = strings.ToLower(filepath.Base(trimmed))
	for _, known := range einvoiceAttachmentNames {
		if trimmed == known {
			return true
		}
	}

	return false
}

// xmlRootLocalName returns the first start element's local name and whether the
// whole document is well-formed.
func xmlRootLocalName(content []byte) (string, bool) {
	content = bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
	decoder := xml.NewDecoder(bytes.NewReader(content))
	decoder.Strict = true

	root := ""
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return root, root != ""
		}
		if err != nil {
			return root, false
		}
		if start, ok := token.(xml.StartElement); ok {
			root = start.Name.Local
			break
		}
	}
	for {
		if _, err := decoder.Token(); err == io.EOF {
			return root, true
		} else if err != nil {
			return root, false
		}
	}
}

// resolveEinvoiceProfile maps the guideline URN onto a known profile. An absent
// URN is reported by the required-identifier check; a present but unknown URN
// is a typed error because the inspector cannot name the document.
func resolveEinvoiceProfile(urn string) (string, string, *PageOpError) {
	trimmed := strings.TrimSpace(urn)
	if trimmed == "" {
		return "", "", nil
	}
	id, ok := recognizeEinvoiceProfile(trimmed)
	if !ok {
		return "", trimmed, &PageOpError{
			Code:    ErrorCodeEinvoiceProfileUnknown,
			Message: fmt.Sprintf("the guideline URN %q does not match MINIMUM, BASIC WL, BASIC, EN 16931 or EXTENDED", trimmed),
			Details: map[string]any{"profileUrn": trimmed},
		}
	}

	return id, trimmed, nil
}

// recognizeEinvoiceProfile matches the URN suffix. The most specific suffixes
// are checked first because the BASIC URN also contains "en16931".
func recognizeEinvoiceProfile(urn string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(urn))
	switch {
	case strings.HasSuffix(normalized, ":minimum"):
		return EinvoiceProfileMinimum, true
	case strings.HasSuffix(normalized, ":basicwl"), strings.HasSuffix(normalized, ":basic-wl"):
		return EinvoiceProfileBasicWL, true
	case strings.HasSuffix(normalized, ":extended"):
		return EinvoiceProfileExtended, true
	case strings.HasSuffix(normalized, ":basic"):
		return EinvoiceProfileBasic, true
	case strings.HasSuffix(normalized, ":en16931"),
		normalized == "urn:cen.eu:en16931:2017",
		strings.HasSuffix(normalized, ":en16931:2017"):
		return EinvoiceProfileEN16931, true
	default:
		return "", false
	}
}

// pdfA3WrapperPresent reads the XMP the conformance reader already decoded and
// checks pdfaid:part=3, reusing the conformance regexes.
func pdfA3WrapperPresent(xmp, problem string) bool {
	if problem != "" || strings.TrimSpace(xmp) == "" {
		return false
	}
	part := firstMatch(conformanceElementPart, xmp)
	if part == "" {
		part = firstMatch(conformanceAttrPart, xmp)
	}

	return part == "3"
}

func pdfA3Check(xmp, problem string) EinvoiceCheck {
	check := EinvoiceCheck{
		ID:    "pdfa3-wrapper",
		Label: "PDF/A-3 wrapper (pdfaid:part=3)",
	}
	if pdfA3WrapperPresent(xmp, problem) {
		check.Status = EinvoiceStatusPass
		check.Reason = "the XMP metadata declares pdfaid:part=3"
		return check
	}

	check.Status = EinvoiceStatusWarn
	switch {
	case problem != "":
		check.Reason = "Factur-X and ZUGFeRD expect a PDF/A-3 wrapper; " + problem
	case strings.TrimSpace(xmp) == "":
		check.Reason = "Factur-X and ZUGFeRD expect a PDF/A-3 wrapper, but the document has no XMP metadata"
	default:
		part := firstMatch(conformanceElementPart, xmp)
		if part == "" {
			part = firstMatch(conformanceAttrPart, xmp)
		}
		if part == "" {
			check.Reason = "Factur-X and ZUGFeRD expect a PDF/A-3 wrapper, but the XMP metadata has no pdfaid:part"
		} else {
			check.Reason = fmt.Sprintf("Factur-X and ZUGFeRD expect a PDF/A-3 wrapper, but the XMP metadata declares pdfaid:part=%s", part)
		}
	}

	return check
}

// CII document model. Field tags omit the namespace prefix, so encoding/xml
// matches the local name and the document works with any prefix choice.

const ciiRootElement = "CrossIndustryInvoice"

type ciiDocument struct {
	XMLName     xml.Name       `xml:"CrossIndustryInvoice"`
	Context     ciiContext     `xml:"ExchangedDocumentContext"`
	Header      ciiHeader      `xml:"ExchangedDocument"`
	Transaction ciiTransaction `xml:"SupplyChainTradeTransaction"`
}

type ciiContext struct {
	Guideline ciiGuideline `xml:"GuidelineSpecifiedDocumentContextParameter"`
}

type ciiGuideline struct {
	ID string `xml:"ID"`
}

type ciiHeader struct {
	ID            string           `xml:"ID"`
	TypeCode      string           `xml:"TypeCode"`
	IssueDateTime ciiIssueDateTime `xml:"IssueDateTime"`
}

type ciiIssueDateTime struct {
	DateTimeString ciiDateString `xml:"DateTimeString"`
}

type ciiDateString struct {
	Value  string `xml:",chardata"`
	Format string `xml:"format,attr"`
}

type ciiTransaction struct {
	Lines      []ciiLineItem `xml:"IncludedSupplyChainTradeLineItem"`
	Agreement  ciiAgreement  `xml:"ApplicableHeaderTradeAgreement"`
	Settlement ciiSettlement `xml:"ApplicableHeaderTradeSettlement"`
}

type ciiAgreement struct {
	Seller ciiParty `xml:"SellerTradeParty"`
	Buyer  ciiParty `xml:"BuyerTradeParty"`
}

type ciiParty struct {
	Name string `xml:"Name"`
}

type ciiLineItem struct {
	Document   ciiLineDocument   `xml:"AssociatedDocumentLineDocument"`
	Product    ciiLineProduct    `xml:"SpecifiedTradeProduct"`
	Agreement  ciiLineAgreement  `xml:"SpecifiedLineTradeAgreement"`
	Delivery   ciiLineDelivery   `xml:"SpecifiedLineTradeDelivery"`
	Settlement ciiLineSettlement `xml:"SpecifiedLineTradeSettlement"`
}

type ciiLineDocument struct {
	LineID string `xml:"LineID"`
}

type ciiLineProduct struct {
	Name string `xml:"Name"`
}

type ciiLineAgreement struct {
	NetPrice ciiNetPrice `xml:"NetPriceProductTradePrice"`
}

type ciiNetPrice struct {
	ChargeAmount ciiAmount `xml:"ChargeAmount"`
}

type ciiLineDelivery struct {
	BilledQuantity ciiQuantity `xml:"BilledQuantity"`
}

type ciiQuantity struct {
	Value    string `xml:",chardata"`
	UnitCode string `xml:"unitCode,attr"`
}

type ciiLineSettlement struct {
	Summation ciiLineSummation `xml:"SpecifiedTradeSettlementLineMonetarySummation"`
}

type ciiLineSummation struct {
	LineTotalAmount ciiAmount `xml:"LineTotalAmount"`
}

type ciiSettlement struct {
	InvoiceCurrency string    `xml:"InvoiceCurrencyCode"`
	TaxCurrency     string    `xml:"TaxCurrencyCode"`
	Taxes           []ciiTax  `xml:"ApplicableTradeTax"`
	Summation       ciiTotals `xml:"SpecifiedTradeSettlementHeaderMonetarySummation"`
}

type ciiTax struct {
	CalculatedAmount      ciiAmount `xml:"CalculatedAmount"`
	TypeCode              string    `xml:"TypeCode"`
	BasisAmount           ciiAmount `xml:"BasisAmount"`
	CategoryCode          string    `xml:"CategoryCode"`
	RateApplicablePercent string    `xml:"RateApplicablePercent"`
}

type ciiTotals struct {
	LineTotalAmount      ciiAmount   `xml:"LineTotalAmount"`
	ChargeTotalAmount    ciiAmount   `xml:"ChargeTotalAmount"`
	AllowanceTotalAmount ciiAmount   `xml:"AllowanceTotalAmount"`
	TaxBasisTotalAmount  ciiAmount   `xml:"TaxBasisTotalAmount"`
	TaxTotalAmounts      []ciiAmount `xml:"TaxTotalAmount"`
	GrandTotalAmount     ciiAmount   `xml:"GrandTotalAmount"`
	TotalPrepaidAmount   ciiAmount   `xml:"TotalPrepaidAmount"`
	DuePayableAmount     ciiAmount   `xml:"DuePayableAmount"`
}

type ciiAmount struct {
	Value      string `xml:",chardata"`
	CurrencyID string `xml:"currencyID,attr"`
}

func (a ciiAmount) text() string {
	return strings.TrimSpace(a.Value)
}

func parseCIIInvoice(content []byte) (ciiDocument, *PageOpError) {
	var document ciiDocument
	if err := xml.Unmarshal(content, &document); err != nil {
		return ciiDocument{}, &PageOpError{
			Code:    ErrorCodeEinvoiceXMLInvalid,
			Message: "the embedded invoice XML could not be decoded as CII",
			Cause:   err,
		}
	}

	return document, nil
}

func toEinvoiceInvoice(document ciiDocument) EinvoiceInvoice {
	invoice := EinvoiceInvoice{
		Number:    strings.TrimSpace(document.Header.ID),
		TypeCode:  strings.TrimSpace(document.Header.TypeCode),
		IssueDate: normalizeCIIDate(document.Header.IssueDateTime.DateTimeString),
		Currency:  strings.ToUpper(strings.TrimSpace(document.Transaction.Settlement.InvoiceCurrency)),
		Seller:    strings.TrimSpace(document.Transaction.Agreement.Seller.Name),
		Buyer:     strings.TrimSpace(document.Transaction.Agreement.Buyer.Name),
		Lines:     make([]EinvoiceLine, 0, len(document.Transaction.Lines)),
		Taxes:     make([]EinvoiceTax, 0, len(document.Transaction.Settlement.Taxes)),
	}

	for _, line := range document.Transaction.Lines {
		invoice.Lines = append(invoice.Lines, EinvoiceLine{
			ID:        strings.TrimSpace(line.Document.LineID),
			Name:      strings.TrimSpace(line.Product.Name),
			Quantity:  strings.TrimSpace(line.Delivery.BilledQuantity.Value),
			UnitCode:  strings.TrimSpace(line.Delivery.BilledQuantity.UnitCode),
			UnitPrice: line.Agreement.NetPrice.ChargeAmount.text(),
			LineTotal: line.Settlement.Summation.LineTotalAmount.text(),
		})
	}
	for _, tax := range document.Transaction.Settlement.Taxes {
		invoice.Taxes = append(invoice.Taxes, EinvoiceTax{
			Category:   strings.TrimSpace(tax.CategoryCode),
			TypeCode:   strings.TrimSpace(tax.TypeCode),
			Rate:       strings.TrimSpace(tax.RateApplicablePercent),
			Basis:      tax.BasisAmount.text(),
			Calculated: tax.CalculatedAmount.text(),
		})
	}

	summation := document.Transaction.Settlement.Summation
	invoice.Totals = EinvoiceTotals{
		LineTotal:  summation.LineTotalAmount.text(),
		TaxBasis:   summation.TaxBasisTotalAmount.text(),
		GrandTotal: summation.GrandTotalAmount.text(),
		DuePayable: summation.DuePayableAmount.text(),
		Prepaid:    summation.TotalPrepaidAmount.text(),
		Allowance:  summation.AllowanceTotalAmount.text(),
		Charge:     summation.ChargeTotalAmount.text(),
	}
	invoice.Totals.TaxTotal = headerTaxTotal(summation, invoice.Currency).text()

	return invoice
}

// headerTaxTotal prefers the TaxTotalAmount declared in the invoice currency,
// then an amount without a currency, then the first one.
func headerTaxTotal(summation ciiTotals, currency string) ciiAmount {
	var fallback ciiAmount
	foundFallback := false
	for _, amount := range summation.TaxTotalAmounts {
		amountCurrency := strings.ToUpper(strings.TrimSpace(amount.CurrencyID))
		if currency != "" && amountCurrency == currency {
			return amount
		}
		if !foundFallback {
			fallback = amount
			foundFallback = true
		}
	}
	if foundFallback {
		return fallback
	}

	return ciiAmount{}
}

// normalizeCIIDate turns the CII format 102 (YYYYMMDD) into ISO 8601. Other
// formats are returned trimmed and unchanged.
func normalizeCIIDate(value ciiDateString) string {
	trimmed := strings.TrimSpace(value.Value)
	if len(trimmed) == 8 && isAllDigits(trimmed) {
		return fmt.Sprintf("%s-%s-%s", trimmed[0:4], trimmed[4:6], trimmed[6:8])
	}

	return trimmed
}

func isAllDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}

	return value != ""
}

func summarizeEinvoiceChecks(checks []EinvoiceCheck) EinvoiceSummary {
	summary := EinvoiceSummary{}
	for _, check := range checks {
		switch check.Status {
		case EinvoiceStatusPass:
			summary.Pass++
		case EinvoiceStatusFail:
			summary.Fail++
		default:
			summary.Warn++
		}
	}

	return summary
}

func requiredIdentifierCheck(invoice EinvoiceInvoice, profile string) EinvoiceCheck {
	check := EinvoiceCheck{ID: "required-identifiers", Label: "Required invoice identifiers"}
	missing := make([]string, 0)
	if invoice.Number == "" {
		missing = append(missing, "invoice number")
	}
	if invoice.IssueDate == "" {
		missing = append(missing, "issue date")
	}
	if invoice.Seller == "" {
		missing = append(missing, "seller")
	}
	if invoice.Buyer == "" {
		missing = append(missing, "buyer")
	}
	if invoice.Currency == "" {
		missing = append(missing, "currency")
	}
	if profile == "" {
		missing = append(missing, "profile")
	}

	if len(missing) == 0 {
		check.Status = EinvoiceStatusPass
		check.Reason = "invoice number, issue date, seller, buyer, currency and profile are present"
		return check
	}

	check.Status = EinvoiceStatusFail
	check.Reason = "missing " + strings.Join(missing, ", ")
	return check
}

func lineTotalCheck(document ciiDocument) EinvoiceCheck {
	check := EinvoiceCheck{ID: "line-total-sum", Label: "Sum of line totals equals the header line total"}
	lines := document.Transaction.Lines
	if len(lines) == 0 {
		check.Status = EinvoiceStatusWarn
		check.Reason = "the XML carries no invoice lines, so the line total cannot be re-added (MINIMUM and BASIC WL omit lines)"
		return check
	}

	sum := 0.0
	for index, line := range lines {
		value, ok := parseCIIDecimal(line.Settlement.Summation.LineTotalAmount.text())
		if !ok {
			check.Status = EinvoiceStatusFail
			check.Reason = fmt.Sprintf("line %d has no readable line total", index+1)
			return check
		}
		sum += value
	}

	header, ok := parseCIIDecimal(document.Transaction.Settlement.Summation.LineTotalAmount.text())
	if !ok {
		check.Status = EinvoiceStatusWarn
		check.Reason = "the header has no readable line total, so the sum cannot be compared"
		check.Expected = formatAmount(sum)
		return check
	}

	check.Expected = formatAmount(sum)
	check.Actual = formatAmount(header)
	if withinTolerance(sum, header) {
		check.Status = EinvoiceStatusPass
		check.Reason = fmt.Sprintf("%d line total(s) add up to %s, matching the header", len(lines), formatAmount(header))
		return check
	}

	check.Status = EinvoiceStatusFail
	check.Reason = fmt.Sprintf("%d line total(s) add up to %s but the header declares %s", len(lines), formatAmount(sum), formatAmount(header))
	return check
}

func taxAmountCheck(document ciiDocument) EinvoiceCheck {
	check := EinvoiceCheck{ID: "tax-amounts", Label: "Each tax amount equals basis times rate"}
	taxes := document.Transaction.Settlement.Taxes
	if len(taxes) == 0 {
		check.Status = EinvoiceStatusWarn
		check.Reason = "the XML carries no tax breakdown, so no tax amount can be recomputed (MINIMUM omits it)"
		return check
	}

	checked := 0
	failed := 0
	var firstFailure string
	for _, tax := range taxes {
		rate, hasRate := parseCIIDecimal(strings.TrimSpace(tax.RateApplicablePercent))
		basis, hasBasis := parseCIIDecimal(tax.BasisAmount.text())
		calculated, hasCalculated := parseCIIDecimal(tax.CalculatedAmount.text())
		if !hasRate || !hasBasis || !hasCalculated {
			continue
		}
		checked++
		expected := basis * rate / 100
		if !withinTolerance(expected, calculated) && failed == 0 {
			failed++
			firstFailure = fmt.Sprintf("category %s at %s%%: %s x %s%% = %s but the XML declares %s",
				taxCategory(tax), formatRate(rate), formatAmount(basis), formatRate(rate), formatAmount(expected), formatAmount(calculated))
			check.Expected = formatAmount(expected)
			check.Actual = formatAmount(calculated)
			continue
		}
		if !withinTolerance(expected, calculated) {
			failed++
		}
	}

	if checked == 0 {
		check.Status = EinvoiceStatusWarn
		check.Reason = "the tax breakdown has no line with a rate, a basis and a calculated amount"
		return check
	}
	if failed > 0 {
		check.Status = EinvoiceStatusFail
		check.Reason = fmt.Sprintf("%d of %d tax line(s) do not match basis x rate; %s", failed, checked, firstFailure)
		return check
	}

	check.Status = EinvoiceStatusPass
	check.Reason = fmt.Sprintf("%d tax line(s) match basis x rate within %.2f", checked, einvoiceTolerance)
	return check
}

func taxTotalCheck(document ciiDocument) EinvoiceCheck {
	check := EinvoiceCheck{ID: "tax-total-sum", Label: "Tax breakdown adds up to the header tax total"}
	taxes := document.Transaction.Settlement.Taxes
	if len(taxes) == 0 {
		check.Status = EinvoiceStatusWarn
		check.Reason = "the XML carries no tax breakdown, so the tax total cannot be re-added"
		return check
	}

	sum := 0.0
	counted := 0
	for _, tax := range taxes {
		value, ok := parseCIIDecimal(tax.CalculatedAmount.text())
		if !ok {
			continue
		}
		sum += value
		counted++
	}
	if counted == 0 {
		check.Status = EinvoiceStatusWarn
		check.Reason = "no tax line has a readable calculated amount"
		return check
	}

	currency := strings.ToUpper(strings.TrimSpace(document.Transaction.Settlement.InvoiceCurrency))
	header := headerTaxTotal(document.Transaction.Settlement.Summation, currency)
	headerValue, ok := parseCIIDecimal(header.text())
	check.Expected = formatAmount(sum)
	if !ok {
		check.Status = EinvoiceStatusWarn
		check.Reason = "the header has no readable tax total, so the sum cannot be compared"
		return check
	}
	check.Actual = formatAmount(headerValue)

	if withinTolerance(sum, headerValue) {
		check.Status = EinvoiceStatusPass
		check.Reason = fmt.Sprintf("%d tax line(s) add up to %s, matching the header", counted, formatAmount(headerValue))
		return check
	}

	check.Status = EinvoiceStatusFail
	check.Reason = fmt.Sprintf("%d tax line(s) add up to %s but the header declares %s", counted, formatAmount(sum), formatAmount(headerValue))
	return check
}

func grandTotalCheck(document ciiDocument) EinvoiceCheck {
	check := EinvoiceCheck{ID: "grand-total", Label: "Grand total equals tax basis plus tax total"}
	summation := document.Transaction.Settlement.Summation
	basis, hasBasis := parseCIIDecimal(summation.TaxBasisTotalAmount.text())
	currency := strings.ToUpper(strings.TrimSpace(document.Transaction.Settlement.InvoiceCurrency))
	total, hasTotal := parseCIIDecimal(headerTaxTotal(summation, currency).text())
	grand, hasGrand := parseCIIDecimal(summation.GrandTotalAmount.text())
	if !hasBasis || !hasTotal || !hasGrand {
		check.Status = EinvoiceStatusWarn
		check.Reason = "tax basis, tax total or grand total is missing, so the grand total cannot be recomputed"
		return check
	}

	expected := basis + total
	check.Expected = formatAmount(expected)
	check.Actual = formatAmount(grand)
	if withinTolerance(expected, grand) {
		check.Status = EinvoiceStatusPass
		check.Reason = fmt.Sprintf("%s + %s = %s, matching the grand total", formatAmount(basis), formatAmount(total), formatAmount(grand))
		return check
	}

	check.Status = EinvoiceStatusFail
	check.Reason = fmt.Sprintf("%s + %s = %s but the grand total is %s", formatAmount(basis), formatAmount(total), formatAmount(expected), formatAmount(grand))
	return check
}

func duePayableCheck(document ciiDocument) EinvoiceCheck {
	check := EinvoiceCheck{ID: "due-payable", Label: "Due payable equals grand total minus prepaid"}
	summation := document.Transaction.Settlement.Summation
	prepaid, hasPrepaid := parseCIIDecimal(summation.TotalPrepaidAmount.text())
	if !hasPrepaid {
		check.Status = EinvoiceStatusPass
		check.Reason = "no prepaid amount is present, so this check does not apply"
		return check
	}

	grand, hasGrand := parseCIIDecimal(summation.GrandTotalAmount.text())
	due, hasDue := parseCIIDecimal(summation.DuePayableAmount.text())
	if !hasGrand || !hasDue {
		check.Status = EinvoiceStatusWarn
		check.Reason = "a prepaid amount is present but the grand total or the due payable amount is missing"
		return check
	}

	expected := grand - prepaid
	check.Expected = formatAmount(expected)
	check.Actual = formatAmount(due)
	if withinTolerance(expected, due) {
		check.Status = EinvoiceStatusPass
		check.Reason = fmt.Sprintf("%s - %s = %s, matching the due payable amount", formatAmount(grand), formatAmount(prepaid), formatAmount(due))
		return check
	}

	check.Status = EinvoiceStatusFail
	check.Reason = fmt.Sprintf("%s - %s = %s but the due payable amount is %s", formatAmount(grand), formatAmount(prepaid), formatAmount(expected), formatAmount(due))
	return check
}

func currencyConsistencyCheck(document ciiDocument) EinvoiceCheck {
	check := EinvoiceCheck{ID: "currency-consistency", Label: "Amount currencies match the invoice currency"}
	settlement := document.Transaction.Settlement
	currency := strings.ToUpper(strings.TrimSpace(settlement.InvoiceCurrency))
	if currency == "" {
		check.Status = EinvoiceStatusWarn
		check.Reason = "the XML declares no invoice currency, so amount currencies cannot be compared"
		return check
	}

	allowed := map[string]struct{}{currency: {}}
	if taxCurrency := strings.ToUpper(strings.TrimSpace(settlement.TaxCurrency)); taxCurrency != "" {
		allowed[taxCurrency] = struct{}{}
	}

	var mismatched []string
	collect := func(label string, amount ciiAmount) {
		amountCurrency := strings.ToUpper(strings.TrimSpace(amount.CurrencyID))
		if amountCurrency == "" {
			return
		}
		if _, ok := allowed[amountCurrency]; !ok {
			mismatched = append(mismatched, fmt.Sprintf("%s is %s", label, amountCurrency))
		}
	}

	collect("header tax total", headerTaxTotal(settlement.Summation, currency))
	for index, tax := range settlement.Taxes {
		collect(fmt.Sprintf("tax line %d basis", index+1), tax.BasisAmount)
		collect(fmt.Sprintf("tax line %d calculated", index+1), tax.CalculatedAmount)
	}
	for index, line := range document.Transaction.Lines {
		collect(fmt.Sprintf("line %d unit price", index+1), line.Agreement.NetPrice.ChargeAmount)
	}

	check.Expected = currency
	if len(mismatched) == 0 {
		check.Status = EinvoiceStatusPass
		check.Reason = fmt.Sprintf("every declared amount currency matches %s or the accounting tax currency", currency)
		return check
	}

	sort.Strings(mismatched)
	check.Status = EinvoiceStatusFail
	check.Actual = mismatched[0]
	check.Reason = fmt.Sprintf("the invoice currency is %s but %s", currency, strings.Join(mismatched, ", "))
	return check
}

func taxCategory(tax ciiTax) string {
	category := strings.TrimSpace(tax.CategoryCode)
	if category == "" {
		return "?"
	}

	return category
}

func parseCIIDecimal(value string) (float64, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, false
	}
	parsed, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, false
	}

	return parsed, true
}

func withinTolerance(a, b float64) bool {
	return math.Abs(a-b) <= einvoiceTolerance
}

func formatAmount(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

func formatRate(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// WriteEinvoiceReport publishes the JSON report atomically.
func WriteEinvoiceReport(outputPath string, report EinvoiceReport) *PageOpError {
	payload, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeEinvoiceReportWriteFail,
			Message: "the e-invoice report could not be encoded",
			Cause:   err,
		}
	}
	payload = append(payload, '\n')

	if writeErr := fsx.WriteAtomic(outputPath, payload, 0o644); writeErr != nil {
		return &PageOpError{
			Code:    ErrorCodeEinvoiceReportWriteFail,
			Message: fmt.Sprintf("the e-invoice report could not be written: %s", filepath.Base(outputPath)),
			Cause:   writeErr,
		}
	}

	return nil
}

// VerifyEinvoiceReport reads the written report back and proves it describes
// the inspected file.
func VerifyEinvoiceReport(outputPath, fileName string) *PageOpError {
	payload, err := os.ReadFile(outputPath)
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeEinvoiceVerifyFailed,
			Message: fmt.Sprintf("the e-invoice report could not be read back: %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}
	var decoded EinvoiceReport
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return &PageOpError{
			Code:    ErrorCodeEinvoiceVerifyFailed,
			Message: "the written e-invoice report is not valid JSON",
			Cause:   err,
		}
	}
	if fileName != "" && decoded.FileName != fileName {
		return &PageOpError{
			Code:    ErrorCodeEinvoiceVerifyFailed,
			Message: "the written e-invoice report describes a different file",
		}
	}
	if len(decoded.Checks) == 0 || !utf8.Valid(payload) {
		return &PageOpError{
			Code:    ErrorCodeEinvoiceVerifyFailed,
			Message: "the written e-invoice report has no checks",
		}
	}

	return nil
}
