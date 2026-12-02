package engine

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

type stampFixturePage struct {
	Text  string
	Paper string
	Color string
}

func writeStampFixture(t *testing.T, path string, pages []stampFixturePage) {
	t.Helper()

	var b strings.Builder
	b.WriteString(`{"pages":{`)
	for i, page := range pages {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"%d":{`, i+1)
		fields := make([]string, 0, 2)
		if page.Paper != "" {
			fields = append(fields, fmt.Sprintf(`"paper":%q`, page.Paper))
		}
		if page.Color != "" {
			fields = append(fields, fmt.Sprintf(`"bgCol":%q`, page.Color))
		}
		if page.Text == "" {
			fields = append(fields, `"content":{}`)
		} else {
			fields = append(fields, fmt.Sprintf(`"content":{"text":[{"value":%q,"pos":[40,760],"font":{"name":"Helvetica","size":18}}]}`, page.Text))
		}
		b.WriteString(strings.Join(fields, ","))
		b.WriteString("}")
	}
	b.WriteString(`}}`)

	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create fixture: %v", err)
	}
	defer func() { _ = f.Close() }()
	if err := api.Create(context.Background(), nil, strings.NewReader(b.String()), f, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("create fixture pdf: %v", err)
	}
}

func writeStampPages(t *testing.T, path string, count int) {
	t.Helper()

	pages := make([]stampFixturePage, count)
	for i := range pages {
		pages[i].Text = fmt.Sprintf("SOURCE-%02d", i+1)
	}
	writeStampFixture(t, path, pages)
}

func requireStampTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed", name)
	}
}

// pdfPageText extracts the text layer of one page. This is not OCR: the stamp
// writes real text operators and this reads them back.
func pdfPageText(t *testing.T, path string, page int) string {
	t.Helper()
	cmd := exec.Command("pdftotext", "-f", fmt.Sprint(page), "-l", fmt.Sprint(page), "-layout", path, "-")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}

	return string(out)
}

func requirePageText(t *testing.T, path string, page int, want string) {
	t.Helper()
	if text := pdfPageText(t, path, page); !strings.Contains(text, want) {
		t.Fatalf("page %d text %q does not contain %q", page, text, want)
	}
}

func requirePageTextAbsent(t *testing.T, path string, page int, unwanted string) {
	t.Helper()
	if text := pdfPageText(t, path, page); strings.Contains(text, unwanted) {
		t.Fatalf("page %d text %q unexpectedly contains %q", page, text, unwanted)
	}
}

func stampPageNumbersOptions(anchor, format string, start int) StampOptions {
	return StampOptions{
		Mode:        StampModePageNumbers,
		Anchor:      anchor,
		FontSize:    12,
		Color:       "#000000",
		Opacity:     1,
		Margin:      24,
		TextFormat:  format,
		StartNumber: start,
		OnTop:       true,
	}
}

func TestStampPageNumbersStartOffsetAndRange(t *testing.T) {
	requireStampTool(t, "pdftotext")
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	out := filepath.Join(dir, "out.pdf")
	writeStampPages(t, in, 12)

	opts := stampPageNumbersOptions("bc", "NUM-%p", 100)
	opts.PageSelection = "2-3"
	stamped, err := Stamp(context.Background(), in, out, opts, opts.StartNumber)
	if err != nil {
		t.Fatalf("stamp: %v", err)
	}
	if stamped != 2 {
		t.Fatalf("stamped pages = %d, want 2", stamped)
	}

	count, countErr := api.PageCountFile(context.Background(), out)
	if countErr != nil || count != 12 {
		t.Fatalf("page count = %d, err = %v, want 12", count, countErr)
	}
	requirePageTextAbsent(t, out, 1, "NUM-")
	requirePageText(t, out, 2, "NUM-100")
	requirePageText(t, out, 3, "NUM-101")
	requirePageTextAbsent(t, out, 4, "NUM-")
}

func TestStampPageNumbersTotalAndStartNumber(t *testing.T) {
	requireStampTool(t, "pdftotext")
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	out := filepath.Join(dir, "out.pdf")
	writeStampPages(t, in, 12)

	opts := stampPageNumbersOptions("bc", "SHEET %p OF %P", 1)
	if _, err := Stamp(context.Background(), in, out, opts, opts.StartNumber); err != nil {
		t.Fatalf("stamp: %v", err)
	}

	requirePageText(t, out, 1, "SHEET 1 OF 12")
	requirePageText(t, out, 12, "SHEET 12 OF 12")
}

func TestStampPageNumberAnchorPosition(t *testing.T) {
	requireStampTool(t, "pdftoppm")
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	writeStampPages(t, in, 1)

	before := renderExperimentPage(t, in)
	cases := []struct {
		anchor string
		top    bool
		left   bool
	}{
		{anchor: "tl", top: true, left: true},
		{anchor: "tr", top: true, left: false},
		{anchor: "bl", top: false, left: true},
		{anchor: "br", top: false, left: false},
	}

	for _, testCase := range cases {
		t.Run(testCase.anchor, func(t *testing.T) {
			out := filepath.Join(dir, "out-"+testCase.anchor+".pdf")
			opts := stampPageNumbersOptions(testCase.anchor, "ANCHOR", 1)
			if _, err := Stamp(context.Background(), in, out, opts, opts.StartNumber); err != nil {
				t.Fatalf("stamp: %v", err)
			}
			after := renderExperimentPage(t, out)
			minX, minY, maxX, maxY := diffBBox(before, after)
			if maxX < 0 || maxY < 0 {
				t.Fatal("the anchor test found no rendered change")
			}
			width, height := before.Bounds().Dx(), before.Bounds().Dy()
			centreX, centreY := (minX+maxX)/2, (minY+maxY)/2
			if testCase.top != (centreY < height/2) {
				t.Fatalf("anchor %s rendered at y=%d of %d", testCase.anchor, centreY, height)
			}
			if testCase.left != (centreX < width/2) {
				t.Fatalf("anchor %s rendered at x=%d of %d", testCase.anchor, centreX, width)
			}
		})
	}
}

func TestStampKeepsMixedPageSizes(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	out := filepath.Join(dir, "out.pdf")
	writeStampFixture(t, in, []stampFixturePage{
		{Text: "A4", Paper: "A4"},
		{Text: "A5", Paper: "A5"},
		{Text: "Letter", Paper: "Letter"},
	})

	opts := stampPageNumbersOptions("bc", "MIX-%p", 1)
	if _, err := Stamp(context.Background(), in, out, opts, opts.StartNumber); err != nil {
		t.Fatalf("stamp: %v", err)
	}

	want, _ := api.PageDimsFile(context.Background(), in)
	got, err := api.PageDimsFile(context.Background(), out)
	if err != nil {
		t.Fatalf("read dims: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("dims count = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if want[i].Width != got[i].Width || want[i].Height != got[i].Height {
			t.Fatalf("page %d size = %v, want %v", i+1, got[i], want[i])
		}
	}
}

func TestStampRotatedPageStaysUpright(t *testing.T) {
	requireStampTool(t, "pdftoppm")
	dir := t.TempDir()
	base := filepath.Join(dir, "base.pdf")
	rotated := filepath.Join(dir, "rotated.pdf")
	out := filepath.Join(dir, "out.pdf")
	writeStampPages(t, base, 1)
	if err := api.RotateFile(context.Background(), base, rotated, 90, nil, nil); err != nil {
		t.Fatalf("rotate: %v", err)
	}

	before := renderExperimentPage(t, rotated)
	opts := stampPageNumbersOptions("bc", "ROTATED", 1)
	if _, err := Stamp(context.Background(), rotated, out, opts, opts.StartNumber); err != nil {
		t.Fatalf("stamp: %v", err)
	}
	after := renderExperimentPage(t, out)
	minX, minY, maxX, maxY := diffBBox(before, after)
	if maxX < 0 || maxY < 0 {
		t.Fatal("the rotated page test found no rendered change")
	}

	// A horizontal stamp has a wide, short bounding box; a stamp rotated with
	// the page would be tall and narrow.
	width := maxX - minX + 1
	height := maxY - minY + 1
	if width <= height*3 {
		t.Fatalf("stamp bbox %dx%d is not horizontal", width, height)
	}
	if (minY+maxY)/2 < before.Bounds().Dy()*3/4 {
		t.Fatalf("stamp bbox y=%d is not near the visual bottom", (minY+maxY)/2)
	}
}

func TestStampWatermarkBehindAndStampInFront(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	writeStampFixture(t, in, []stampFixturePage{{Text: "SOURCE-01"}})

	extract := func(path string) string {
		pageDir := t.TempDir()
		if err := api.ExtractContentFile(context.Background(), path, pageDir, nil, nil); err != nil {
			t.Fatalf("extract content: %v", err)
		}
		entries, _ := os.ReadDir(pageDir)
		if len(entries) == 0 {
			t.Fatal("no content stream extracted")
		}
		data, readErr := os.ReadFile(filepath.Join(pageDir, entries[0].Name()))
		if readErr != nil {
			t.Fatalf("read content: %v", readErr)
		}
		return string(data)
	}

	for _, onTop := range []bool{true, false} {
		out := filepath.Join(dir, fmt.Sprintf("out-%v.pdf", onTop))
		opts := StampOptions{
			Mode:     StampModeWatermark,
			Anchor:   "c",
			FontSize: 24,
			Color:    "#808080",
			Opacity:  0.3,
			Rotation: 45,
			OnTop:    onTop,
			Text:     "CONFIDENTIAL",
		}
		if _, err := Stamp(context.Background(), in, out, opts, 1); err != nil {
			t.Fatalf("stamp onTop=%v: %v", onTop, err)
		}

		content := extract(out)
		sourceIndex := strings.Index(content, "SOURCE-01")
		artifactIndex := strings.Index(content, "/Artifact")
		if sourceIndex < 0 || artifactIndex < 0 {
			t.Fatalf("onTop=%v unexpected content: %s", onTop, content)
		}
		if onTop && artifactIndex < sourceIndex {
			t.Fatalf("onTop=%v watermark came before the page content", onTop)
		}
		if !onTop && artifactIndex > sourceIndex {
			t.Fatalf("onTop=%v watermark came after the page content", onTop)
		}
	}
}

func TestStampImageStampPlacement(t *testing.T) {
	requireStampTool(t, "pdftoppm")
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	out := filepath.Join(dir, "out.pdf")
	writeStampPages(t, in, 1)

	pngPath := filepath.Join(dir, "signature.png")
	writeStampSignature(t, pngPath)
	before := renderExperimentPage(t, in)

	opts := StampOptions{
		Mode:      StampModeImageStamp,
		Anchor:    "c",
		FontSize:  12,
		Color:     "#000000",
		Opacity:   1,
		Margin:    0,
		ImagePath: pngPath,
		X:         0.1,
		Y:         0.1,
		Scale:     0.2,
		OnTop:     true,
	}
	if _, err := Stamp(context.Background(), in, out, opts, 1); err != nil {
		t.Fatalf("image stamp: %v", err)
	}

	after := renderExperimentPage(t, out)
	minX, minY, _, _ := diffBBox(before, after)
	if minX < 0 || minY < 0 {
		t.Fatal("the image stamp found no rendered change")
	}
	width, height := before.Bounds().Dx(), before.Bounds().Dy()
	if minX > width/2 || minY < height/2 {
		t.Fatalf("image stamp rendered at (%d,%d) of %dx%d, want the lower left", minX, minY, width, height)
	}
}

// writeStampLargePDF merges blank chunks because pdfcpu's JSON create caps one
// document at 1000 pages.
func writeStampLargePDF(t *testing.T, path string, pageCount int) {
	t.Helper()

	dir := t.TempDir()
	parts := make([]string, 0, 3)
	remaining := pageCount
	for index := 0; remaining > 0; index++ {
		chunk := remaining
		if chunk > 1000 {
			chunk = 1000
		}
		chunkPath := filepath.Join(dir, fmt.Sprintf("chunk-%d.pdf", index))
		blank := make([]stampFixturePage, chunk)
		writeStampFixture(t, chunkPath, blank)
		parts = append(parts, chunkPath)
		remaining -= chunk
	}
	if err := api.MergeCreateFile(context.Background(), parts, path, false, nil); err != nil {
		t.Fatalf("merge large fixture: %v", err)
	}
}

func TestStampRefusesMoreThanTwoThousandPages(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "large.pdf")
	out := filepath.Join(dir, "out.pdf")
	writeStampLargePDF(t, in, StampMaxPageCount+1)

	opts := stampPageNumbersOptions("bc", "%p", 1)
	if _, err := Stamp(context.Background(), in, out, opts, 1); err == nil || err.Code != ErrorCodeStampPageLimit {
		t.Fatalf("stamp error = %+v, want %s", err, ErrorCodeStampPageLimit)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatal("a refused stamp must not write an output")
	}
}

func TestStampProtectedInputIsTyped(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	out := filepath.Join(dir, "out.pdf")
	writeStampPages(t, in, 1)

	conf := model.NewDefaultConfiguration()
	conf.UserPW = "secret"
	conf.OwnerPW = "secret"
	if err := api.EncryptFile(context.Background(), in, encrypted, conf); err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	opts := stampPageNumbersOptions("bc", "%p", 1)
	_, err := Stamp(context.Background(), encrypted, out, opts, 1)
	if err == nil || err.Code != ErrorCodeProtectedInputPDF {
		t.Fatalf("stamp error = %+v, want %s", err, ErrorCodeProtectedInputPDF)
	}
}

func TestStampRejectsInvalidOptions(t *testing.T) {
	base := stampPageNumbersOptions("bc", "%p", 1)

	cases := []struct {
		name string
		edit func(*StampOptions)
		code string
	}{
		{name: "mode", edit: func(o *StampOptions) { o.Mode = "nope" }, code: ErrorCodeStampModeInvalid},
		{name: "anchor", edit: func(o *StampOptions) { o.Anchor = "middle" }, code: ErrorCodeStampAnchorInvalid},
		{name: "font", edit: func(o *StampOptions) { o.FontSize = 3 }, code: ErrorCodeStampFontSizeInvalid},
		{name: "opacity", edit: func(o *StampOptions) { o.Opacity = 1.5 }, code: ErrorCodeStampOpacityInvalid},
		{name: "color", edit: func(o *StampOptions) { o.Color = "red" }, code: ErrorCodeStampColorInvalid},
		{name: "format", edit: func(o *StampOptions) { o.TextFormat = "%x" }, code: ErrorCodeStampFormatInvalid},
		{name: "start", edit: func(o *StampOptions) { o.StartNumber = 0 }, code: ErrorCodeStampNumberInvalid},
		{name: "padding", edit: func(o *StampOptions) { o.Mode = StampModeBates; o.Padding = 0 }, code: ErrorCodeStampPaddingInvalid},
		{name: "image missing", edit: func(o *StampOptions) { o.Mode = StampModeImageStamp; o.ImagePath = "" }, code: ErrorCodeStampImageRequired},
		{name: "image ext", edit: func(o *StampOptions) {
			o.Mode = StampModeImageStamp
			o.ImagePath = filepath.Join(t.TempDir(), "signature.gif")
		}, code: ErrorCodeStampImageInvalid},
		{name: "repeat image", edit: func(o *StampOptions) {
			o.Mode = StampModeWatermark
			o.Text = ""
			o.ImagePath = filepath.Join(t.TempDir(), "signature.png")
			o.Repeat = true
		}, code: ErrorCodeStampImageInvalid},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			options := base
			testCase.edit(&options)
			err := ValidateStampOptions(options)
			if err == nil || err.Code != testCase.code {
				t.Fatalf("validate = %+v, want %s", err, testCase.code)
			}
		})
	}
}

// renderExperimentPage rasterises page 1 at 72 DPI (one pixel per point).
func renderExperimentPage(t *testing.T, path string) image.Image {
	t.Helper()
	dir := t.TempDir()
	prefix := filepath.Join(dir, "page")
	cmd := exec.Command("pdftoppm", "-r", "72", "-f", "1", "-l", "1", "-singlefile", "-png", path, prefix)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pdftoppm: %v %s", err, out)
	}
	f, err := os.Open(prefix + ".png")
	if err != nil {
		t.Fatalf("open render: %v", err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode render: %v", err)
	}

	return img
}

func writeStampSignature(t *testing.T, path string) {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, 64, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 64; x++ {
			if x%8 < 4 {
				img.Set(x, y, image.Black)
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create signature: %v", err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode signature: %v", err)
	}
}

func diffBBox(a, b image.Image) (int, int, int, int) {
	bounds := a.Bounds()
	minX, minY, maxX, maxY := bounds.Dx(), bounds.Dy(), -1, -1
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}

	return minX, minY, maxX, maxY
}
