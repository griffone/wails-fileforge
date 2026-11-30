package insights

// baselineMinutes maps a registered tool id to the conservative number of
// minutes a person would need to reproduce one successful item by hand. The
// dashboard multiplies it by the successful items of each tool to estimate time
// saved. The table is deliberately conservative: it assumes the user is already
// familiar with the manual workflow and does not include setup, uploading or
// reading the output.
//
// The values are estimates, not measurements. A tool that is missing from this
// table is never guessed: its successful items are reported through
// ItemsWithoutBaseline instead. Add an entry only together with the manual
// equivalent it assumes.
var baselineMinutes = map[string]float64{
	"tool.audio.convert":      2,   // open an audio editor, re-encode one track and export it
	"tool.audio.extract":      1,   // extract one audio track from a video with a converter
	"tool.audio.normalize":    8,   // analyze loudness and apply gain staging to one track
	"tool.doc.docx_to_pdf":    2,   // open one document and export a print-ready PDF
	"tool.doc.md_to_pdf":      6,   // format Markdown and typeset it into a PDF
	"tool.image.annotate":     3,   // redraw arrows, text or blur over one image
	"tool.image.background":   6,   // mask the subject and remove one image background by hand
	"tool.image.compress":     1,   // re-export one image at a smaller size
	"tool.image.convert":      0.5, // re-save one image in another format
	"tool.image.crop":         1,   // crop one image in an editor
	"tool.image.ocr":          4,   // read the text out of one image and retype it
	"tool.image.upscale":      2,   // enlarge one image with an editor
	"tool.image.watermark":    2,   // place and size a watermark over one image
	"tool.pdf.crop":           2,   // trim the page margins of one PDF by hand
	"tool.pdf.extract_images": 2,   // export every image from one PDF one by one
	"tool.pdf.images":         4,   // lay out images into a multi-page PDF
	"tool.pdf.merge":          2,   // combine PDFs in a viewer and save the result
	"tool.pdf.ocr":            6,   // run OCR on one PDF and retype the recognized text
	"tool.pdf.optimize":       2,   // recompress one PDF with a print or web preset
	"tool.pdf.remove_pages":   1,   // delete selected pages in a PDF viewer
	"tool.pdf.reorder":        2,   // drag pages into a new order and save
	"tool.pdf.rotate":         1,   // rotate pages and save
	"tool.pdf.split":          3,   // split one PDF into separate files by hand
	"tool.pdf.to_docx":        5,   // reconstruct one PDF as an editable document
	"tool.video.audio_sync":   10,  // align an external audio track to the video by ear
	"tool.video.convert":      5,   // transcode one clip with an encoder and export
	"tool.video.merge":        8,   // join clips on a timeline and re-encode
	"tool.video.transcribe":   15,  // listen through one clip and type its transcript
	"tool.video.trim":         4,   // cut one clip on a timeline and export
	"tool.web.download":       2,   // find the file on its page and download it by hand
}
