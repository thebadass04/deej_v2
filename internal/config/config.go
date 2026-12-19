// Package config stores the choices of the user.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"deej_v2/internal/mixer"
)

// Special targets, next to plain executable names. The names are deej's.
const (
	Master   = "master"
	Mic      = "mic"
	System   = "system"
	Current  = "deej.current"
	Unmapped = "deej.unmapped"
)

// IsSpecial reports whether a target is something other than an app.
func IsSpecial(target string) bool {
	switch target {
	case Master, Mic, System, Current, Unmapped:
		return true
	}
	return false
}

// Normalize returns the target in the form it is stored in, or "".
func Normalize(target string) string {
	t := strings.ToLower(strings.TrimSpace(target))
	isApp := strings.HasSuffix(t, ".exe") && len(t) > 4 && len(t) <= 260 && !strings.ContainsAny(t, `\/:*?"<>|`)
	if IsSpecial(t) || isApp {
		return t
	}
	return ""
}

// KnownApp lets an app keep its name and icon while it is closed.
type KnownApp struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Settings are the options on the settings page.
type Settings struct {
	Port     string      `json:"port"` // "" searches for the mixer
	Invert   bool        `json:"invert"`
	Noise    mixer.Noise `json:"noise"`
	Language string      `json:"language"` // "" follows Windows
}

// Config is the whole file.
type Config struct {
	Settings    Settings            `json:"settings"`
	Baud        int                 `json:"baud"`
	LastPort    string              `json:"lastPort"`
	SliderCount int                 `json:"sliderCount"` // as last seen on the mixer
	Sliders     [][]string          `json:"sliders"`
	Known       map[string]KnownApp `json:"known"`

	path string // "" keeps everything in memory
}

// Load reads the file at path. fresh is true when there was none.
func Load(path string) (c *Config, fresh bool, err error) {
	c = &Config{path: path}
	if path != "" {
		data, readErr := os.ReadFile(path)
		switch {
		case errors.Is(readErr, fs.ErrNotExist):
			fresh = true
		case readErr != nil:
			err = readErr
		default:
			if err = json.Unmarshal(data, c); err != nil {
				// Keep the broken file for inspection instead of overwriting it.
				os.Rename(path, path+".broken")
				c = &Config{path: path}
			}
		}
	}
	c.repair()
	return c, fresh, err
}

func (c *Config) repair() {
	if c.Baud <= 0 {
		c.Baud = 9600
	}
	if c.SliderCount < 1 || c.SliderCount > 16 {
		c.SliderCount = 4
	}
	switch c.Settings.Noise {
	case mixer.NoiseLow, mixer.NoiseNormal, mixer.NoiseHigh:
	default:
		c.Settings.Noise = mixer.NoiseNormal
	}
	if c.Known == nil {
		c.Known = map[string]KnownApp{}
	}
	seen := map[string]bool{}
	for i, targets := range c.Sliders {
		kept := []string{}
		for _, t := range targets {
			if t = Normalize(t); t != "" && !seen[t] {
				seen[t] = true
				kept = append(kept, t)
			}
		}
		c.Sliders[i] = kept
	}
}

// Save writes the file in a way that a crash never leaves it half written.
func (c *Config) Save() error {
	if c.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
