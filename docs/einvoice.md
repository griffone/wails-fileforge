# Factur-X and ZUGFeRD e-invoice inspection

**Home → PDF → E-Invoice** reads the CII invoice XML embedded in a PDF and
writes `<name>_invoice.json` next to it (or in the chosen folder). It never
rewrites the input PDF: the report is the only output.

> This is a **structural and arithmetic inspection**, not an EN 16931 or
> Schematron certification. It parses the invoice, names the profile and
> re-adds the totals; it does not validate the document against the full
> business-rule set.

## Finding the invoice

A Factur-X or ZUGFeRD file is a PDF/A-3 with one embedded XML attachment. The
inspector reads the `EmbeddedFiles` name tree and looks for:

| Signal | What it accepts |
| --- | --- |
| Attachment name | `factur-x.xml` or `ZUGFeRD-invoice.xml`, compared case-insensitively. The name is a hint, never proof. |
| XML root | `CrossIndustryInvoice` in the CII namespace. An attachment with any other name is still accepted when its root is CII. |

A name-matched attachment must be well-formed XML with the CII root; anything
else is reported as a typed error instead of a generic "not found".

## What is parsed

Paths are relative to `rsm:CrossIndustryInvoice`; the parser matches local
names, so any namespace prefix works.

| Field | CII path |
| --- | --- |
| Profile (BT-24) | `ExchangedDocumentContext/GuidelineSpecifiedDocumentContextParameter/ID` |
| Invoice number | `ExchangedDocument/ID` |
| Issue date | `ExchangedDocument/IssueDateTime/DateTimeString` (format `102` is normalised to ISO 8601) |
| Seller / buyer | `SupplyChainTradeTransaction/ApplicableHeaderTradeAgreement/{Seller,Buyer}TradeParty/Name` |
| Currency | `ApplicableHeaderTradeSettlement/InvoiceCurrencyCode` |
| Line items | `IncludedSupplyChainTradeLineItem`: `AssociatedDocumentLineDocument/LineID`, `SpecifiedTradeProduct/Name`, `SpecifiedLineTradeDelivery/BilledQuantity`, `SpecifiedLineTradeAgreement/NetPriceProductTradePrice/ChargeAmount`, `SpecifiedLineTradeSettlement/SpecifiedTradeSettlementLineMonetarySummation/LineTotalAmount` |
| Tax breakdown | `ApplicableHeaderTradeSettlement/ApplicableTradeTax`: `CategoryCode`, `RateApplicablePercent`, `BasisAmount`, `CalculatedAmount` |
| Totals (BG-22) | `SpecifiedTradeSettlementHeaderMonetarySummation`: `LineTotalAmount`, `TaxBasisTotalAmount`, `TaxTotalAmount`, `GrandTotalAmount`, `TotalPrepaidAmount`, `DuePayableAmount` |

## Profiles

| Profile | Recognised URN suffix |
| --- | --- |
| MINIMUM | `:minimum` |
| BASIC WL | `:basicwl` |
| BASIC | `:basic` |
| EN 16931 | `urn:cen.eu:en16931:2017` (also `:en16931`) |
| EXTENDED | `:extended` |

The suffix is checked from most to least specific because the BASIC and
EXTENDED URNs also contain `en16931`. Both `urn:factur-x.eu:1p0:*` and
`urn:zugferd.de:2p0:*` forms are accepted. A present but unknown URN (for
example an XRechnung reference profile) is a typed
`EINVOICE_PROFILE_UNKNOWN` error; a missing profile is a failed identifier
check.

## Checks

Every check reports `pass`, `fail` or `warn` with the numbers it used. Money is
compared with an absolute tolerance of `0.01`.

| Check | Rule |
| --- | --- |
| `required-identifiers` | Invoice number, issue date, seller, buyer, currency and profile are present. |
| `line-total-sum` | The sum of line `LineTotalAmount` equals the header line total. |
| `tax-amounts` | Each tax `CalculatedAmount` equals `BasisAmount × RateApplicablePercent / 100`. |
| `tax-total-sum` | The sum of tax `CalculatedAmount` equals the header `TaxTotalAmount`. |
| `grand-total` | `GrandTotalAmount` equals `TaxBasisTotalAmount + TaxTotalAmount`. |
| `due-payable` | `DuePayableAmount` equals `GrandTotalAmount − TotalPrepaidAmount`, when a prepaid amount is present. |
| `currency-consistency` | Every amount that declares a currency uses the invoice currency (or the accounting tax currency). |
| `pdfa3-wrapper` | The XMP metadata declares `pdfaid:part=3`. This is a **warn**, not a failure. |

A check is a `warn` when the source data cannot support it: MINIMUM and BASIC WL
omit lines, MINIMUM omits the VAT breakdown, a normal invoice may omit prepaid.
A failed check still produces a report; the job item succeeds because the
inspection ran.

## Typed errors

| Code | When |
| --- | --- |
| `EINVOICE_NOT_FOUND` | The PDF has no embedded files, or none of them is a CII invoice. |
| `EINVOICE_XML_INVALID` | A name-matched attachment is not well-formed XML, is empty or is larger than 32 MiB. |
| `EINVOICE_NOT_CII` | The attachment is XML but its root is not `CrossIndustryInvoice`. |
| `EINVOICE_PROFILE_UNKNOWN` | The guideline URN does not match a known profile. |
| `PDF_PROTECTED_INPUT` | The PDF is encrypted; unlock it first. |

## Decision: inspector, not a certifier

We keep this tool as a **structural and arithmetic inspector**. We do **not**
integrate the full EN 16931 Schematron rule set, so the output never claims
compliance. A certification claim needs the official ruleset, a maintained
Schematron engine, and a support commitment for every rule change; the current
inspector catches the real-world mistakes (missing identifiers, broken totals,
wrong tax arithmetic) without pretending to be an authority.

What would change the decision: an officially maintained EN 16931 Schematron
package with a validated execution engine, a decision to support business
customers who need a compliance statement, and a support process for rule
updates. Until then, the copy stays "structural inspection, not certification".

## Limits

- One embedded XML is parsed per PDF, at most 32 MiB.
- The root-based fallback scans at most 64 attachments when no well-known name
  is present.
- The input PDF is only read. Its SHA-256 stays identical after a run.
- No Schematron rules, no signature or PAdES checks, no certificate chain.
