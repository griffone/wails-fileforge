// Package tooloptions is the single source of truth for the option keys each
// tool planner reads.
//
// The headless CLI and the local MCP server both reject an option a tool does
// not read instead of letting the planner silently ignore it. Keeping the map in
// one package means the two entry points cannot drift apart.
package tooloptions

import "sort"

// common are accepted by every tool. Every tool writes relative to a
// directory, so outputDir is universal. outputPath is not: a tool whose planner
// never reads it must reject it instead of silently writing elsewhere, so it is
// listed per tool in toolKeys.
var common = []string{"outputDir"}

// toolKeys mirrors the option keys each tool planner reads. Keep it in sync
// when a tool starts reading a new option.
var toolKeys = map[string][]string{
	"tool.pdf.merge":          {"inputPageRanges", "outputPath"},
	"tool.pdf.split":          {"strategy", "ranges", "pagesPerFile"},
	"tool.pdf.crop":           {"cropPreset", "pageSelection", "margins", "outputPath"},
	"tool.pdf.optimize":       {"compress", "targetSizeBytes", "metadata", "outputPath"},
	"tool.pdf.ocr":            {"language", "dpi", "textSidecar", "outputPath"},
	"tool.pdf.images":         {"pageSize", "orientation", "columns", "rows", "marginMm", "gapMm", "fit", "slots", "outputPath"},
	"tool.pdf.to_docx":        {"outputPath"},
	"tool.pdf.rotate":         {"pageSelection", "angle"},
	"tool.pdf.remove_pages":   {"pageSelection"},
	"tool.pdf.reorder":        {"order"},
	"tool.pdf.extract_images": {"pageSelection"},
	"tool.pdf.to_images":      {"format", "dpi", "pages", "quality", "colorMode", "transparent"},
	"tool.pdf.stamp":          {"mode", "pageSelection", "anchor", "fontSize", "color", "opacity", "margin", "textFormat", "startNumber", "prefix", "suffix", "separator", "padding", "text", "imagePath", "rotation", "diagonal", "repeat", "placement", "x", "y", "scale"},
	"tool.pdf.nup":            {"perSheet", "paper", "orientation", "border", "booklet", "binding"},
	"tool.pdf.forms":          {"mode", "values", "formData", "csvPath", "csvData", "lock"},
	"tool.pdf.conformance":    {"profile", "mode"},
	"tool.pdf.einvoice":       {},
	"tool.pdf.protect":        {"mode", "userPassword", "ownerPassword", "encryption", "permissions"},
	"tool.pdf.flatten":        {"mode"},
	"tool.doc.md_to_pdf":      {"pageSize", "orientation", "margins", "header", "footer", "outputPath"},
	"tool.doc.docx_to_pdf":    {"pageSelection", "pdfa", "outputPath"},
	"tool.doc.to_markdown":    {"extractImages", "headingStyle", "tableStyle", "frontMatter", "ocrScannedPdf", "writeReport", "maxPages", "outputPath"},

	"tool.image.convert":    {"format", "longestEdge", "width", "height", "quality", "avifQuality", "avifSpeed", "rotate", "stripMetadata", "flipH", "flipV", "background", "outputPath"},
	"tool.image.crop":       {"x", "y", "width", "height", "ratioPreset", "outputWidth", "outputHeight", "rotate", "flipH", "flipV", "format", "outputPath"},
	"tool.image.annotate":   {"operations", "format", "outputPath"},
	"tool.image.compress":   {"targetSizeBytes", "format", "quality", "avifQuality", "avifSpeed", "maxDimension", "allowDownscale", "stripMetadata", "background", "outputPath"},
	"tool.image.watermark":  {"kind", "text", "logoPath", "anchor", "color", "opacity", "bold", "tile", "scalePercent", "rotationDegrees", "marginPercent", "quality", "format", "outputPath"},
	"tool.image.ocr":        {"language", "dpi", "writePdf"},
	"tool.image.background": {"backgroundColor"},
	"tool.image.upscale":    {"scale", "model", "modelPath", "tileSize", "format", "quality"},
	"tool.image.anonymize":  {"method", "strength", "scoreThreshold", "expand", "format"},
	"tool.image.resize":     {"mode", "longestEdge", "width", "height", "percent", "fit", "allowUpscale", "format", "quality", "avifQuality", "avifSpeed", "metadata"},

	"tool.video.convert":       {"targetFormat", "qualityPreset", "resolution", "bitrateKbps", "removeAudio", "targetSizeBytes", "outputPath"},
	"tool.video.trim":          {"startTime", "endTime", "trimMode", "targetFormat", "qualityPreset", "targetSizeBytes", "outputPath"},
	"tool.video.merge":         {"mergeMode", "transition", "transitionDuration", "targetFormat", "qualityPreset", "removeAudio", "targetSizeBytes", "outputPath"},
	"tool.video.transcribe":    {"language", "whisperPath", "modelPath", "formats"},
	"tool.video.audio_sync":    {"mode", "sourcePath", "offsetSeconds", "sourceStartSeconds", "segments", "originalAudio", "originalGainDb", "sourceGainDb", "audioBitrateKbps", "normalize", "outputPath"},
	"tool.video.gif":           {"start", "duration", "fps", "width", "dither", "loop"},
	"tool.video.contact_sheet": {"rows", "cols", "thumbWidth", "interval", "format", "quality"},
	"tool.video.anonymize":     {"frameStep", "method", "strength", "scoreThreshold", "expand", "outputPath"},

	"tool.audio.extract":   {"format", "bitrateKbps", "startTime", "endTime", "outputPath"},
	"tool.audio.convert":   {"format", "bitrateKbps", "outputPath"},
	"tool.audio.normalize": {"bitrateKbps", "targetLufs", "truePeak", "outputPath"},
	"tool.audio.chapters":  {"mode", "noiseDb", "minSilence", "minChapter", "minutes", "padIndex", "naming", "format"},
	"tool.audio.tags":      {"mode", "fields", "perFile"},

	"tool.web.download": {"kind", "maxHeight", "audioBitrateKbps", "items", "outputPath"},

	"tool.files.checksum": {"algorithms", "mode", "writeSidecar", "sidecarPath"},
	"tool.files.rename":   {"template", "start", "step", "pad", "case", "normalize", "scope", "confirmPlan"},
	"tool.files.archive":  {"format", "level", "password", "encryptHeaders", "includeHidden", "followSymlinks"},
	"tool.files.extract":  {"mode", "password", "extractSymlinks"},
}

