package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"deej_v2/internal/audio"
	"deej_v2/internal/config"
	"deej_v2/internal/engine"
	"deej_v2/internal/mixer"
	"deej_v2/internal/system"
)

// AppInfo is an app as the interface shows it.
type AppInfo struct {
	ID      string `json:"id"` // lower-case executable name
	Name    string `json:"name"`
	Icon    bool   `json:"icon"` // there is an icon at /icon/<id>
	Running bool   `json:"running"`
	Playing bool   `json:"playing"`
}

// State is everything the interface needs, apart from the moving sliders.
type State struct {
	Mixer     mixer.Status    `json:"mixer"`
	Ports     []mixer.Port    `json:"ports"`
	Sliders   [][]string      `json:"sliders"`
	Apps      []AppInfo       `json:"apps"`
	Settings  config.Settings `json:"settings"`
	Autostart bool            `json:"autostart"`
	DeejOpen  bool            `json:"deejOpen"` // deej is running, and may hold the port
	Imported  bool            `json:"imported"` // settings were just copied from deej
	Demo      bool            `json:"demo"`
}

// Service is what the interface talks to.
type Service struct {
	app    *application.App
	engine *engine.Engine
	link   *mixer.Link
	dialer mixer.Dialer
	demo   bool

	mu        sync.Mutex
	cfg       *config.Config
	sessions  []audio.Session
	ports     []mixer.Port
	deejOpen  bool
	imported  bool
	autostart bool
	icons     map[string][]byte
	names     map[string]string // by path
	programs  map[string]string // paths of the installed programs, by app
	lastState string
	sent      []float64
	sentAt    time.Time
}

const refreshEvery = 1200 * time.Millisecond

// ServiceStartup starts following the mixer and the Windows volumes.
func (n *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	n.mu.Lock()
	n.configure()
	n.mu.Unlock()

	n.link.OnLevels = n.onLevels
	n.link.OnStatus = n.onStatus
	go n.link.Run(ctx)
	go func() {
		for {
			n.refresh()
			select {
			case <-ctx.Done():
				return
			case <-time.After(refreshEvery):
			}
		}
	}()
	return nil
}

func (n *Service) onLevels(raw []float64) {
	levels := n.engine.Levels(raw)
	// The mixer sends around a hundred readings a second; the screen needs
	// thirty, and only when something moved.
	moved := len(levels) != len(n.sent)
	for i := 0; !moved && i < len(levels); i++ {
		moved = math.Abs(levels[i]-n.sent[i]) > 0.004
	}
	if moved && time.Since(n.sentAt) > 33*time.Millisecond {
		n.sent, n.sentAt = levels, time.Now()
		n.app.Event.Emit("levels", levels)
	}
}

func (n *Service) onStatus(s mixer.Status) {
	if s.State == mixer.Connected {
		n.mu.Lock()
		if n.cfg.LastPort != s.Port || n.cfg.SliderCount != s.Sliders {
			n.cfg.LastPort, n.cfg.SliderCount = s.Port, s.Sliders
			n.save()
		}
		n.mu.Unlock()
	} else {
		n.engine.Disconnected()
		n.sent = nil // same goroutine as onLevels
	}
	n.publish()
}

func (n *Service) refresh() {
	sessions := n.engine.Refresh()
	ports, _ := n.dialer.List()
	deejOpen := !n.demo && system.FindDeej() != ""
	autostart := false
	if !n.demo {
		autostart, _ = n.app.Autostart.IsEnabled()
	}

	n.mu.Lock()
	n.sessions, n.ports, n.deejOpen, n.autostart = sessions, ports, deejOpen, autostart
	learned := false
	for _, s := range sessions {
		// Every app heard once can be found later, even if it is in no menu, like
		// most games.
		if s.Path != "" && n.cfg.Known[s.App].Path != s.Path {
			n.learn(s.App, s.Path)
			learned = true
		}
	}
	if learned {
		n.save()
	}
	n.mu.Unlock()
	n.publish()
}

// The methods below, down to publish, need n.mu.

func (n *Service) configure() {
	n.engine.Configure(n.cfg.Sliders, n.cfg.Settings.Invert, n.cfg.Settings.Noise)
}

func (n *Service) save() {
	if err := n.cfg.Save(); err != nil {
		slog.Error("could not save the settings", "error", err)
	}
}

