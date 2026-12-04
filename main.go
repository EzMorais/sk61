// SK61 sets up the SK61 keyboard on Windows.
package main

import (
	"embed"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"sk61/internal/profile"
)

//go:embed assets
var assets embed.FS

//go:embed assets/icon.png
var icon []byte

const hiddenFlag = "--oculto"

func main() {
	roaming, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	local, err := os.UserCacheDir()
	if err != nil {
		log.Fatal(err)
	}
	path := filepath.Join(roaming, "SK61", "config.json")
	cfg, err := profile.Load(path)
	if err != nil {
		log.Fatal(err)
	}
	files, err := fs.Sub(assets, "assets")
	if err != nil {
		log.Fatal(err)
	}

	var window *application.WebviewWindow
	show := func() {
		window.Show()
		window.Restore()
		window.Focus()
	}
	app := &App{path: path, cfg: cfg}
	app.ui = application.New(application.Options{
		Name:     "SK61",
		Icon:     icon,
		LogLevel: slog.LevelError,
		Services: []application.Service{application.NewService(app)},
		Assets:   application.AssetOptions{Handler: application.BundledAssetFileServer(files), DisableLogging: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "sk61.app",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { show() },
		},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WebviewUserDataPath:           filepath.Join(local, "SK61"),
			// The app is offline. This stops the pages and most of the browser's own
			// traffic. WebView2 itself can still contact Microsoft now and then.
			DisabledFeatures: []string{"msSmartScreenProtection"},
			AdditionalBrowserArgs: []string{"--disable-background-networking", "--disable-component-update",
				"--disable-domain-reliability", "--disable-sync", "--no-pings", "--proxy-server=127.0.0.1:9"},
		},
		OnShutdown: app.shutdown,
	})

	theme, back := application.Light, application.NewRGB(0xf4, 0xf4, 0xf6)
	if cfg.Dark {
		theme, back = application.Dark, application.NewRGB(0x0a, 0x0a, 0x0a)
	}
	window = app.ui.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "SK61", URL: "/", Width: 1280, Height: 800, MinWidth: 400, MinHeight: 520,
		BackgroundColour: back, DefaultContextMenuDisabled: true,
		Hidden:  slices.Contains(os.Args, hiddenFlag),
		Windows: application.WindowsWindow{Theme: theme},
	})
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		window.Hide()
		e.Cancel()
	})

	menu := app.ui.NewMenu()
	menu.Add("Abrir").OnClick(func(*application.Context) { show() })
	menu.Add("Sair").OnClick(func(*application.Context) { app.ui.Quit() })
	tray := app.ui.SystemTray.New()
	tray.SetIcon(icon).SetMenu(menu).OnClick(show)
	tray.SetTooltip("SK61")

	app.ui.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { go app.watch() })
	if err := app.ui.Run(); err != nil {
		log.Fatal(err)
	}
}
