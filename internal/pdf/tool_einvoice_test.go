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

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// einvoiceToolXML is a minimal but complete EN 16931 CII invoice.
const einvoiceToolXML = `<?xml version="1.0" encoding="UTF-8"?>
<rsm:CrossIndustryInvoice
  xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
  xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"
  xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100">
  <rsm:ExchangedDocumentContext>
    <ram:GuidelineSpecifiedDocumentContextParameter>
      <ram:ID>urn:cen.eu:en16931:2017</ram:ID>
    </ram:GuidelineSpecifiedDocumentContextParameter>
  </rsm:ExchangedDocumentContext>
  <rsm:ExchangedDocument>
    <ram:ID>INV-42</ram:ID>
    <ram:IssueDateTime><udt:DateTimeString format="102">20260115</udt:DateTimeString></ram:IssueDateTime>
  </rsm:ExchangedDocument>
  <rsm:SupplyChainTradeTransaction>
    <ram:IncludedSupplyChainTradeLineItem>
      <ram:AssociatedDocumentLineDocument><ram:LineID>1</ram:LineID></ram:AssociatedDocumentLineDocument>
      <ram:SpecifiedTradeProduct><ram:Name>Widget</ram:Name></ram:SpecifiedTradeProduct>
      <ram:SpecifiedLineTradeAgreement>
        <ram:NetPriceProductTradePrice><ram:ChargeAmount>50.00</ram:ChargeAmount></ram:NetPriceProductTradePrice>
      </ram:SpecifiedLineTradeAgreement>
      <ram:SpecifiedLineTradeDelivery><ram:BilledQuantity unitCode="C62">2</ram:BilledQuantity></ram:SpecifiedLineTradeDelivery>
      <ram:SpecifiedLineTradeSettlement>
        <ram:ApplicableTradeTax><ram:TypeCode>VAT</ram:TypeCode><ram:CategoryCode>S</ram:CategoryCode><ram:RateApplicablePercent>10.00</ram:RateApplicablePercent></ram:ApplicableTradeTax>
        <ram:SpecifiedTradeSettlementLineMonetarySummation><ram:LineTotalAmount>100.00</ram:LineTotalAmount></ram:SpecifiedTradeSettlementLineMonetarySummation>
      </ram:SpecifiedLineTradeSettlement>
    </ram:IncludedSupplyChainTradeLineItem>
    <ram:ApplicableHeaderTradeAgreement>
      <ram:SellerTradeParty><ram:Name>Acme</ram:Name></ram:SellerTradeParty>
      <ram:BuyerTradeParty><ram:Name>Globex</ram:Name></ram:BuyerTradeParty>
    </ram:ApplicableHeaderTradeAgreement>
    <ram:ApplicableHeaderTradeDelivery/>
    <ram:ApplicableHeaderTradeSettlement>
      <ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>
      <ram:ApplicableTradeTax>
        <ram:CalculatedAmount>10.00</ram:CalculatedAmount>
        <ram:TypeCode>VAT</ram:TypeCode>
        <ram:BasisAmount>100.00</ram:BasisAmount>
        <ram:CategoryCode>S</ram:CategoryCode>
        <ram:RateApplicablePercent>10.00</ram:RateApplicablePercent>
      </ram:ApplicableTradeTax>
      <ram:SpecifiedTradeSettlementHeaderMonetarySummation>
        <ram:LineTotalAmount>100.00</ram:LineTotalAmount>
        <ram:TaxBasisTotalAmount>100.00</ram:TaxBasisTotalAmount>
        <ram:TaxTotalAmount currencyID="EUR">10.00</ram:TaxTotalAmount>
        <ram:GrandTotalAmount>110.00</ram:GrandTotalAmount>
        <ram:DuePayableAmount>110.00</ram:DuePayableAmount>
      </ram:SpecifiedTradeSettlementHeaderMonetarySummation>
    </ram:ApplicableHeaderTradeSettlement>
  </rsm:SupplyChainTradeTransaction>
</rsm:CrossIndustryInvoice>`

func attachEinvoiceToTestPDF(t *testing.T, pdfPath, name, xmlContent string) {
	t.Helper()

	attachmentPath := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(attachmentPath, []byte(xmlContent), 0o644); err != nil {
		t.Fatalf("write attachment: %v", err)
	}
	if err := api.AddAttachmentsFile(context.Background(), pdfPath, pdfPath, []string{attachmentPath}, false, nil); err != nil {
		t.Fatalf("attach %s: %v", name, err)
	}
}

func writeEinvoiceToolPDF(t *testing.T, path, name, xmlContent string) {
	t.Helper()

	writeConformanceTestPDF(t, path)
	attachEinvoiceToTestPDF(t, path, name, xmlContent)
}

