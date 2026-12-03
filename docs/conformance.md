# PDF/A and PDF/UA conformance

**Home → PDF → Conformance** inspects a PDF against one of five profiles and
writes `<name>_conformance.json` next to it (or in the chosen folder). It never
rewrites the input PDF: the report is the only output.

> The built-in result is a **readiness check**, not a certificate. Only the
> authoritative mode runs the reference validator (veraPDF); even that is a
> machine validation, not a legal certification of accessibility.

## Profiles

| Profile | Standard | Profile name for veraPDF |
| --- | --- | --- |
| `pdfa-1b` | PDF/A-1b (ISO 19005-1) | `1b` |
| `pdfa-2b` | PDF/A-2b (ISO 19005-2) | `2b` |
| `pdfa-3b` | PDF/A-3b (ISO 19005-3) | `3b` |
| `pdfa-4` | PDF/A-4 (ISO 19005-4, base) | `4` |
| `pdfua-1` | PDF/UA-1 (ISO 14289-1) | `ua1` |

An unknown profile is a typed `CONFORMANCE_PROFILE_INVALID` error. The profile
is a target, not a promise: readiness reports what it can prove and marks the
rest `unknown`.

## Modes

### Readiness (default)

No external binary. pdfcpu reads the document catalog, the XMP metadata stream
and the font list. Each check is reported as `pass`, `fail`, `warn` or
`unknown` with a concrete reason; nothing is a silent pass.

| Check | PDF/A | PDF/UA-1 |
| --- | --- | --- |
| `xmp-identification` — `pdfaid:part`/`pdfaid:conformance` (or `pdfuaid:part`) matches the profile | fail if missing or mismatched | fail if `pdfuaid:part` is not 1 |
| `output-intent` — catalog `OutputIntents` with an embedded ICC profile | fail if missing | warn: PDF/UA does not require one |
| `fonts-embedded` — pdfcpu reports every font as embedded | fail if a font is not embedded | fail if a font is not embedded |
| `encryption` — the file opened without a password | pass | pass |
| `tagged-structure` — `StructTreeRoot` and `MarkInfo/Marked=true` | warn: not required at level b/base | fail |
| `language` — catalog `/Lang` | warn: not required at level b/base | fail |
| `figure-alt-text` — tagged `/Figure` elements with `/Alt` | warn if a figure has no `/Alt` | fail if a figure has no `/Alt` |

The figure check is best effort. It walks the `StructTreeRoot` `K` tree and
counts elements whose `/S` is `/Figure`; figures drawn inside form XObjects or
in untagged content are not visible to it. The report states that limitation
and uses `unknown` when the tree cannot be read.

If pdfcpu cannot enumerate the fonts, `fonts-embedded` is `unknown`, never
`pass`. An encrypted input stops with `PDF_PROTECTED_INPUT`; pdfcpu cannot
inspect it without the password.

### Authoritative (veraPDF)

Install Java 8-21 and the veraPDF CLI so `verapdf` is on `PATH`. The tool runs:

```text
verapdf -f <flavour> --format json <file>
```

with a three-minute timeout. A non-zero exit is expected when the file fails;
the JSON report is still parsed. A start failure, a timeout or unreadable JSON
is `CONFORMANCE_ENGINE_FAILED`, not a conformance failure. Without veraPDF the
plan stops with `CONFORMANCE_ENGINE_REQUIRED` and the same install guidance.

The JSON parser reads the machine-readable report
(`report.jobs[].validationResult[].details.ruleSummaries[]`) and maps each failed
rule to `failedRules[]`:

```json
{
  "ruleId": "6.1.2-1",
  "description": "…",
  "specification": "ISO 19005-2:2011",
  "clause": "6.1.2",
  "testNumber": 1,
  "failedChecks": 2,
  "context": "page 1",
  "location": "/Pages/Page",
  "errorMessage": "…"
}
```

## Report shape

```json
{
  "profile": "pdfa-2b",
  "mode": "readiness",
  "authoritative": false,
  "fileName": "document.pdf",
  "checks": [
    { "id": "xmp-identification", "label": "…", "status": "pass", "reason": "…" }
  ],
  "failedRules": [],
  "summary": { "pass": 4, "fail": 2, "warn": 1, "unknown": 0 }
}
```

The same checks and failed rules are returned in `JobResultItem.Details`, so
the page renders the result without re-reading the PDF. A PDF that is not ready
or not compliant is still a **successful inspection**: the item succeeds because
the report was produced, and the verdict lives in the report.

## Decision: readiness and validation only

We keep this tool as a **readiness check plus an optional veraPDF validation**.
We do **not** ship PDF/UA remediation (auto-tagging, reading-order repair, alt-text
authoring): a wrong tag is worse than an honest "not tagged", and remediation is a
product of its own. Auto-tagging would change the trust model of this tool from
"tells you what is wrong" to "claims it fixed it", which requires a different
review and liability story.

What would change the decision: a validated remediation engine that preserves
text (not a rasterising flatten), an authoritative reading-order model, and a
deliberate product decision to support accessibility claims with the legal review
that implies. Until then, the copy stays "readiness check, not a certificate".

## Boundaries

- No network access; veraPDF is detected, never downloaded.
- No PDF rewriting, no metadata fixing, no OCR.
- Readiness cannot prove every PDF/A or PDF/UA clause; it checks a meaningful
  subset and names its blind spots.
- veraPDF's machine checks do not judge alt-text quality, reading order or
  heading semantics. It is not a legal certification.
