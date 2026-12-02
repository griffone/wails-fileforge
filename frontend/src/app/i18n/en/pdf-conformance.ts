/**
 * PDF conformance page: PDF/A and PDF/UA readiness plus optional veraPDF.
 */
export const pdfConformanceEn = {
  'pdfConformance.page.eyebrow': 'PDF · Conformance',
  'pdfConformance.page.titleLead': 'Check PDF/A and PDF/UA',
  'pdfConformance.page.titleTail': 'readiness',
  'pdfConformance.page.sub':
    'Inspect the structure, fonts, tagging and XMP identification of a PDF, and write a JSON report. When veraPDF is installed, run the authoritative validator instead.',
  'pdfConformance.output.sub':
    'Writes <name>_conformance.json next to the PDF. The input PDF is never modified.',
  'pdfConformance.action.idle': 'Add PDFs to continue',
  'pdfConformance.action.one': 'Check conformance',
  'pdfConformance.action.many': 'Check conformance on {count} PDFs',
  'pdfConformance.action.busy': 'Working…',
  'pdfConformance.helper.addOne': 'Add at least one PDF.',

  'pdfConformance.profile.label': 'Profile',
  'pdfConformance.profile.help':
    'The profile is the target standard. The report still says what could only be checked best effort.',
  'pdfConformance.profile.pdfa-1b': 'PDF/A-1b',
  'pdfConformance.profile.pdfa-2b': 'PDF/A-2b',
  'pdfConformance.profile.pdfa-3b': 'PDF/A-3b',
  'pdfConformance.profile.pdfa-4': 'PDF/A-4',
  'pdfConformance.profile.pdfua-1': 'PDF/UA-1',

  'pdfConformance.mode.label': 'Check mode',
  'pdfConformance.mode.readiness': 'Readiness',
  'pdfConformance.mode.readiness.help':
    'Built-in inspection: XMP identifier, output intent, embedded fonts, encryption, tagging, language and figure alt text. No external binary.',
  'pdfConformance.mode.authoritative': 'Authoritative',
  'pdfConformance.mode.authoritative.help':
    'Runs veraPDF with the selected flavour and maps its failed rules. Java 8-21 is required.',
  'pdfConformance.mode.authoritative.unavailable':
    'veraPDF is not installed, so authoritative mode is unavailable. Install Java 8-21 and the veraPDF CLI to enable it.',
  'pdfConformance.note.readiness':
    'The built-in result is a readiness check, not a certification; only veraPDF authoritative mode runs the reference validator.',

  'pdfConformance.results.title': 'Results',
  'pdfConformance.results.sub':
    'Per-check status and, in authoritative mode, the failed veraPDF rules.',
  'pdfConformance.results.meta': '{profile} · {mode}',
  'pdfConformance.results.check': 'Check',
  'pdfConformance.results.status': 'Status',
  'pdfConformance.results.reason': 'Reason',
  'pdfConformance.results.failedRules': '{count} failed rules',
  'pdfConformance.results.noFailedRules': 'No failed rules.',
  'pdfConformance.results.verdict.ready': 'Ready',
  'pdfConformance.results.verdict.notReady': 'Not ready',
  'pdfConformance.results.verdict.compliant': 'Compliant',
  'pdfConformance.results.verdict.nonCompliant': 'Not compliant',
  'pdfConformance.results.ruleContext': 'Context: {context}',

  'pdfConformance.status.pass': 'Pass',
  'pdfConformance.status.fail': 'Fail',
  'pdfConformance.status.warn': 'Warn',
  'pdfConformance.status.unknown': 'Unknown',
} as const;
