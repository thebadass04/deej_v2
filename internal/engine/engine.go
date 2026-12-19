// Package engine turns slider movements into volume changes.
package engine

import (
	"slices"
	"sync"
	"time"

	"deej_v2/internal/audio"
	"deej_v2/internal/config"
	"deej_v2/internal/mixer"
)

// Audio is the part of audio.Mixer the engine uses.
type Audio interface {
	Refresh() []audio.Session
	Set(kind audio.Kind, app string, v float64)
	Peaks() audio.Peaks
}

// Engine is safe for use from several goroutines.
type Engine struct {
	Audio      Audio
	Foreground func() []string

	mu       sync.Mutex
	sliders  [][]string
	invert   bool
	noise    mixer.Noise
	filter   mixer.Filter
	values   []float64 // nil until the mixer sends a reading
	sessions []audio.Session
	seen     map[string]bool // sessions that already got the volume of their slider
	front    []string        // apps in front, for Peaks
	frontAt  time.Time
}

// Configure replaces the assignments and options. Targets that were added or
// moved take the position of their slider right away.
func (e *Engine) Configure(sliders [][]string, invert bool, noise mixer.Noise) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if invert != e.invert {
		e.filter.Reset()
	}
	old := e.sliders
	e.sliders, e.invert, e.noise = clone(sliders), invert, noise
	for i, targets := range e.sliders {
		for _, t := range targets {
			// The app in front only changes when its slider moves. Otherwise the
			// focus on this very window would decide whose volume jumps.
			if t != config.Current && (i >= len(old) || !slices.Contains(old[i], t)) {
				e.apply(i, t)
			}
		}
	}
}

func clone(s [][]string) [][]string {
	out := make([][]string, len(s))
	for i := range s {
		out[i] = slices.Clone(s[i])
	}
	return out
}

// Levels takes one raw reading, and returns it the way round the user wants it.
func (e *Engine) Levels(raw []float64) []float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	levels := slices.Clone(raw)
	if e.invert {
		for i := range levels {
			levels[i] = 1 - levels[i]
		}
	}
	first := e.values == nil
	values, moved := e.filter.Update(levels, e.noise)
	e.values = values
	for _, i := range moved {
		if i >= len(e.sliders) {
			continue
		}
		for _, t := range e.sliders[i] {
			if !(first && t == config.Current) {
				e.apply(i, t)
			}
		}
	}
	return levels
}

// Disconnected forgets the positions, so that they are applied again when the
// mixer comes back.
func (e *Engine) Disconnected() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.filter.Reset()
	e.values = nil
}

// Refresh reads the Windows mixer. An app that just started gets the volume of
// its slider.
func (e *Engine) Refresh() []audio.Session {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sessions = e.Audio.Refresh()
	if e.values == nil {
		return e.sessions // nothing to apply yet, so new sessions stay unseen
	}
	fresh, seen := map[string]bool{}, map[string]bool{}
	for _, s := range e.sessions {
		seen[s.ID] = true
		if !e.seen[s.ID] {
			fresh[s.App] = true
		}
	}
	e.seen = seen
	for app := range fresh {
		for i, targets := range e.sliders {
			if slices.Contains(targets, app) || (slices.Contains(targets, config.Unmapped) && !e.mapped(app)) {
				e.set(i, audio.App, app)
			}
		}
	}
	return e.sessions
}

func (e *Engine) mapped(app string) bool {
	return slices.ContainsFunc(e.sliders, func(t []string) bool { return slices.Contains(t, app) })
}

func (e *Engine) apply(slider int, target string) {
	switch target {
	case config.Master:
		e.set(slider, audio.Master, "")
	case config.Mic:
		e.set(slider, audio.Mic, "")
	case config.System:
		e.set(slider, audio.System, "")
	case config.Current:
		if e.Foreground != nil {
			for _, app := range e.Foreground() {
				e.set(slider, audio.App, app)
			}
		}
	case config.Unmapped:
		done := map[string]bool{}
		for _, s := range e.sessions {
			if !done[s.App] && !e.mapped(s.App) {
				done[s.App] = true
				e.set(slider, audio.App, s.App)
			}
		}
	default:
		e.set(slider, audio.App, target)
	}
}

func (e *Engine) set(slider int, kind audio.Kind, app string) {
	if slider < len(e.values) {
		e.Audio.Set(kind, app, e.values[slider])
	}
}

// Positions returns where the sliders are, or nil without a mixer.
func (e *Engine) Positions() []float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.values)
}

// Peaks returns how loud the targets of each slider are right now, from 0 to 1.
func (e *Engine) Peaks() []float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.Audio.Peaks()
	out := make([]float64, len(e.sliders))
	for i, targets := range e.sliders {
		for _, t := range targets {
			out[i] = max(out[i], e.peak(now, t))
		}
	}
	return out
}

func (e *Engine) peak(now audio.Peaks, target string) (loudest float64) {
	switch target {
	case config.Master:
		return now.Master
	case config.Mic:
		return now.Mic
	case config.System:
		return now.System
	case config.Current:
		// Peaks runs many times a second, and the app in front rarely changes.
		if e.Foreground != nil && time.Since(e.frontAt) > 500*time.Millisecond {
			e.front, e.frontAt = e.Foreground(), time.Now()
		}
		for _, app := range e.front {
			loudest = max(loudest, now.Apps[app])
		}
		return loudest
	case config.Unmapped:
		for app, v := range now.Apps {
			if !e.mapped(app) {
				loudest = max(loudest, v)
			}
		}
		return loudest
	}
	return now.Apps[target]
}