// nonRememberedTools lists the tools whose options must never be persisted by
// the desktop option memory, a named preset or the last-submitted-request
// snapshot. A password is part of the request, so remembering the request
// would put it on disk.
//
// The frontend mirrors this list in utils/tool-options.ts; the Go copy is the
// contract the CLI and MCP surfaces read.
var nonRememberedTools = map[string]struct{}{
	"tool.pdf.protect":   {},
	"tool.files.archive": {},
	"tool.files.extract": {},
}

// passwordOptionKeys are the option keys whose value is a secret. They are
// checked before the per-tool allowlist so a preset can never persist a
// password, even for a tool that does not read that key.
var passwordOptionKeys = map[string]struct{}{
	"password":      {},
	"userPassword":  {},
	"ownerPassword": {},
}

// RememberOptions reports whether the desktop may persist a tool's option
// values between runs. A tool that handles a secret returns false.
func RememberOptions(toolID string) bool {
	_, excluded := nonRememberedTools[toolID]

	return !excluded
}

// IsPasswordKey reports whether an option key names a secret value that must
// never be written to an option store or a shareable preset file.
func IsPasswordKey(key string) bool {
	_, secret := passwordOptionKeys[key]

	return secret
}

// KnownKeys returns the sorted allowed keys for a tool. found is false for a
// tool this catalog does not know yet; the caller then trusts the plan instead
// of rejecting an option it cannot classify.
func KnownKeys(toolID string) (keys []string, found bool) {
	specific, found := toolKeys[toolID]
	if !found {
		return nil, false
	}

	keys = append(keys, common...)
	keys = append(keys, specific...)
	sort.Strings(keys)

	return keys, true
}

// UnknownKey returns the first option key the tool does not read, or "" when
// every key is allowed. found is false for an uncatalogued tool.
func UnknownKey(toolID string, options map[string]any) (unknown string, keys []string, found bool) {
	keys, found = KnownKeys(toolID)
	if !found {
		return "", nil, false
	}

	allowed := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		allowed[key] = struct{}{}
	}

	unknownKeys := make([]string, 0, len(options))
	for key := range options {
		if _, ok := allowed[key]; !ok {
			unknownKeys = append(unknownKeys, key)
		}
	}
	if len(unknownKeys) == 0 {
		return "", keys, true
	}
	sort.Strings(unknownKeys)

	return unknownKeys[0], keys, true
}
