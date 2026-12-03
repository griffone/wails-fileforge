package main

import (
	_ "embed"
	"log"
	"os"

	myapp "fileforge-desktop/internal/app"
	"fileforge-desktop/internal/media"
	"fileforge-desktop/internal/version"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// appIcon is the source image for the application, window and tray icons.
// Wails uses its bytes for the about box and, on Linux, the GTK window icon;
// the tray downsizes it before handing it to the platform.
//
//go:embed build/appicon.png
var appIcon []byte

// desktopIcon is the 256 px asset installed next to the user .desktop entry
// when the app runs as an AppImage.
//
//go:embed build/appicon-256.png
var desktopIcon []byte

// desktopEntryTemplate is the packaged .desktop file. An AppImage run rewrites
// its Exec line and installs the result per user, so the desktop can associate
// the window with the launcher even when no distro package is installed.
//
//go:embed build/linux/com.fileforge.desktop.desktop
var desktopEntryTemplate []byte

func main() {
	log.Printf("fileforge desktop %s", version.String())
	myapp.EnsureAppImageDesktopIntegration(desktopIcon, desktopEntryTemplate)

	notifier := myapp.NewNotifier()
	bundle := myapp.New(notifier)

	app := application.New(application.Options{
		Name:        "FileForge Desktop",
		Description: "Cross-platform file conversion toolkit",
		Icon:        appIcon,
		// Wails uses this list to decide whether a launch argument is a file on
		// Windows and macOS. Linux ignores it: InstallOpenFiles parses argv so
		// multiple files and extra extensions work there too.
		FileAssociations: myapp.OpenFileExtensions,
		Services: []application.Service{
			application.NewService(bundle.Lifecycle),
			application.NewService(bundle.Tools),
			application.NewService(bundle.Recipes),
			application.NewService(bundle.Automation),
			application.NewService(bundle.Toolchain),
			application.NewService(bundle.Preview),
			application.NewService(bundle.System),
			application.NewService(bundle.Notifier),
			application.NewService(bundle.Duplicates),
			application.NewService(bundle.Update),
			application.NewService(bundle.Windows),
			application.NewService(bundle.Media),
			application.NewService(bundle.Insights),
			application.NewService(bundle.Document),
			application.NewService(bundle.Privacy),
			application.NewService(bundle.Presets),
			application.NewService(bundle.MCP),
		},
		Assets: application.AssetOptions{
			// The SPA fallback turns an extension-less navigation such as
			// /image-crop into the app root, so reloading a tool window serves
			// index.html instead of a blank 404.
			Handler:    application.AssetFileServerFS(assets),
			Middleware: application.ChainMiddleware(media.Middleware, myapp.SPAFallback),
		},
		// Quitting is explicit: the window close is intercepted so running work
		// survives, and every quit path (tray, app menu, idle close) runs the
		// normal Wails shutdown, which flushes the job and recipe stores.
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Linux: application.LinuxOptions{
			// Match the product identifier so GTK Wayland app_id, the window
			// class and the installed .desktop entry all resolve to the same
			// application. Without this, panels fall back to the Wails icon.
			ApplicationID:                 "com.fileforge.desktop",
			DisableQuitOnLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:           myapp.MainWindowName,
		Title:          "FileForge Desktop",
		MinWidth:       1080,
		MinHeight:      720,
		EnableFileDrop: true,
	})
	win.Show()

	// OS "open with" intake. Registered before Run so a launch event cannot
	// arrive before the collector exists; the frontend confirms when it can
	// receive the payload.
	myapp.InstallOpenFiles(app, os.Args)

	// Tool windows can only be created once the application exists. Attach
	// before Run so the first OpenToolWindow call from the frontend works.
	myapp.AttachWindows(app, bundle.Windows)

	myapp.NewTray(bundle, app, win, appIcon).Install()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
