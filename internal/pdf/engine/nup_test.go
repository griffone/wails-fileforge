package engine

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

type nupFixturePage struct {
	Color string
	Paper string
}

func writeNUpFixture(t *testing.T, path string, pages []nupFixturePage) {
	t.Helper()

	var b strings.Builder
	b.WriteString(`{"pages":{`)
	for index, page := range pages {
		if index > 0 {
			b.WriteString(",")
		}
		fields := make([]string, 0, 3)
		if page.Paper != "" {
			fields = append(fields, fmt.Sprintf(`"paper":%q`, page.Paper))
		}
		if page.Color != "" {
			fields = append(fields, fmt.Sprintf(`"bgCol":%q`, page.Color))
		}
		fields = append(fields, `"content":{}`)
		fmt.Fprintf(&b, `"%d":{%s}`, index+1, strings.Join(fields, ","))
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

func requireNUpTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed", name)
	}
}

func renderNUpPage(t *testing.T, path string, page int) image.Image {
	t.Helper()
	dir := t.TempDir()
	prefix := filepath.Join(dir, "page")
	cmd := exec.Command("pdftoppm", "-r", "72", "-f", fmt.Sprint(page), "-l", fmt.Sprint(page), "-singlefile", "-png", path, prefix)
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

func pixelAtFraction(img image.Image, xFraction, yFraction float64) color.Color {
	bounds := img.Bounds()
	x := bounds.Min.X + int(float64(bounds.Dx())*xFraction)
	y := bounds.Min.Y + int(float64(bounds.Dy())*yFraction)

	return img.At(x, y)
}

func nearColor(got color.Color, want color.RGBA, tolerance uint32) bool {
	r, g, b, _ := got.RGBA()
	wr, wg, wb := uint32(want.R)*0x101, uint32(want.G)*0x101, uint32(want.B)*0x101

	return absDiff(r, wr) <= tolerance && absDiff(g, wg) <= tolerance && absDiff(b, wb) <= tolerance
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}

	return b - a
}

func TestNUpExpectedPageCount(t *testing.T) {
	cases := []struct {
		pages    int
		perSheet int
		booklet  bool
		want     int
	}{
		{pages: 5, perSheet: 2, want: 3},
		{pages: 5, perSheet: 4, want: 2},
		{pages: 5, perSheet: 6, want: 1},
		{pages: 8, perSheet: 9, want: 1},
		{pages: 17, perSheet: 16, want: 2},
		{pages: 5, perSheet: 2, booklet: true, want: 4},
		{pages: 8, perSheet: 2, booklet: true, want: 4},
		{pages: 9, perSheet: 2, booklet: true, want: 6},
		{pages: 8, perSheet: 4, booklet: true, want: 2},
		{pages: 9, perSheet: 4, booklet: true, want: 4},
	}

	for _, testCase := range cases {
		if got := NUpExpectedPageCount(testCase.pages, testCase.perSheet, testCase.booklet); got != testCase.want {
			t.Fatalf("NUpExpectedPageCount(%d, %d, %v) = %d, want %d", testCase.pages, testCase.perSheet, testCase.booklet, got, testCase.want)
		}
	}
}

func TestNUpGridPageCountAndPaper(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	colors := make([]nupFixturePage, 5)
	for index := range colors {
		colors[index].Color = "#ff0000"
	}
	writeNUpFixture(t, in, colors)

	cases := []struct {
		perSheet int
		paper    string
		orient   string
		want     int
		width    float64
		height   float64
	}{
		{perSheet: 2, paper: "A4", orient: "portrait", want: 3, width: 595, height: 842},
		{perSheet: 4, paper: "A4", orient: "portrait", want: 2, width: 595, height: 842},
		{perSheet: 4, paper: "A4", orient: "landscape", want: 2, width: 842, height: 595},
		{perSheet: 6, paper: "Letter", orient: "portrait", want: 1, width: 612, height: 792},
		{perSheet: 9, paper: "A5", orient: "landscape", want: 1, width: 595, height: 420},
		{perSheet: 16, paper: "A3", orient: "portrait", want: 1, width: 842, height: 1191},
	}

	for _, testCase := range cases {
		t.Run(fmt.Sprintf("%dup-%s-%s", testCase.perSheet, testCase.paper, testCase.orient), func(t *testing.T) {
			out := filepath.Join(dir, fmt.Sprintf("out-%d-%s-%s.pdf", testCase.perSheet, testCase.paper, testCase.orient))
			err := NUp(context.Background(), in, out, NUpOptions{
				PerSheet:    testCase.perSheet,
				Paper:       testCase.paper,
				Orientation: testCase.orient,
				Binding:     NUpBindingLong,
			})
			if err != nil {
				t.Fatalf("n-up: %v", err)
			}

			count, countErr := api.PageCountFile(context.Background(), out)
			if countErr != nil || count != testCase.want {
				t.Fatalf("page count = %d, err = %v, want %d", count, countErr, testCase.want)
			}
			dims, dimErr := api.PageDimsFile(context.Background(), out)
			if dimErr != nil {
				t.Fatalf("dims: %v", dimErr)
			}
			for index, dim := range dims {
				if dim.Width != testCase.width || dim.Height != testCase.height {
					t.Fatalf("page %d size = %0.0fx%0.0f, want %0.0fx%0.0f", index+1, dim.Width, dim.Height, testCase.width, testCase.height)
				}
			}
		})
	}
}

