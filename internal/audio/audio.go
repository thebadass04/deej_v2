// Package audio reads and changes volumes in the Windows mixer.
package audio

// Session is one app playing, or ready to play, through one output.
type Session struct {
	ID     string // unique while the session lives
	App    string // lower-case executable name, e.g. "discord.exe"
	Path   string // full path of the executable, when Windows tells
	Active bool   // sound is playing right now
}

// Kind is what a volume change applies to.
type Kind int

const (
	App Kind = iota
	Master
	Mic
	System
)
