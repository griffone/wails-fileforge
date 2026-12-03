package app

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	// OpenFilesEventName carries files the operating system asked FileForge to
	// open. The frontend listens once and queues every path for the first
	// file's tool route.
	OpenFilesEventName = "app/open-files"
	// OpenFilesReadyEventName is emitted by the frontend after it has attached
	// its listener. It is the handshake that lets Go release files captured
	// before the window existed instead of racing the first paint.
	OpenFilesReadyEventName = "app/open-files-ready"

	// UnknownOpenFileRoute is the catalog fallback for extensions no tool owns.
	UnknownOpenFileRoute = "/tool-catalog"
)

// OpenFilesPayload is the single event payload for OS-initiated opens. Route is
// resolved from the first path so the frontend does not have to duplicate the
// table to decide where to navigate.
type OpenFilesPayload struct {
	Paths []string `json:"paths"`
	Route string   `json:"route"`
}

// openFileRoutes maps a lower-case extension (without the dot) to the tool page
// that accepts it. macOS packaging is out of scope, but the table is shared by
// every platform so Windows and Linux cannot drift.
var openFileRoutes = map[string]string{
	"ffdoc": "/document-editor",
	"pdf":   "/pdf-optimize",

	"png":  "/image-converter",
	"jpg":  "/image-converter",
	"jpeg": "/image-converter",
	"webp": "/image-converter",
	"avif": "/image-converter",
	"heic": "/image-converter",
	"heif": "/image-converter",
	"gif":  "/image-converter",
	"bmp":  "/image-converter",
	"tiff": "/image-converter",

	"mp4":  "/video-convert",
	"mov":  "/video-convert",
	"mkv":  "/video-convert",
	"webm": "/video-convert",
	"avi":  "/video-convert",

	"mp3":  "/audio-convert",
	"wav":  "/audio-convert",
	"flac": "/audio-convert",
	"ogg":  "/audio-convert",
	"m4a":  "/audio-convert",
	"aac":  "/audio-convert",
	"opus": "/audio-convert",
	"wma":  "/audio-convert",
	"aiff": "/audio-convert",

	"md":   "/doc-md-to-pdf",
	"docx": "/doc-docx-to-pdf",
	"epub": "/doc-to-markdown",
	"html": "/doc-to-markdown",
	"htm":  "/doc-to-markdown",
	"txt":  "/doc-to-markdown",

	"zip": "/archive-extract",
	"7z":  "/archive-extract",
	"rar": "/archive-extract",
	"tar": "/archive-extract",
	"tgz": "/archive-extract",
	// gz covers .tar.gz, which the extractor reads natively. A bare single
	// stream .gz is refused there with a typed error instead of a silent
	// wrong page.
	"gz": "/archive-extract",
}

// OpenFileExtensions is the curated association list registered with the
// Windows installer and passed to application.Options. Entries keep the leading
// dot because Wails compares them with filepath.Ext, which includes it.
var OpenFileExtensions = []string{
	".ffdoc", ".pdf", ".png", ".jpg", ".jpeg", ".webp", ".avif", ".heic",
	".heif", ".mp4", ".mov", ".mkv", ".mp3", ".wav", ".flac", ".md", ".docx",
	".epub", ".zip", ".7z",
}

// RouteForOpenFile returns the tool route for a path, or the catalog when the
// extension is unknown. The lookup is case-insensitive.
func RouteForOpenFile(path string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(path))), ".")
	if route, ok := openFileRoutes[ext]; ok {
		return route
	}
	return UnknownOpenFileRoute
}

// ParseOpenFileArgs extracts file paths from a desktop launch. argv includes the
// binary at index zero. Flags, missing paths, directories and non-file schemes
// are ignored; order is preserved and duplicates collapse. Linux launchers pass
// `file://` URLs for `%u`, so both URLs and plain paths are accepted.
func ParseOpenFileArgs(argv []string) []string {
	return parseOpenFileArgs(argv, os.Stat)
}

