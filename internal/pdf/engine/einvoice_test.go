package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// einvoiceFixtureTemplate is a two-line EN 16931 CII invoice. The prefixes are
// arbitrary on purpose: the parser must match local names.
const einvoiceFixtureTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<rsm:CrossIndustryInvoice
  xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
  xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"
  xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100">
  <rsm:ExchangedDocumentContext>
    <ram:GuidelineSpecifiedDocumentContextParameter>
      <ram:ID>{{profile}}</ram:ID>
    </ram:GuidelineSpecifiedDocumentContextParameter>
  </rsm:ExchangedDocumentContext>
  <rsm:ExchangedDocument>
    <ram:ID>{{number}}</ram:ID>
    <ram:TypeCode>380</ram:TypeCode>
    <ram:IssueDateTime>
      <udt:DateTimeString format="102">{{date}}</udt:DateTimeString>
    </ram:IssueDateTime>
  </rsm:ExchangedDocument>
  <rsm:SupplyChainTradeTransaction>
    <ram:IncludedSupplyChainTradeLineItem>
      <ram:AssociatedDocumentLineDocument><ram:LineID>1</ram:LineID></ram:AssociatedDocumentLineDocument>
      <ram:SpecifiedTradeProduct><ram:Name>Consulting</ram:Name></ram:SpecifiedTradeProduct>
      <ram:SpecifiedLineTradeAgreement>
        <ram:NetPriceProductTradePrice><ram:ChargeAmount>100.00</ram:ChargeAmount></ram:NetPriceProductTradePrice>
      </ram:SpecifiedLineTradeAgreement>
      <ram:SpecifiedLineTradeDelivery><ram:BilledQuantity unitCode="HUR">10</ram:BilledQuantity></ram:SpecifiedLineTradeDelivery>
      <ram:SpecifiedLineTradeSettlement>
        <ram:ApplicableTradeTax>
          <ram:TypeCode>VAT</ram:TypeCode><ram:CategoryCode>S</ram:CategoryCode>
          <ram:RateApplicablePercent>{{rate}}</ram:RateApplicablePercent>
        </ram:ApplicableTradeTax>
        <ram:SpecifiedTradeSettlementLineMonetarySummation><ram:LineTotalAmount>{{line1}}</ram:LineTotalAmount></ram:SpecifiedTradeSettlementLineMonetarySummation>
      </ram:SpecifiedLineTradeSettlement>
    </ram:IncludedSupplyChainTradeLineItem>
    <ram:IncludedSupplyChainTradeLineItem>
      <ram:AssociatedDocumentLineDocument><ram:LineID>2</ram:LineID></ram:AssociatedDocumentLineDocument>
      <ram:SpecifiedTradeProduct><ram:Name>Support</ram:Name></ram:SpecifiedTradeProduct>
      <ram:SpecifiedLineTradeAgreement>
        <ram:NetPriceProductTradePrice><ram:ChargeAmount>100.00</ram:ChargeAmount></ram:NetPriceProductTradePrice>
      </ram:SpecifiedLineTradeAgreement>
      <ram:SpecifiedLineTradeDelivery><ram:BilledQuantity unitCode="HUR">5</ram:BilledQuantity></ram:SpecifiedLineTradeDelivery>
      <ram:SpecifiedLineTradeSettlement>
        <ram:ApplicableTradeTax>
          <ram:TypeCode>VAT</ram:TypeCode><ram:CategoryCode>S</ram:CategoryCode>
          <ram:RateApplicablePercent>{{rate}}</ram:RateApplicablePercent>
        </ram:ApplicableTradeTax>
        <ram:SpecifiedTradeSettlementLineMonetarySummation><ram:LineTotalAmount>{{line2}}</ram:LineTotalAmount></ram:SpecifiedTradeSettlementLineMonetarySummation>
      </ram:SpecifiedLineTradeSettlement>
    </ram:IncludedSupplyChainTradeLineItem>
    <ram:ApplicableHeaderTradeAgreement>
      <ram:SellerTradeParty><ram:Name>{{seller}}</ram:Name></ram:SellerTradeParty>
      <ram:BuyerTradeParty><ram:Name>{{buyer}}</ram:Name></ram:BuyerTradeParty>
    </ram:ApplicableHeaderTradeAgreement>
    <ram:ApplicableHeaderTradeDelivery/>
    <ram:ApplicableHeaderTradeSettlement>
      <ram:InvoiceCurrencyCode>{{currency}}</ram:InvoiceCurrencyCode>
      <ram:ApplicableTradeTax>
        <ram:CalculatedAmount>{{taxCalculated}}</ram:CalculatedAmount>
        <ram:TypeCode>VAT</ram:TypeCode>
        <ram:BasisAmount>{{taxBasis}}</ram:BasisAmount>
        <ram:CategoryCode>S</ram:CategoryCode>
        <ram:RateApplicablePercent>{{rate}}</ram:RateApplicablePercent>
      </ram:ApplicableTradeTax>
      <ram:SpecifiedTradeSettlementHeaderMonetarySummation>
        <ram:LineTotalAmount>{{lineTotal}}</ram:LineTotalAmount>
        <ram:TaxBasisTotalAmount>{{taxBasis}}</ram:TaxBasisTotalAmount>
        <ram:TaxTotalAmount currencyID="{{currency}}">{{taxTotal}}</ram:TaxTotalAmount>
        <ram:GrandTotalAmount>{{grandTotal}}</ram:GrandTotalAmount>
        {{prepaid}}
        <ram:DuePayableAmount>{{duePayable}}</ram:DuePayableAmount>
      </ram:SpecifiedTradeSettlementHeaderMonetarySummation>
    </ram:ApplicableHeaderTradeSettlement>
  </rsm:SupplyChainTradeTransaction>
