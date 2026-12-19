package main

import (
	"embed"
	"flag"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows"

	"deej_v2/internal/audio"
	"deej_v2/internal/config"
	"deej_v2/internal/engine"
	"deej_v2/internal/mixer"
	"deej_v2/internal/system"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/windows/icon.ico
var trayIcon []byte

func init() {
	application.RegisterEvent[State]("state")
	application.RegisterEvent[[]float64]("levels")
}

// readOnly shows the real volumes but never changes them.
type readOnly struct{ engine.Audio }

func (readOnly) Set(audio.Kind, string, float64) {}

func main() {
	demo := flag.Bool("demo", false, "try the interface with a pretend mixer, without changing any volume")
	hidden := flag.Bool("hidden", false, "start in the notification area")
	configPath := flag.String("config", "", "settings file (default %APPDATA%\\deej_v2\\config.json)")
	flag.Parse()

	if *configPath == "" && !*demo {
		dir, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		*configPath = filepath.Join(dir, "deej_v2", "config.json")
	}
	cfg, fresh, err := config.Load(*configPath)
	if err != nil {
		slog.Error("could not read the settings, starting with new ones", "error", err)
	}

	sound, err := audio.New()
	if err != nil {
		log.Fatal(err)
	}
	n := &Service{
		cfg: cfg, demo: *demo,
		engine: &engine.Engine{Audio: sound, Foreground: system.ForegroundApps},
		icons:  map[string][]byte{}, names: map[string]string{},
	}
	if *demo {
		n.engine.Audio = readOnly{sound}
		n.dialer = mixer.Demo{}
		cfg.Sliders = [][]string{{config.Master}, {"discord.exe"}, {"chrome.exe", "spotify.exe"}, {config.Current}}
	} else {
		if fresh {
			n.importRunningDeej()
		}
		n.dialer = mixer.Serial{Baud: func() int {
			n.mu.Lock()
			defer n.mu.Unlock()
			return n.cfg.Baud
		}}
	}
	n.link = mixer.NewLink(n.dialer, cfg.Settings.Port, cfg.LastPort)

	var win window
	options := application.Options{
		Name:        "deej_v2",
		Description: "Volume mixer for deej-compatible hardware",
		Services:    []application.Service{application.NewService(n)},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: n.serveIcons,
		},
		Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
	}
	if !*demo {
		options.SingleInstance = &application.SingleInstanceOptions{
			UniqueID:               "deej_v2",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { win.show() },
		}
	}
	app := application.New(options)
	n.app = app

	win.app = app
	if !*hidden {
		win.show()
	}

	openText, quitText := "Open deej_v2", "Quit"
	if language(cfg.Settings.Language) == "pt" {
		openText, quitText = "Abrir deej_v2", "Sair"
	}
	menu := app.NewMenu()
	menu.Add(openText).OnClick(func(*application.Context) { win.show() })
	menu.AddSeparator()
	menu.Add(quitText).OnClick(func(*application.Context) { app.Quit() })
	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon).SetMenu(menu).OnClick(win.show)
	tray.SetTooltip("deej_v2")

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// window exists only while it is open. Creating one takes the focus away from
// the app in front, even if it starts hidden, and it uses a lot of memory.
type window struct {
	app *application.App

	mu      sync.Mutex // never held while calling Wails, see show
	open    *application.WebviewWindow
	opening bool
}

// show opens the window, or brings it to the front. Windows delivers clicks
// while a window is being made, on the same thread. A double click on the tray
// icon therefore calls show again before the first call has returned, and
// waiting for that one would freeze the app.
func (w *window) show() {
	w.mu.Lock()
	open, opening := w.open, w.opening
	w.opening = open == nil
	w.mu.Unlock()
	if open != nil {
		if open.IsMinimised() {
			open.UnMinimise()
		}
		open.Show()
		open.Focus()
		return
	}
	if opening {
		return
	}
	options := application.WebviewWindowOptions{
		Title: "deej_v2", URL: "/",
		Width: 1080, Height: 700, MinWidth: 860, MinHeight: 540,
		BackgroundColour: application.NewRGB(0x1A, 0x1C, 0x2B), // --solid in style.css
	}
	titleBar := func(colour uint32) *application.WindowTheme {
		return &application.WindowTheme{TitleBarColour: &colour}
	}
	light, dark := titleBar(0xF7F1EE), titleBar(0x2B1C1A) // 0xBBGGRR, --solid in style.css
	options.Windows.CustomTheme = application.ThemeSettings{
		LightModeActive: light, LightModeInactive: light, DarkModeActive: dark, DarkModeInactive: dark,
	}
	// Only Windows 11 22H2 and later can put blurred glass behind a window.
	if windows.RtlGetVersion().BuildNumber >= 22621 {
		options.URL = "/?glass"
		options.BackgroundType = application.BackgroundTypeTranslucent
		options.Windows.BackdropType = application.Acrylic
	}
	open = w.app.Window.NewWithOptions(options)
	w.mu.Lock()
	w.open, w.opening = open, false
	w.mu.Unlock()
	open.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		w.mu.Lock()
		w.open = nil // the sliders keep working from the notification area
		w.mu.Unlock()
	})
}

// importRunningDeej copies the settings of an open deej the first time deej_v2
// runs, so that the sliders do what they did before.
func (n *Service) importRunningDeej() {
	path := system.FindDeej()
	if path == "" {
		return
	}
	if _, err := n.cfg.ImportDeej(filepath.Join(filepath.Dir(path), "config.yaml")); err != nil {
		slog.Warn("could not import deej's settings", "error", err)
		return
	}
	n.imported = true
	n.save()
}

func language(chosen string) string {
	if chosen != "" {
		return chosen
	}
	if langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); err == nil && len(langs) > 0 {
		return strings.ToLower(langs[0][:2])
	}
	return "en"
}
