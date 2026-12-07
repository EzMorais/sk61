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
	"sync"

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
	funPath := filepath.Join(roaming, "SK61", "fun60pro.json")
	funCfg, err := profile.Load(funPath)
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
	app := &App{
		boards: map[string]*board{
			sk61ID:  {drv: &sk61Driver{}, path: path, cfg: cfg},
			fun60ID: {drv: &fun60Driver{dir: filepath.Dir(path)}, path: funPath, cfg: funCfg},
		},
		order: []string{sk61ID, fun60ID},
		cur:   sk61ID,
	}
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

	tray := app.ui.SystemTray.New()
	// The tray menu turns on any profile stored in the keyboard, so the window
	// is only needed to change them.
	trayMenu := func(items []trayItem) *application.Menu {
		menu := app.ui.NewMenu()
		if len(items) == 0 {
			menu.Add("Nenhum perfil gravado no teclado").SetEnabled(false)
		}
		for _, it := range items {
			it := it
			if it.Title {
				menu.Add(it.Name).SetEnabled(false)
				continue
			}
			section, slot := it.Section, it.Slot
			menu.AddRadio(it.Name, it.Active).OnClick(func(*application.Context) {
				if err := app.Use(section, slot); err != nil {
					app.ui.Dialog.Warning().SetTitle("SK61").SetMessage(err.Error()).Show()
				}
			})
		}
		menu.AddSeparator()
		menu.Add("Abrir").OnClick(func(*application.Context) { show() })
		menu.Add("Sair").OnClick(func(*application.Context) { app.ui.Quit() })
		return menu
	}
	var (
		trayMu    sync.Mutex
		trayItems []trayItem
		trayTip   string
	)
	app.onChange = func() {
		items, tip := app.tray()
		trayMu.Lock()
		defer trayMu.Unlock()
		if tip != trayTip {
			trayTip = tip
			tray.SetTooltip(tip)
		}
		if trayItems == nil || !slices.Equal(items, trayItems) {
			trayItems = append([]trayItem{}, items...)
			tray.SetMenu(trayMenu(items))
		}
	}
	items, tip := app.tray()
	trayItems, trayTip = append([]trayItem{}, items...), tip
	tray.SetIcon(icon).SetMenu(trayMenu(items)).OnClick(show)
	tray.SetTooltip(tip)

	app.ui.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { go app.watch() })
	if err := app.ui.Run(); err != nil {
		log.Fatal(err)
	}
}