func TestNUpGridOrder(t *testing.T) {
	requireNUpTool(t, "pdftoppm")
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	writeNUpFixture(t, in, []nupFixturePage{
		{Color: "#ff0000"},
		{Color: "#00ff00"},
		{Color: "#0000ff"},
		{Color: "#ffff00"},
	})

	out := filepath.Join(dir, "out.pdf")
	if err := NUp(context.Background(), in, out, NUpOptions{
		PerSheet:    4,
		Paper:       "A4",
		Orientation: "portrait",
		Binding:     NUpBindingLong,
	}); err != nil {
		t.Fatalf("n-up: %v", err)
	}

	img := renderNUpPage(t, out, 1)
	wants := []struct {
		x, y float64
		want color.RGBA
	}{
		{x: 0.25, y: 0.25, want: color.RGBA{R: 255, A: 255}},
		{x: 0.75, y: 0.25, want: color.RGBA{G: 255, A: 255}},
		{x: 0.25, y: 0.75, want: color.RGBA{B: 255, A: 255}},
		{x: 0.75, y: 0.75, want: color.RGBA{R: 255, G: 255, A: 255}},
	}
	for _, want := range wants {
		if got := pixelAtFraction(img, want.x, want.y); !nearColor(got, want.want, 32) {
			t.Fatalf("pixel at (%0.2f,%0.2f) = %v, want %v", want.x, want.y, got, want.want)
		}
	}
}

func TestNUpBookletOrderAndBlankPadding(t *testing.T) {
	requireNUpTool(t, "pdftoppm")
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	writeNUpFixture(t, in, []nupFixturePage{
		{Color: "#ff0000"},
		{Color: "#00ff00"},
		{Color: "#0000ff"},
	})

	out := filepath.Join(dir, "booklet.pdf")
	if err := NUp(context.Background(), in, out, NUpOptions{
		PerSheet:    2,
		Paper:       "A4",
		Orientation: "portrait",
		Booklet:     true,
		Binding:     NUpBindingLong,
	}); err != nil {
		t.Fatalf("booklet: %v", err)
	}

	count, _ := api.PageCountFile(context.Background(), out)
	if count != 2 {
		t.Fatalf("booklet page count = %d, want 2", count)
	}

	// Known order for a 3-page 2-up booklet on portrait A4 with long-edge
	// binding: sheet 1 is [blank, page 1] and sheet 2 is [page 3, page 2].
	first := renderNUpPage(t, out, 1)
	if got := pixelAtFraction(first, 0.5, 0.25); !nearColor(got, color.RGBA{R: 255, G: 255, B: 255, A: 255}, 12) {
		t.Fatalf("booklet page 1 top = %v, want the blank padding page", got)
	}
	if got := pixelAtFraction(first, 0.5, 0.75); !nearColor(got, color.RGBA{R: 255, A: 255}, 32) {
		t.Fatalf("booklet page 1 bottom = %v, want page 1", got)
	}

	second := renderNUpPage(t, out, 2)
	if got := pixelAtFraction(second, 0.5, 0.25); !nearColor(got, color.RGBA{B: 255, A: 255}, 32) {
		t.Fatalf("booklet page 2 top = %v, want page 3", got)
	}
	if got := pixelAtFraction(second, 0.5, 0.75); !nearColor(got, color.RGBA{G: 255, A: 255}, 32) {
		t.Fatalf("booklet page 2 bottom = %v, want page 2", got)
	}
}

func TestNUpBookletBindingCounts(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	pages := make([]nupFixturePage, 8)
	writeNUpFixture(t, in, pages)

	for _, binding := range []string{NUpBindingLong, NUpBindingShort} {
		out := filepath.Join(dir, "booklet-"+binding+".pdf")
		if err := NUp(context.Background(), in, out, NUpOptions{
			PerSheet:    4,
			Paper:       "A4",
			Orientation: "portrait",
			Booklet:     true,
			Binding:     binding,
		}); err != nil {
			t.Fatalf("booklet %s: %v", binding, err)
		}
		count, _ := api.PageCountFile(context.Background(), out)
		if count != NUpExpectedPageCount(8, 4, true) {
			t.Fatalf("binding %s page count = %d", binding, count)
		}
	}
}