func (n *Service) learn(app, path string) {
	n.cfg.Known[app] = config.KnownApp{Name: n.nameOf(app, path), Path: path}
	delete(n.icons, app)
}

func (n *Service) nameOf(app, path string) string {
	if known, ok := n.cfg.Known[app]; ok && known.Name != "" && (path == "" || path == known.Path) {
		return known.Name
	}
	if name, ok := n.names[path]; ok {
		return name
	}
	name := ""
	if path != "" {
		name = system.AppName(path)
	}
	if name == "" {
		name = strings.TrimSuffix(app, ".exe")
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	if path != "" {
		n.names[path] = name
	}
	return name
}

func (n *Service) pathOf(app string) string {
	for _, s := range n.sessions {
		if s.App == app && s.Path != "" {
			return s.Path
		}
	}
	if known := n.cfg.Known[app].Path; known != "" {
		return known
	}
	return n.programs[app]
}

func (n *Service) icon(app string) []byte {
	if png, ok := n.icons[app]; ok {
		return png
	}
	path := n.pathOf(app)
	if path == "" {
		return nil
	}
	n.icons[app] = system.AppIcon(path)
	return n.icons[app]
}

func (n *Service) state() State {
	s := State{
		Mixer: n.link.Status(), Ports: slices.Clone(n.ports), Settings: n.cfg.Settings,
		Autostart: n.autostart, DeejOpen: n.deejOpen, Imported: n.imported, Demo: n.demo,
		Sliders: [][]string{}, Apps: []AppInfo{},
	}
	if s.Ports == nil {
		s.Ports = []mixer.Port{}
	}
	for i := range max(n.cfg.SliderCount, len(n.cfg.Sliders)) {
		targets := []string{}
		if i < len(n.cfg.Sliders) {
			targets = append(targets, n.cfg.Sliders[i]...)
		}
		s.Sliders = append(s.Sliders, targets)
	}

	apps := map[string]*AppInfo{}
	for _, x := range n.sessions {
		a := apps[x.App]
		if a == nil {
			a = &AppInfo{ID: x.App, Name: n.nameOf(x.App, x.Path), Icon: n.icon(x.App) != nil, Running: true}
			apps[x.App] = a
		}
		a.Playing = a.Playing || x.Active
	}
	for _, targets := range n.cfg.Sliders {
		for _, t := range targets {
			if !config.IsSpecial(t) && apps[t] == nil {
				apps[t] = &AppInfo{ID: t, Name: n.nameOf(t, n.pathOf(t)), Icon: n.icon(t) != nil}
			}
		}
	}
	for _, a := range apps {
		s.Apps = append(s.Apps, *a)
	}
	sortApps(s.Apps)
	return s
}

// publish sends the state to the interface when it differs from the last one.
func (n *Service) publish() {
	n.mu.Lock()
	s := n.state()
	data, _ := json.Marshal(s)
	changed := string(data) != n.lastState
	n.lastState = string(data)
	n.mu.Unlock()
	if changed {
		n.app.Event.Emit("state", s)
	}
}

func (n *Service) change(f func()) {
	n.mu.Lock()
	f()
	n.configure()
	n.save()
	n.mu.Unlock()
	n.publish()
}

// GetState returns the current state, for when the interface starts.
func (n *Service) GetState() State {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.state()
}

// GetLevels returns the last slider positions.
func (n *Service) GetLevels() []float64 {
	if l := n.engine.Positions(); l != nil {
		return l
	}
	return []float64{}
}

// GetPeaks returns how loud each slider's apps are right now, from 0 to 1.
func (n *Service) GetPeaks() []float64 {
	return n.engine.Peaks()
}

// ListPrograms returns what can go on a slider without being open: the installed
// programs and every app heard before.
func (n *Service) ListPrograms() []AppInfo {
	installed := system.InstalledPrograms()
	n.mu.Lock()
	defer n.mu.Unlock()
	list := []AppInfo{}
	n.programs = map[string]string{}
	for _, p := range installed {
		app := config.Normalize(p.App)
		if _, known := n.cfg.Known[app]; app == "" || known {
			continue
		}
		n.programs[app], n.names[p.Path] = p.Path, p.Name
		list = append(list, AppInfo{ID: app, Name: p.Name, Icon: true})
	}
	for app, known := range n.cfg.Known {
		list = append(list, AppInfo{ID: app, Name: known.Name, Icon: true})
	}
	sortApps(list)
	return list
}

func sortApps(list []AppInfo) {
	slices.SortFunc(list, func(a, b AppInfo) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
}

// Assign puts a target on a slider, taking it off any other.
func (n *Service) Assign(target string, slider int) error {
	t := config.Normalize(target)
	if t == "" || slider < 0 || slider >= 16 {
		return errors.New("invalid target or slider")
	}
	n.change(func() {
		n.remove(t)
		for len(n.cfg.Sliders) <= slider {
			n.cfg.Sliders = append(n.cfg.Sliders, []string{})
		}
		n.cfg.Sliders[slider] = append(n.cfg.Sliders[slider], t)
		if path := n.pathOf(t); path != "" && !config.IsSpecial(t) {
			n.learn(t, path)
		}
	})
	return nil
}

// Unassign takes a target off its slider.
func (n *Service) Unassign(target string) {
	n.change(func() { n.remove(config.Normalize(target)) })
}

func (n *Service) remove(target string) {
	for i, targets := range n.cfg.Sliders {
		n.cfg.Sliders[i] = slices.DeleteFunc(targets, func(t string) bool { return t == target })
	}
}

// PickApp lets the user choose a program that is not open, and puts it on a
// slider. It returns false when the user changes their mind.
func (n *Service) PickApp(title string, slider int) (bool, error) {
	path, err := n.app.Dialog.OpenFile().SetTitle(title).AddFilter("*.exe", "*.exe").PromptForSingleSelection()
	if err != nil || path == "" {
		return false, err
	}
	app := config.Normalize(filepath.Base(path))
	if app == "" {
		return false, errors.New("not a program")
	}
	n.mu.Lock()
	n.learn(app, path)
	n.mu.Unlock()
	return true, n.Assign(app, slider)
}

// SaveSettings stores the options and uses them right away.
func (n *Service) SaveSettings(s config.Settings) {
	n.mu.Lock()
	portChanged := s.Port != n.cfg.Settings.Port
	n.mu.Unlock()
	n.change(func() { n.cfg.Settings = s })
	if portChanged {
		n.link.SetPort(s.Port)
	}
}

// SetAutostart makes deej_v2 open, hidden, when Windows starts.
func (n *Service) SetAutostart(on bool) error {
	if n.demo {
		return nil
	}
	var err error
	if on {
		err = n.app.Autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{"--hidden"}})
	} else {
		err = n.app.Autostart.Disable()
	}
	n.refresh()
	return err
}

