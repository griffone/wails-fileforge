package insights

import "sort"

// baseline is one documented manual equivalent: how long a person who already
// knows the workflow needs to reproduce one successful item by hand, and a
// short sentence describing that work. The dashboard multiplies Minutes by the
// successful items of the tool to estimate time saved, and the methodology
// disclosure shows the sentence so the number can be judged, not just read.
//
// The values are estimates, not measurements. A tool that is missing from this
// table is never guessed: its successful items are reported through
// ItemsWithoutBaseline instead. Add an entry only together with the manual
// equivalent it assumes.
type baseline struct {
	Minutes          float64
	ManualEquivalent string
}

var baselines = map[string]baseline{
	"tool.audio.convert": {
		Minutes:          2,
		ManualEquivalent: "open an audio editor, re-encode one track and export it",
	},
	"tool.audio.extract": {
		Minutes:          1,
		ManualEquivalent: "extract one audio track from a video with a converter",
	},
	"tool.audio.normalize": {
		Minutes:          8,
		ManualEquivalent: "analyze loudness and apply gain staging to one track",
	},
	"tool.doc.docx_to_pdf": {
		Minutes:          2,
		ManualEquivalent: "open one document and export a print-ready PDF",
	},
	"tool.doc.md_to_pdf": {
		Minutes:          6,
		ManualEquivalent: "format Markdown and typeset it into a PDF",
	},
	"tool.image.annotate": {
		Minutes:          3,
		ManualEquivalent: "redraw arrows, text or blur over one image",
	},
	"tool.image.background": {
		Minutes:          6,
		ManualEquivalent: "mask the subject and remove one image background by hand",
	},
	"tool.image.compress": {
		Minutes:          1,
		ManualEquivalent: "re-export one image at a smaller size",
	},
	"tool.image.convert": {
		Minutes:          0.5,
		ManualEquivalent: "re-save one image in another format",
	},
	"tool.image.crop": {
		Minutes:          1,
		ManualEquivalent: "crop one image in an editor",
	},
	"tool.image.ocr": {
		Minutes:          4,
		ManualEquivalent: "read the text out of one image and retype it",
	},
	"tool.image.upscale": {
		Minutes:          2,
		ManualEquivalent: "enlarge one image with an editor",
	},
	"tool.image.watermark": {
		Minutes:          2,
		ManualEquivalent: "place and size a watermark over one image",
	},
	"tool.pdf.crop": {
		Minutes:          2,
		ManualEquivalent: "trim the page margins of one PDF by hand",
	},
	"tool.pdf.extract_images": {
		Minutes:          2,
		ManualEquivalent: "export every image from one PDF one by one",
	},
	"tool.pdf.images": {
		Minutes:          4,
		ManualEquivalent: "lay out images into a multi-page PDF",
	},
	"tool.pdf.merge": {
		Minutes:          2,
		ManualEquivalent: "combine PDFs in a viewer and save the result",
	},
	"tool.pdf.nup": {
		Minutes:          3,
		ManualEquivalent: "impose pages two or four at a time in a copier dialog",
	},
	"tool.pdf.ocr": {
		Minutes:          6,
		ManualEquivalent: "run OCR on one PDF and retype the recognized text",
	},
	"tool.pdf.optimize": {
		Minutes:          2,
		ManualEquivalent: "recompress one PDF with a print or web preset",
	},
	"tool.pdf.remove_pages": {
		Minutes:          1,
		ManualEquivalent: "delete selected pages in a PDF viewer",
	},
	"tool.pdf.reorder": {
		Minutes:          2,
		ManualEquivalent: "drag pages into a new order and save",
	},
	"tool.pdf.rotate": {
		Minutes:          1,
		ManualEquivalent: "rotate pages and save",
	},
	"tool.pdf.stamp": {
		Minutes:          2,
		ManualEquivalent: "add page numbers or a Bates sequence page by page",
	},
	"tool.pdf.split": {
		Minutes:          3,
		ManualEquivalent: "split one PDF into separate files by hand",
	},
	"tool.pdf.to_docx": {
		Minutes:          5,
		ManualEquivalent: "reconstruct one PDF as an editable document",
	},
	"tool.video.audio_sync": {
		Minutes:          10,
		ManualEquivalent: "align an external audio track to the video by ear",
	},
	"tool.video.convert": {
		Minutes:          5,
		ManualEquivalent: "transcode one clip with an encoder and export",
	},
	"tool.video.merge": {
		Minutes:          8,
		ManualEquivalent: "join clips on a timeline and re-encode",
	},
	"tool.video.transcribe": {
		Minutes:          15,
		ManualEquivalent: "listen through one clip and type its transcript",
	},
	"tool.video.trim": {
		Minutes:          4,
		ManualEquivalent: "cut one clip on a timeline and export",
	},
	"tool.web.download": {
		Minutes:          2,
		ManualEquivalent: "find the file on its page and download it by hand",
	},
}

// MethodologyEntry is one documented baseline shaped for the disclosure table.
type MethodologyEntry struct {
	ToolID           string
	MinutesPerItem   float64
	ManualEquivalent string
}

// Methodology returns every documented baseline sorted by tool id. The service
// enriches ToolID into a display name from the registry.
func Methodology() []MethodologyEntry {
	return methodologyRows(baselines)
}

// methodologyRows keeps the table ordering logic testable with an empty table.
func methodologyRows(table map[string]baseline) []MethodologyEntry {
	rows := make([]MethodologyEntry, 0, len(table))
	for toolID, entry := range table {
		rows = append(rows, MethodologyEntry{
			ToolID:           toolID,
			MinutesPerItem:   entry.Minutes,
			ManualEquivalent: entry.ManualEquivalent,
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ToolID < rows[j].ToolID })

	return rows
}