</rsm:CrossIndustryInvoice>`

type einvoiceFixture struct {
	Profile       string
	Number        string
	Date          string
	Seller        string
	Buyer         string
	Currency      string
	Rate          string
	Line1         string
	Line2         string
	LineTotal     string
	TaxBasis      string
	TaxCalculated string
	TaxTotal      string
	GrandTotal    string
	Prepaid       string
	DuePayable    string
}

func defaultEinvoiceFixture() einvoiceFixture {
	return einvoiceFixture{
		Profile:       "urn:cen.eu:en16931:2017",
		Number:        "2026-INV-000123",
		Date:          "20260707",
		Seller:        "Seller GmbH",
		Buyer:         "Buyer SA",
		Currency:      "EUR",
		Rate:          "20.00",
		Line1:         "1000.00",
		Line2:         "500.00",
		LineTotal:     "1500.00",
		TaxBasis:      "1500.00",
		TaxCalculated: "300.00",
		TaxTotal:      "300.00",
		GrandTotal:    "1800.00",
		DuePayable:    "1800.00",
	}
}

func (f einvoiceFixture) render() string {
	replacements := []struct{ key, value string }{
		{"{{profile}}", f.Profile},
		{"{{number}}", f.Number},
		{"{{date}}", f.Date},
		{"{{seller}}", f.Seller},
		{"{{buyer}}", f.Buyer},
		{"{{currency}}", f.Currency},
		{"{{rate}}", f.Rate},
		{"{{line1}}", f.Line1},
		{"{{line2}}", f.Line2},
		{"{{lineTotal}}", f.LineTotal},
		{"{{taxBasis}}", f.TaxBasis},
		{"{{taxCalculated}}", f.TaxCalculated},
		{"{{taxTotal}}", f.TaxTotal},
		{"{{grandTotal}}", f.GrandTotal},
		{"{{prepaid}}", f.Prepaid},
		{"{{duePayable}}", f.DuePayable},
	}

	rendered := einvoiceFixtureTemplate
	for _, replacement := range replacements {
		rendered = strings.ReplaceAll(rendered, replacement.key, replacement.value)
	}

	return rendered
}

// writeEinvoicePDF creates a plain PDF and attaches xmlContent under name.
func writeEinvoicePDF(t *testing.T, dir, base, name, xmlContent string) string {
	t.Helper()

	pdfPath := filepath.Join(dir, base+".pdf")
	writeTestPDF(t, pdfPath)
	attachEinvoiceXML(t, pdfPath, name, xmlContent)

	return pdfPath
}

func attachEinvoiceXML(t *testing.T, pdfPath, name, xmlContent string) {
	t.Helper()

	attachmentPath := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(attachmentPath, []byte(xmlContent), 0o644); err != nil {
		t.Fatalf("write attachment: %v", err)
	}
	if err := api.AddAttachmentsFile(context.Background(), pdfPath, pdfPath, []string{attachmentPath}, false, newPDFCPUConfig()); err != nil {
		t.Fatalf("attach %s: %v", name, err)
	}
}

func einvoiceReportCheck(t *testing.T, report EinvoiceReport, id string) EinvoiceCheck {
	t.Helper()

	for _, check := range report.Checks {
		if check.ID == id {
			return check
		}
	}
	t.Fatalf("report has no check %q: %+v", id, report.Checks)

	return EinvoiceCheck{}
}

func TestEinvoiceParsesEN16931Invoice(t *testing.T) {
	dir := t.TempDir()
	input := writeEinvoicePDF(t, dir, "invoice", "factur-x.xml", defaultEinvoiceFixture().render())

	report, err := AnalyzeEinvoice(context.Background(), input)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	if report.FileName != "invoice.pdf" || report.AttachmentName != "factur-x.xml" {
		t.Fatalf("report identity = %+v", report)
	}
	if report.Profile != EinvoiceProfileEN16931 || report.ProfileURN != "urn:cen.eu:en16931:2017" {
		t.Fatalf("profile = %q / %q", report.Profile, report.ProfileURN)
	}

	invoice := report.Invoice
	if invoice.Number != "2026-INV-000123" || invoice.IssueDate != "2026-07-07" {
		t.Fatalf("header = %+v", invoice)
	}
	if invoice.Seller != "Seller GmbH" || invoice.Buyer != "Buyer SA" || invoice.Currency != "EUR" {
		t.Fatalf("parties/currency = %+v", invoice)
	}
	if len(invoice.Lines) != 2 {
		t.Fatalf("lines = %+v", invoice.Lines)
	}
	// The parser matches local names, so the ram:/rsm:/udt: prefixes do not
	// matter and every nested path resolves.
	first := invoice.Lines[0]
	if first.ID != "1" || first.Name != "Consulting" || first.Quantity != "10" || first.UnitCode != "HUR" || first.UnitPrice != "100.00" || first.LineTotal != "1000.00" {
		t.Fatalf("line 1 = %+v", first)
	}
	if len(invoice.Taxes) != 1 {
		t.Fatalf("taxes = %+v", invoice.Taxes)
	}
	tax := invoice.Taxes[0]
	if tax.Category != "S" || tax.Rate != "20.00" || tax.Basis != "1500.00" || tax.Calculated != "300.00" {
		t.Fatalf("tax = %+v", tax)
	}
	if invoice.Totals.LineTotal != "1500.00" || invoice.Totals.TaxBasis != "1500.00" ||
		invoice.Totals.TaxTotal != "300.00" || invoice.Totals.GrandTotal != "1800.00" ||
		invoice.Totals.DuePayable != "1800.00" {
		t.Fatalf("totals = %+v", invoice.Totals)
	}

	if report.Summary.Fail != 0 {
		t.Fatalf("summary = %+v, checks = %+v", report.Summary, report.Checks)
	}
	if report.Summary.Warn != 1 {
		t.Fatalf("a plain PDF must produce exactly the PDF/A-3 warning: %+v", report.Checks)
	}
	if check := einvoiceReportCheck(t, report, "pdfa3-wrapper"); check.Status != EinvoiceStatusWarn {
		t.Fatalf("pdfa3 check = %+v, want warn", check)
	}
	if report.Note != EinvoiceNote {
		t.Fatalf("note = %q", report.Note)
	}
}

func TestEinvoiceDetectsBrokenLineTotal(t *testing.T) {
	dir := t.TempDir()
	fixture := defaultEinvoiceFixture()
	fixture.Line2 = "400.00"
	input := writeEinvoicePDF(t, dir, "broken-lines", "factur-x.xml", fixture.render())

	report, err := AnalyzeEinvoice(context.Background(), input)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	check := einvoiceReportCheck(t, report, "line-total-sum")
	if check.Status != EinvoiceStatusFail {
		t.Fatalf("line total check = %+v, want fail", check)
	}
	if check.Expected != "1400.00" || check.Actual != "1500.00" {
		t.Fatalf("check numbers = expected %q actual %q", check.Expected, check.Actual)
	}
	if report.Summary.Fail == 0 {
		t.Fatalf("summary = %+v, want a failure", report.Summary)
	}
}

func TestEinvoiceDetectsBrokenTax(t *testing.T) {
	dir := t.TempDir()
	fixture := defaultEinvoiceFixture()
	fixture.TaxCalculated = "250.00"
	input := writeEinvoicePDF(t, dir, "broken-tax", "factur-x.xml", fixture.render())

	report, err := AnalyzeEinvoice(context.Background(), input)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	check := einvoiceReportCheck(t, report, "tax-amounts")
	if check.Status != EinvoiceStatusFail {
		t.Fatalf("tax check = %+v, want fail", check)
	}
	if check.Expected != "300.00" || check.Actual != "250.00" {
		t.Fatalf("tax numbers = expected %q actual %q", check.Expected, check.Actual)
	}
	if total := einvoiceReportCheck(t, report, "tax-total-sum"); total.Status != EinvoiceStatusFail {
		t.Fatalf("tax total check = %+v, want fail", total)
	}
}

func TestEinvoiceMissingSellerFailsIdentifiers(t *testing.T) {
	dir := t.TempDir()
	fixture := defaultEinvoiceFixture()
	fixture.Seller = ""
	input := writeEinvoicePDF(t, dir, "no-seller", "factur-x.xml", fixture.render())

	report, err := AnalyzeEinvoice(context.Background(), input)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	check := einvoiceReportCheck(t, report, "required-identifiers")
	if check.Status != EinvoiceStatusFail || !strings.Contains(check.Reason, "seller") {
		t.Fatalf("identifier check = %+v, want a seller failure", check)
	}
}

func TestEinvoiceChecksPrepaidAndDuePayable(t *testing.T) {
	dir := t.TempDir()
	fixture := defaultEinvoiceFixture()
	fixture.Prepaid = "<ram:TotalPrepaidAmount>100.00</ram:TotalPrepaidAmount>"
	fixture.DuePayable = "1700.00"
	input := writeEinvoicePDF(t, dir, "prepaid", "factur-x.xml", fixture.render())

	report, err := AnalyzeEinvoice(context.Background(), input)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	check := einvoiceReportCheck(t, report, "due-payable")
	if check.Status != EinvoiceStatusPass {
		t.Fatalf("due payable check = %+v, want pass", check)
	}
	if check.Expected != "1700.00" || check.Actual != "1700.00" {
		t.Fatalf("due payable numbers = %+v", check)
	}
	if report.Invoice.Totals.Prepaid != "100.00" {
		t.Fatalf("prepaid = %q", report.Invoice.Totals.Prepaid)
	}
}

func TestEinvoiceUnknownProfileIsTypedError(t *testing.T) {
	dir := t.TempDir()
	fixture := defaultEinvoiceFixture()
	fixture.Profile = "urn:example:invoice:2026"
	input := writeEinvoicePDF(t, dir, "unknown-profile", "factur-x.xml", fixture.render())

	_, err := AnalyzeEinvoice(context.Background(), input)
	if err == nil || err.Code != ErrorCodeEinvoiceProfileUnknown {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeEinvoiceProfileUnknown)
	}
}

func TestEinvoiceProfileURNs(t *testing.T) {
	cases := []struct {
		urn  string
		want string
	}{
		{"urn:factur-x.eu:1p0:minimum", EinvoiceProfileMinimum},
		{"urn:zugferd.de:2p0:minimum", EinvoiceProfileMinimum},
		{"urn:factur-x.eu:1p0:basicwl", EinvoiceProfileBasicWL},
		{"urn:factur-x.eu:1p0:basic", EinvoiceProfileBasic},
		{"urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic", EinvoiceProfileBasic},
		{"urn:cen.eu:en16931:2017", EinvoiceProfileEN16931},
		{"urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:en16931", EinvoiceProfileEN16931},
		{"urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended", EinvoiceProfileExtended},
	}
	for _, tc := range cases {
		t.Run(tc.urn, func(t *testing.T) {
			got, ok := recognizeEinvoiceProfile(tc.urn)
			if !ok || got != tc.want {
				t.Fatalf("recognizeEinvoiceProfile(%q) = %q/%v, want %q", tc.urn, got, ok, tc.want)
			}
		})
	}

	if _, ok := recognizeEinvoiceProfile("urn:example:unknown:2026"); ok {
		t.Fatal("an unknown URN must not be recognized")
	}
}

func TestEinvoiceRejectsInvalidXML(t *testing.T) {
	dir := t.TempDir()
	input := writeEinvoicePDF(t, dir, "invalid", "factur-x.xml", "<rsm:CrossIndustryInvoice><unclosed>")

	_, err := AnalyzeEinvoice(context.Background(), input)
	if err == nil || err.Code != ErrorCodeEinvoiceXMLInvalid {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeEinvoiceXMLInvalid)
	}
}

func TestEinvoiceRejectsNonCIIAttachment(t *testing.T) {
	dir := t.TempDir()
	notCII := `<?xml version="1.0"?><OtherRoot><Data>1</Data></OtherRoot>`
	input := writeEinvoicePDF(t, dir, "not-cii", "factur-x.xml", notCII)

	_, err := AnalyzeEinvoice(context.Background(), input)
	if err == nil || err.Code != ErrorCodeEinvoiceNotCII {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeEinvoiceNotCII)
	}
}

func TestEinvoiceDetectsCIIByRootWithoutKnownName(t *testing.T) {
	dir := t.TempDir()
	input := writeEinvoicePDF(t, dir, "renamed", "invoice-data.xml", defaultEinvoiceFixture().render())

	report, err := AnalyzeEinvoice(context.Background(), input)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if report.AttachmentName != "invoice-data.xml" {
		t.Fatalf("attachment = %q", report.AttachmentName)
	}
	if report.Invoice.Number != "2026-INV-000123" {
		t.Fatalf("invoice = %+v", report.Invoice)
	}
}

func TestEinvoiceAttachmentNameIsCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	input := writeEinvoicePDF(t, dir, "upper", "ZUGFeRD-invoice.xml", defaultEinvoiceFixture().render())

	report, err := AnalyzeEinvoice(context.Background(), input)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if report.Profile != EinvoiceProfileEN16931 {
		t.Fatalf("profile = %q", report.Profile)
	}
}

func TestEinvoicePlainPDFHasNoInvoice(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "plain.pdf")
	writeTestPDF(t, input)

	_, err := AnalyzeEinvoice(context.Background(), input)
	if err == nil || err.Code != ErrorCodeEinvoiceNotFound {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeEinvoiceNotFound)
	}
}

func TestEinvoiceRejectsEncryptedInput(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeTestPDF(t, plain)

	conf := model.NewAESConfiguration("secret", "secret", 256)
	if err := api.EncryptFile(context.Background(), plain, encrypted, conf); err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	_, err := AnalyzeEinvoice(context.Background(), encrypted)
	if err == nil || err.Code != ErrorCodeProtectedInputPDF {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeProtectedInputPDF)
	}
}

func TestEinvoicePDFA3Wrapper(t *testing.T) {
	gsPath := conformanceGhostscript(t)
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	pdfa3 := filepath.Join(dir, "archive.pdf")
	writeTestPDF(t, plain)
	writeConformancePDFAFixture(t, gsPath, plain, pdfa3, 3)
	attachEinvoiceXML(t, pdfa3, "factur-x.xml", defaultEinvoiceFixture().render())

	report, err := AnalyzeEinvoice(context.Background(), pdfa3)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if !report.PDFA3 {
		t.Fatal("the PDF/A-3 fixture must be detected as a wrapper")
	}
	if check := einvoiceReportCheck(t, report, "pdfa3-wrapper"); check.Status != EinvoiceStatusPass {
		t.Fatalf("pdfa3 check = %+v, want pass", check)
	}
}

func TestEinvoiceDetectsPDFA2WrapperAsWarning(t *testing.T) {
	gsPath := conformanceGhostscript(t)
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	pdfa2 := filepath.Join(dir, "archive2.pdf")
	writeTestPDF(t, plain)
	writeConformancePDFAFixture(t, gsPath, plain, pdfa2, 2)
	attachEinvoiceXML(t, pdfa2, "factur-x.xml", defaultEinvoiceFixture().render())

	report, err := AnalyzeEinvoice(context.Background(), pdfa2)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if report.PDFA3 {
		t.Fatal("a PDF/A-2 fixture must not be reported as PDF/A-3")
	}
	check := einvoiceReportCheck(t, report, "pdfa3-wrapper")
	if check.Status != EinvoiceStatusWarn || !strings.Contains(check.Reason, "pdfaid:part=2") {
		t.Fatalf("pdfa3 check = %+v, want a part warning", check)
	}
}

func TestEinvoiceVerifyReportRejectsMismatch(t *testing.T) {
	dir := t.TempDir()
	report := EinvoiceReport{
		FileName:       "invoice.pdf",
		AttachmentName: "factur-x.xml",
		Profile:        EinvoiceProfileEN16931,
		Checks:         []EinvoiceCheck{{ID: "required-identifiers", Status: EinvoiceStatusPass}},
		Summary:        EinvoiceSummary{Pass: 1},
		Note:           EinvoiceNote,
		Invoice:        EinvoiceInvoice{Lines: []EinvoiceLine{}, Taxes: []EinvoiceTax{}},
	}
	output := filepath.Join(dir, "invoice_invoice.json")
	if err := WriteEinvoiceReport(output, report); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := VerifyEinvoiceReport(output, "invoice.pdf"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := VerifyEinvoiceReport(output, "other.pdf"); err == nil || err.Code != ErrorCodeEinvoiceVerifyFailed {
		t.Fatalf("mismatch error = %+v, want %s", err, ErrorCodeEinvoiceVerifyFailed)
	}
}