func TestNUpBorderDrawsCellLines(t *testing.T) {
	requireNUpTool(t, "pdftoppm")
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	writeNUpFixture(t, in, []nupFixturePage{
		{Color: "#ffffff"},
		{Color: "#ffffff"},
		{Color: "#ffffff"},
		{Color: "#ffffff"},
	})

	plain := filepath.Join(dir, "plain.pdf")
	bordered := filepath.Join(dir, "bordered.pdf")
	for path, border := range map[string]bool{plain: false, bordered: true} {
		if err := NUp(context.Background(), in, path, NUpOptions{
			PerSheet:    4,
			Paper:       "A4",
			Orientation: "portrait",
			Border:      border,
			Binding:     NUpBindingLong,
		}); err != nil {
			t.Fatalf("n-up border=%v: %v", border, err)
		}
	}

	plainImage := renderNUpPage(t, plain, 1)
	borderedImage := renderNUpPage(t, bordered, 1)
	// The vertical cell divider sits at half the page width; count dark pixels
	// along it instead of trusting a single sample.
	darkPixels := func(img image.Image) int {
		bounds := img.Bounds()
		x := bounds.Min.X + bounds.Dx()/2
		count := 0
		for y := bounds.Min.Y + bounds.Dy()/10; y < bounds.Max.Y-bounds.Dy()/10; y++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r < 0x8000 && g < 0x8000 && b < 0x8000 {
				count++
			}
		}
		return count
	}
	if dark := darkPixels(plainImage); dark > 5 {
		t.Fatalf("the plain grid has %d dark pixels on the divider", dark)
	}
	if dark := darkPixels(borderedImage); dark < 20 {
		t.Fatalf("the bordered grid has only %d dark pixels on the divider", dark)
	}
}

func TestNUpRejectsInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		edit func(*NUpOptions)
		code string
	}{
		{name: "perSheet", edit: func(o *NUpOptions) { o.PerSheet = 5 }, code: ErrorCodeNUpPerSheetInvalid},
		{name: "booklet perSheet", edit: func(o *NUpOptions) { o.PerSheet = 9; o.Booklet = true }, code: ErrorCodeNUpPerSheetInvalid},
		{name: "paper", edit: func(o *NUpOptions) { o.Paper = "Legal" }, code: ErrorCodeNUpPaperInvalid},
		{name: "orientation", edit: func(o *NUpOptions) { o.Orientation = "sideways" }, code: ErrorCodeNUpOrientationInvalid},
		{name: "binding", edit: func(o *NUpOptions) { o.Binding = "left" }, code: ErrorCodeNUpBindingInvalid},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			options := NUpOptions{PerSheet: 2, Paper: "A4", Orientation: "portrait", Binding: "long"}
			testCase.edit(&options)
			err := ValidateNUpOptions(options)
			if err == nil || err.Code != testCase.code {
				t.Fatalf("validate = %+v, want %s", err, testCase.code)
			}
		})
	}
}

func TestNUpPageLimitAndProtectedInput(t *testing.T) {
	dir := t.TempDir()
	large := filepath.Join(dir, "large.pdf")
	out := filepath.Join(dir, "out.pdf")
	writeNUpLargePDF(t, large, NUpPageLimit+1)

	err := NUp(context.Background(), large, out, NUpOptions{PerSheet: 2, Paper: "A4", Orientation: "portrait", Binding: "long"})
	if err == nil || err.Code != ErrorCodeNUpPageLimit {
		t.Fatalf("n-up error = %+v, want %s", err, ErrorCodeNUpPageLimit)
	}

	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeNUpFixture(t, plain, []nupFixturePage{{Color: "#ffffff"}})
	conf := model.NewDefaultConfiguration()
	conf.UserPW = "secret"
	conf.OwnerPW = "secret"
	if encryptErr := api.EncryptFile(context.Background(), plain, encrypted, conf); encryptErr != nil {
		t.Fatalf("encrypt: %v", encryptErr)
	}
	err = NUp(context.Background(), encrypted, out, NUpOptions{PerSheet: 2, Paper: "A4", Orientation: "portrait", Binding: "long"})
	if err == nil || err.Code != ErrorCodeProtectedInputPDF {
		t.Fatalf("encrypted n-up error = %+v, want %s", err, ErrorCodeProtectedInputPDF)
	}
}

func writeNUpLargePDF(t *testing.T, path string, pageCount int) {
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
		pages := make([]nupFixturePage, chunk)
		writeNUpFixture(t, chunkPath, pages)
		parts = append(parts, chunkPath)
		remaining -= chunk
	}
	if err := api.MergeCreateFile(context.Background(), parts, path, false, nil); err != nil {
		t.Fatalf("merge large fixture: %v", err)
	}
}