func parseOpenFileArgs(argv []string, stat func(string) (os.FileInfo, error)) []string {
	if len(argv) < 2 {
		return nil
	}

	paths := make([]string, 0, len(argv)-1)
	seen := make(map[string]struct{}, len(argv)-1)

	for _, raw := range argv[1:] {
		arg := strings.TrimSpace(raw)
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}

		path, ok := localFilePath(arg)
		if !ok {
			continue
		}

		info, err := stat(path)
		if err != nil || info == nil || !info.Mode().IsRegular() {
			continue
		}

		if _, duplicate := seen[path]; duplicate {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}

	return paths
}

// localFilePath turns a `file://` URL into a filesystem path and rejects other
// schemes. Plain paths pass through untouched.
func localFilePath(arg string) (string, bool) {
	if !strings.Contains(arg, "://") {
		return arg, true
	}

	parsed, err := url.Parse(arg)
	if err != nil || parsed.Scheme != "file" {
		return "", false
	}
	if parsed.Host != "" && parsed.Host != "localhost" {
		return "", false
	}

	path := parsed.Path
	if path == "" {
		return "", false
	}
	return path, true
}

// openFileIntake holds filenames until the frontend signals that its listener
// exists. After that signal each new file is emitted immediately, which keeps
// macOS "open with" working while the app is already running.
type openFileIntake struct {
	mu    sync.Mutex
	ready bool
	paths []string
	seen  map[string]struct{}
	emit  func(OpenFilesPayload)
}

func newOpenFileIntake(emit func(OpenFilesPayload)) *openFileIntake {
	return &openFileIntake{
		seen: make(map[string]struct{}),
		emit: emit,
	}
}

// add records paths and emits at once when the frontend is already listening.
func (i *openFileIntake) add(paths ...string) {
	var readyPaths []string

	i.mu.Lock()
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		if _, duplicate := i.seen[path]; duplicate {
			continue
		}
		i.seen[path] = struct{}{}
		i.paths = append(i.paths, path)
	}
	if i.ready && len(i.paths) > 0 {
		readyPaths = append(readyPaths, i.paths...)
		i.paths = nil
	}
	i.mu.Unlock()

	if len(readyPaths) > 0 {
		i.emit(openFilesPayload(readyPaths))
	}
}

// flush marks the listener ready and releases every path captured so far. A
// second call is a no-op.
func (i *openFileIntake) flush() {
	var paths []string

	i.mu.Lock()
	if i.ready {
		i.mu.Unlock()
		return
	}
	i.ready = true
	paths = append(paths, i.paths...)
	i.paths = nil
	i.mu.Unlock()

	if len(paths) > 0 {
		i.emit(openFilesPayload(paths))
	}
}

func openFilesPayload(paths []string) OpenFilesPayload {
	return OpenFilesPayload{
		Paths: append([]string(nil), paths...),
		Route: RouteForOpenFile(paths[0]),
	}
}

// InstallOpenFiles wires OS file intake into the running app. argv is parsed on
// every platform: Linux launchers pass the path there, and Windows can pass
// several files that the single-argument Wails event ignores. Windows and macOS
// additionally subscribe to the Wails open-file event, with the collector
// deduplicating the overlap. The frontend's ready event releases anything
// captured before the window could listen.
func InstallOpenFiles(app *application.App, argv []string) {
	intake := newOpenFileIntake(func(payload OpenFilesPayload) {
		app.Event.Emit(OpenFilesEventName, payload)
	})

	// argv carries the file on Linux (Wails does not report it there) and also
	// covers multi-file Windows launches, which Wails ignores because it only
	// looks at a single argument.
	intake.add(ParseOpenFileArgs(argv)...)

	if runtime.GOOS != "linux" {
		app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(event *application.ApplicationEvent) {
			if event == nil || event.Context() == nil {
				return
			}
			intake.add(event.Context().Filename())
		})
	}

	app.Event.On(OpenFilesReadyEventName, func(*application.CustomEvent) {
		intake.flush()
	})
}
