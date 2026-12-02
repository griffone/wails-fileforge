package app

import (
	"context"
	"errors"
	stdimage "image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fileforge-desktop/internal/files"
	appimage "fileforge-desktop/internal/image"
	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf"
	"fileforge-desktop/internal/platform/execx"
	"fileforge-desktop/internal/registry"
	"fileforge-desktop/internal/tools"
	appvideo "fileforge-desktop/internal/video"
	appweb "fileforge-desktop/internal/web"
	webengine "fileforge-desktop/internal/web/engine"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func assertNetworkUnused(t *testing.T, result models.JobResult) {
	t.Helper()

	if result.Network == nil {
		t.Fatal("every terminal job must carry a network receipt")
	}
	if result.Network.Used || result.Network.Operations != 0 || result.Network.AttributedOnly {
		t.Fatalf("network = %#v, want no network use", result.Network)
	}
}

func runPrivacyJob(t *testing.T, tool tools.Tool, req models.JobRequest) models.JobResult {
	t.Helper()

	resolver := registry.NewRegistry()
	if err := resolver.RegisterTool(tool); err != nil {
		t.Fatalf("register tool: %v", err)
	}
	engine := jobs.NewEngine(resolver, jobs.Options{
		Limits: jobs.DefaultLimits(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = engine.Shutdown(ctx)
	})

	response, err := engine.Submit(context.Background(), req)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if !response.Success || response.JobID == "" {
		t.Fatalf("submit rejected: %+v", response)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	result, err := engine.Wait(ctx, response.JobID)
	if err != nil {
		t.Fatalf("wait: %v", err)
	}

	return result
}

func writePrivacyPNG(t *testing.T, path string, width, height int) {
	t.Helper()

	img := stdimage.NewRGBA(stdimage.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 3), G: uint8(y * 3), B: 80, A: 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}

func writePrivacyPDF(t *testing.T, path string) {
	t.Helper()

	pngPath := filepath.Join(t.TempDir(), "page.png")
	writePrivacyPNG(t, pngPath, 64, 96)
	if err := api.ImportImagesFile(context.Background(), []string{pngPath}, path, nil, nil); err != nil {
		t.Fatalf("create pdf: %v", err)
	}
}

func writePrivacyClip(t *testing.T, path string) {
	t.Helper()

	command := exec.Command(
		"ffmpeg",
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-t", "1", "-pix_fmt", "yuv420p",
		path,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create clip: %v (%s)", err, strings.TrimSpace(string(output)))
	}
}

func TestNonNetworkToolsReportNoNetwork(t *testing.T) {
	t.Run("checksum", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "notes.txt")
		if err := os.WriteFile(input, []byte("hello"), 0o644); err != nil {
			t.Fatalf("write input: %v", err)
		}

		result := runPrivacyJob(t, files.NewChecksumTool(), models.JobRequest{
			ToolID:     files.ToolIDFilesChecksum,
			Mode:       "single",
			InputPaths: []string{input},
			Options: map[string]any{
				"mode":         "generate",
				"algorithms":   []any{"sha256"},
				"writeSidecar": true,
			},
		})
		if result.Status != jobs.StatusSuccess {
			t.Fatalf("checksum status = %s (%s)", result.Status, result.Message)
		}
		assertNetworkUnused(t, result)
	})

	t.Run("pdf to images", func(t *testing.T) {
		if _, err := exec.LookPath("pdftoppm"); err != nil {
			t.Skip("pdftoppm is not installed")
		}
		dir := t.TempDir()
		input := filepath.Join(dir, "report.pdf")
		writePrivacyPDF(t, input)

		result := runPrivacyJob(t, pdf.NewPDFToImagesTool(), models.JobRequest{
			ToolID:     pdf.ToolIDPDFToImages,
			Mode:       "single",
			InputPaths: []string{input},
			Options:    map[string]any{"dpi": float64(72)},
		})
		if result.Status != jobs.StatusSuccess {
			t.Fatalf("pdf.to_images status = %s (%s)", result.Status, result.Message)
		}
		assertNetworkUnused(t, result)
	})

	t.Run("image resize", func(t *testing.T) {
		if _, err := exec.LookPath("vips"); err != nil {
			t.Skip("libvips is not installed")
		}
		dir := t.TempDir()
		input := filepath.Join(dir, "photo.png")
		writePrivacyPNG(t, input, 64, 64)

		result := runPrivacyJob(t, appimage.NewResizeTool(), models.JobRequest{
			ToolID:     appimage.ToolIDImageResize,
			Mode:       "single",
			InputPaths: []string{input},
			Options: map[string]any{
				"mode":        "longestEdge",
				"longestEdge": float64(32),
				"format":      "png",
			},
		})
		if result.Status != jobs.StatusSuccess {
			t.Fatalf("image.resize status = %s (%s)", result.Status, result.Message)
		}
		assertNetworkUnused(t, result)
	})

	t.Run("video gif", func(t *testing.T) {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			t.Skip("ffmpeg is not installed")
		}
		if _, err := exec.LookPath("ffprobe"); err != nil {
			t.Skip("ffprobe is not installed")
		}
		dir := t.TempDir()
		input := filepath.Join(dir, "clip.mp4")
		writePrivacyClip(t, input)

		result := runPrivacyJob(t, appvideo.NewGIFTool(), models.JobRequest{
			ToolID:     appvideo.ToolIDVideoGIF,
			Mode:       "single",
			InputPaths: []string{input},
			Options: map[string]any{
				"start":    float64(0),
				"duration": float64(1),
				"fps":      float64(10),
				"width":    float64(160),
			},
		})
		if result.Status != jobs.StatusSuccess {
			t.Fatalf("video.gif status = %s (%s)", result.Status, result.Message)
		}
		assertNetworkUnused(t, result)
	})
}