func einvoiceRequest(inputs []string, mode string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDPDFEinvoice,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func TestEinvoiceManifest(t *testing.T) {
	tool := NewEinvoiceTool()
	manifest := tool.Manifest()

	if manifest.ToolID != ToolIDPDFEinvoice || manifest.Domain != "pdf" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if len(manifest.InputExtensions) != 1 || manifest.InputExtensions[0] != "pdf" {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if len(manifest.OutputExtensions) != 1 || manifest.OutputExtensions[0] != "json" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
}

func TestEinvoicePlanWritesOneJSONReportPerInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)

	tool := NewEinvoiceTool()
	plan, err := tool.Plan(context.Background(), einvoiceRequest([]string{input}, "single", nil))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if got, want := plan.Outputs[0].OutputPath, filepath.Join(dir, "doc_invoice.json"); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
	if _, statErr := os.Stat(plan.Outputs[0].OutputPath); !os.IsNotExist(statErr) {
		t.Fatal("planning must not write the report")
	}
}

func TestEinvoicePlanRejectsUnknownOption(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)

	tool := NewEinvoiceTool()
	_, err := tool.Plan(context.Background(), einvoiceRequest([]string{input}, "single", map[string]any{
		"profile": "en16931",
	}))
	if err == nil || !strings.Contains(err.Message, "profile") {
		t.Fatalf("error = %+v, want an unknown-option rejection", err)
	}
}

func TestEinvoiceExecuteSingleWritesReportWithoutRewritingInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeEinvoiceToolPDF(t, input, "factur-x.xml", einvoiceToolXML)
	before := fileSHA256(t, input)

	tool := NewEinvoiceTool()
	item, err := tool.ExecuteSingle(context.Background(), einvoiceRequest([]string{input}, "single", nil))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !item.Success {
		t.Fatalf("item failed: %+v", item)
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input PDF changed: %s -> %s", before, after)
	}

	payload, readErr := os.ReadFile(item.OutputPath)
	if readErr != nil {
		t.Fatalf("read report: %v", readErr)
	}
	var report engine.EinvoiceReport
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.Invoice.Number != "INV-42" || report.Invoice.Currency != "EUR" {
		t.Fatalf("report invoice = %+v", report.Invoice)
	}
	if report.Invoice.Totals.GrandTotal != "110.00" {
		t.Fatalf("totals = %+v", report.Invoice.Totals)
	}
	if report.Summary.Fail != 0 {
		t.Fatalf("summary = %+v, checks = %+v", report.Summary, report.Checks)
	}

	// Details must describe the same report the file contains.
	if item.Details["profile"] != report.Profile || item.Details["attachmentName"] != "factur-x.xml" {
		t.Fatalf("details identity = %+v", item.Details)
	}
	if item.Details["valid"] != true {
		t.Fatalf("details valid = %v", item.Details["valid"])
	}
	checks, ok := item.Details["checks"].([]engine.EinvoiceCheck)
	if !ok || len(checks) != len(report.Checks) {
		t.Fatalf("details checks = %#v", item.Details["checks"])
	}
	summary, ok := item.Details["summary"].(map[string]any)
	if !ok || summary["fail"] != report.Summary.Fail {
		t.Fatalf("details summary = %#v", item.Details["summary"])
	}
	invoice, ok := item.Details["invoice"].(engine.EinvoiceInvoice)
	if !ok || invoice.Number != report.Invoice.Number {
		t.Fatalf("details invoice = %#v", item.Details["invoice"])
	}
	if _, found := item.Details["note"]; !found {
		t.Fatal("details must carry the non-certification note")
	}
}

func TestEinvoicePartialBatchKeepsGoodAndFailsBad(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pdf")
	plain := filepath.Join(dir, "plain.pdf")
	writeEinvoiceToolPDF(t, good, "factur-x.xml", einvoiceToolXML)
	writeConformanceTestPDF(t, plain)

	tool := NewEinvoiceTool()
	items, err := tool.ExecuteBatch(context.Background(), einvoiceRequest([]string{good, plain}, "batch", nil), nil)
	if err == nil || err.DetailCode != engine.ErrorCodeEinvoiceFailed {
		t.Fatalf("batch error = %+v, want %s", err, engine.ErrorCodeEinvoiceFailed)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if !items[0].Success || items[0].Details["valid"] != true {
		t.Fatalf("good item = %+v", items[0])
	}
	if items[1].Success || items[1].Error == nil || items[1].Error.DetailCode != engine.ErrorCodeEinvoiceNotFound {
		t.Fatalf("plain item = %+v, want a typed not-found failure", items[1])
	}
	if _, statErr := os.Stat(items[0].OutputPath); statErr != nil {
		t.Fatalf("good report missing: %v", statErr)
	}
	if _, statErr := os.Stat(items[1].OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("plain report must not exist, stat = %v", statErr)
	}
	fileErrors, ok := err.Details["fileErrors"].([]map[string]any)
	if !ok || len(fileErrors) != 1 {
		t.Fatalf("fileErrors = %#v", err.Details["fileErrors"])
	}
}

func TestEinvoiceSingleRejectsPlainPDFWithTypedError(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "plain.pdf")
	writeConformanceTestPDF(t, input)

	tool := NewEinvoiceTool()
	item, err := tool.ExecuteSingle(context.Background(), einvoiceRequest([]string{input}, "single", nil))
	if err == nil || err.DetailCode != engine.ErrorCodeEinvoiceNotFound {
		t.Fatalf("error = %+v, want %s", err, engine.ErrorCodeEinvoiceNotFound)
	}
	if item.Success || item.Error == nil {
		t.Fatalf("item = %+v, want a failure", item)
	}
}
