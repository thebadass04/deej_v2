package mixer

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"
)

// State says where the connection to the mixer stands.
type State string

const (
	Searching State = "searching" // looking for it
	Connected State = "connected" // receiving readings
	Busy      State = "busy"      // another program holds the port
	Stuck     State = "stuck"     // the port is there but the mixer does not answer
	Missing   State = "missing"   // nothing that looks like a mixer is plugged in
)

// Port is a serial port present on this computer.
type Port struct {
	Name string `json:"name"`
	USB  bool   `json:"usb"`
}

// Status is the connection as the interface shows it.
type Status struct {
	State   State  `json:"state"`
	Port    string `json:"port"`
	Sliders int    `json:"sliders"`
}

var (
	ErrBusy    = errors.New("port is in use")
	ErrMissing = errors.New("port does not exist")
)

// Dialer opens serial ports. Reads must return (0, nil) when they time out, so
// the link can notice a mixer that went quiet.
type Dialer interface {
	List() ([]Port, error)
	Open(name string) (io.ReadCloser, error)
}

// Link finds the mixer, keeps reading it, and finds it again when it is lost.
type Link struct {
	Dialer   Dialer
	OnLevels func([]float64)
	OnStatus func(Status)

	Quiet time.Duration // silence after which the mixer counts as lost
	Retry time.Duration // pause between attempts

	mu     sync.Mutex
	fixed  string // port chosen by the user, or "" to search
	known  string // port where a mixer answered before
	status Status
	wake   chan struct{}
	gen    int

	rejected map[string]bool // ports that turned out not to be a mixer
}

// NewLink creates a link. known is tried first when searching.
func NewLink(d Dialer, fixed, known string) *Link {
	return &Link{
		Dialer: d, fixed: fixed, known: known,
		Quiet: 4 * time.Second, Retry: 1500 * time.Millisecond,
		status: Status{State: Searching}, wake: make(chan struct{}, 1),
		rejected: map[string]bool{},
	}
}

// SetPort fixes the port, or searches for it when name is empty.
func (l *Link) SetPort(name string) {
	l.mu.Lock()
	l.fixed = name
	l.mu.Unlock()
	l.Reconnect()
}

// Reconnect drops the current connection and tries again right away.
func (l *Link) Reconnect() {
	l.mu.Lock()
	l.gen++
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// Status returns the current connection status.
func (l *Link) Status() Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}

func (l *Link) generation() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.gen
}

func (l *Link) set(s Status) {
	l.mu.Lock()
	changed := l.status != s
	l.status = s
	l.mu.Unlock()
	if changed && l.OnStatus != nil {
		l.OnStatus(s)
	}
}

// Run blocks until ctx ends.
func (l *Link) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if l.attempt(ctx) {
			l.set(Status{State: Searching})
			continue // it was working a moment ago: try again without waiting
		}
		select {
		case <-ctx.Done():
		case <-l.wake:
		case <-time.After(l.Retry):
		}
	}
}

// attempt tries every candidate once. It returns true if one of them worked
// and was then lost.
func (l *Link) attempt(ctx context.Context) bool {
	l.mu.Lock()
	fixed, known, gen := l.fixed, l.known, l.gen
	l.mu.Unlock()

	result := Status{State: Missing, Port: fixed}
	for _, port := range l.candidates(fixed, known) {
		if ctx.Err() != nil || l.generation() != gen {
			return false
		}
		worked, err := l.read(ctx, port, gen)
		if worked {
			return true
		}
		expected := port == fixed || port == known
		switch {
		case errors.Is(err, ErrMissing):
		case errors.Is(err, ErrBusy):
			if result.State != Stuck {
				result = Status{State: Busy, Port: port}
			}
		case errors.Is(err, errNotMixer) && !expected:
			// Opening a port can reset the board behind it, so leave other
			// people's devices alone until they are plugged in again.
			l.rejected[port] = true
		case expected:
			result = Status{State: Stuck, Port: port}
		}
	}
	l.set(result)
	return false
}

func (l *Link) candidates(fixed, known string) []string {
	if fixed != "" {
		return []string{fixed}
	}
	ports, err := l.Dialer.List()
	if err != nil {
		return nil
	}
	var names []string
	for _, p := range ports {
		if p.Name == known {
			names = append([]string{p.Name}, names...)
		} else if p.USB && !l.rejected[p.Name] {
			names = append(names, p.Name)
		}
	}
	for name := range l.rejected {
		if !slices.ContainsFunc(ports, func(p Port) bool { return p.Name == name }) {
			delete(l.rejected, name)
		}
	}
	return names
}

var errNotMixer = errors.New("port opened but sent no readings")

// read opens the port and follows it until it fails. worked reports whether
// any reading arrived.
func (l *Link) read(ctx context.Context, port string, gen int) (worked bool, err error) {
	conn, err := l.Dialer.Open(port)
	if err != nil {
		return false, err
	}
	defer conn.Close()

	var (
		buf      = make([]byte, 256)
		pending  []byte
		synced   bool // the first line is usually cut in half
		count    int
		previous int
		last     = time.Now()
	)
	for ctx.Err() == nil && l.generation() == gen {
		n, err := conn.Read(buf)
		if err != nil {
			return worked, err
		}
		pending = append(pending, buf[:n]...)
		for {
			i := slices.Index(pending, '\n')
			if i < 0 {
				break
			}
			line := pending[:i]
			pending = pending[i+1:]
			if !synced {
				synced = true
				continue
			}
			levels, ok := ParseLine(line)
			if !ok {
				continue
			}
			// Believe a new slider count only when two lines agree on it.
			agreed := len(levels) == previous
			previous = len(levels)
			if len(levels) != count && !agreed {
				continue
			}
			last = time.Now()
			if count != len(levels) {
				count, worked = len(levels), true
				l.mu.Lock()
				l.known = port
				l.mu.Unlock()
				l.set(Status{State: Connected, Port: port, Sliders: count})
			}
			if l.OnLevels != nil {
				l.OnLevels(levels)
			}
		}
		if len(pending) > 4*maxLine {
			pending = nil // binary chatter without line breaks
		}
		if time.Since(last) > l.Quiet {
			return worked, errNotMixer
		}
	}
	return worked, nil
}
