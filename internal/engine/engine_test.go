package engine

import (
	"fmt"
	"slices"
	"testing"

	"deej_v2/internal/audio"
	"deej_v2/internal/mixer"
)

type fakeAudio struct {
	sessions []audio.Session
	sets     []string
}

func (f *fakeAudio) Refresh() []audio.Session { return f.sessions }
func (f *fakeAudio) Peaks() audio.Peaks {
	return audio.Peaks{Master: .9, Mic: .1, System: .2, Apps: map[string]float64{"discord.exe": .3, "game.exe": .5, "chrome.exe": .7}}
}
func (f *fakeAudio) Set(k audio.Kind, app string, v float64) {
	f.sets = append(f.sets, fmt.Sprintf("%d:%s=%.2f", k, app, v))
}

func (f *fakeAudio) expect(t *testing.T, want ...string) {
	t.Helper()
	slices.Sort(f.sets)
	slices.Sort(want)
	if !slices.Equal(f.sets, want) {
		t.Fatalf("got %v, want %v", f.sets, want)
	}
	f.sets = nil
}

func app(id, name string) audio.Session { return audio.Session{ID: id, App: name} }

func setup(sliders ...[]string) (*Engine, *fakeAudio) {
	f := &fakeAudio{sessions: []audio.Session{app("1", "discord.exe"), app("2", "game.exe"), app("3", "chrome.exe")}}
	e := &Engine{Audio: f, Foreground: func() []string { return []string{"game.exe"} }}
	e.Configure(sliders, false, mixer.NoiseNormal)
	e.Refresh()
	return e, f
}

func TestNothingChangesBeforeTheMixerAnswers(t *testing.T) {
	_, f := setup([]string{"discord.exe"}, []string{"master"})
	f.expect(t)
}

func TestMoves(t *testing.T) {
	e, f := setup([]string{"discord.exe", "spotify.exe"}, []string{"master", "mic"}, []string{"deej.current"}, []string{"deej.unmapped"})
	e.Levels([]float64{.5, .25, .8, .1})
	f.expect(t, "0:discord.exe=0.50", "0:spotify.exe=0.50", "1:=0.25", "2:=0.25", "0:game.exe=0.10", "0:chrome.exe=0.10")
	e.Refresh()
	f.sets = nil
	e.Refresh() // the same sessions are only new once
	f.expect(t)
	e.Levels([]float64{.5, .25, .4, .1})
	f.expect(t, "0:game.exe=0.40")
}

func TestNewAppGetsItsSlider(t *testing.T) {
	e, f := setup([]string{"spotify.exe"}, []string{"deej.unmapped"})
	e.Levels([]float64{.3, .6})
	e.Refresh()
	f.sets = nil
	f.sessions = append(f.sessions, app("4", "spotify.exe"), app("5", "vlc.exe"))
	e.Refresh()
	f.expect(t, "0:spotify.exe=0.30", "0:vlc.exe=0.60")
}

func TestAssigningAppliesOnlyWhatChanged(t *testing.T) {
	e, f := setup([]string{"discord.exe"}, nil)
	e.Levels([]float64{.5, .9})
	f.sets = nil
	e.Configure([][]string{{"discord.exe"}, {"chrome.exe", "deej.current"}}, false, mixer.NoiseNormal)
	f.expect(t, "0:chrome.exe=0.90")
}

func TestInvertAndReconnect(t *testing.T) {
	e, f := setup([]string{"discord.exe"})
	e.Configure([][]string{{"discord.exe"}}, true, mixer.NoiseNormal)
	if got := e.Levels([]float64{.25}); got[0] != .75 {
		t.Fatal(got)
	}
	f.expect(t, "0:discord.exe=0.75")
	e.Levels([]float64{.25})
	f.expect(t)
	e.Disconnected()
	e.Levels([]float64{.25})
	f.expect(t, "0:discord.exe=0.75")
}

func TestPeaksFollowTheTargets(t *testing.T) {
	e, _ := setup([]string{"discord.exe", "closed.exe"}, []string{"master", "mic"}, []string{"deej.current"}, []string{"deej.unmapped", "system"}, nil)
	if got, want := e.Peaks(), []float64{.3, .9, .5, .7, 0}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