type privacyWebProbe struct{}

func (privacyWebProbe) Check(context.Context) error { return nil }

// privacyWebRunner fakes yt-dlp: it writes the planned file and prints its path
// the way the real child does. No process and no network are involved.
type privacyWebRunner struct {
	calls int
}

func (r *privacyWebRunner) Run(_ context.Context, _ string, args []string, stdout func(line string)) (execx.Result, error) {
	r.calls++
	output := ""
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "-o" {
			output = args[index+1]
			break
		}
	}
	if output == "" {
		return execx.Result{}, errors.New("no -o argument")
	}
	if err := os.WriteFile(output, []byte("media"), 0o644); err != nil {
		return execx.Result{}, err
	}
	stdout(output)

	return execx.Result{}, nil
}

func TestWebDownloadReportsAnAttributedNetworkUse(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}

	dir := t.TempDir()
	runner := &privacyWebRunner{}
	tool := appweb.NewDownloadToolWithDeps(privacyWebProbe{}, runner)

	link := "https://www.youtube.com/watch?v=abc123"
	result := runPrivacyJob(t, tool, models.JobRequest{
		ToolID:     appweb.ToolIDWebDownload,
		Mode:       "single",
		InputPaths: []string{link},
		OutputDir:  dir,
		Options: map[string]any{
			"kind": "video",
			"items": []any{map[string]any{
				"url":   link,
				"title": "Clip",
				"id":    "abc123",
				"ext":   "mp4",
			}},
		},
	})
	if result.Status != jobs.StatusSuccess {
		t.Fatalf("web.download status = %s (%s)", result.Status, result.Message)
	}
	if result.Network == nil {
		t.Fatal("web.download must carry a network receipt")
	}
	if !result.Network.Used || result.Network.Operations != 1 || !result.Network.AttributedOnly {
		t.Fatalf("network = %#v", result.Network)
	}
	if runner.calls != 1 {
		t.Fatalf("runner calls = %d", runner.calls)
	}
}

var _ webengine.RuntimeProbe = privacyWebProbe{}