// ImportDeej copies the sliders and options from a deej config.yaml. done is
// false when the user changes their mind.
func (n *Service) ImportDeej(title string) (done bool, err error) {
	path, err := n.app.Dialog.OpenFile().SetTitle(title).AddFilter("config.yaml", "*.yaml;*.yml").PromptForSingleSelection()
	if err != nil || path == "" {
		return false, err
	}
	n.change(func() { _, err = n.cfg.ImportDeej(path) })
	if err == nil {
		n.link.SetPort("")
	}
	return err == nil, err
}

// DismissImported hides the notice about the first import.
func (n *Service) DismissImported() {
	n.change(func() { n.imported = false })
}

// CloseDeej ends deej so that the mixer is free.
func (n *Service) CloseDeej() error {
	if n.demo {
		return nil
	}
	err := system.CloseDeej()
	n.link.Reconnect()
	n.refresh()
	return err
}

// RestartMixer restarts the mixer's USB device. It returns "declined" when the
// user says no to Windows.
func (n *Service) RestartMixer() (string, error) {
	port := n.link.Status().Port
	err := system.RestartDevice(port)
	slog.Info("mixer restarted from Windows", "port", port, "error", err)
	n.link.Reconnect()
	if errors.Is(err, system.ErrDeclined) {
		return "declined", nil
	}
	return "", err
}

// serveIcons answers /icon/<app> and leaves the rest to the interface files.
func (n *Service) serveIcons(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app, ok := strings.CutPrefix(r.URL.Path, "/icon/")
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		n.mu.Lock()
		png := n.icon(app)
		n.mu.Unlock()
		if png == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	})
}
