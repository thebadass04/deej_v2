package mixer

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestParseLine(t *testing.T) {
	got, ok := ParseLine([]byte("0|1023|512\r\n"))
	if !ok || len(got) != 3 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("got %v %v", got, ok)
	}
	for _, bad := range []string{"", "\r\n", "12|", "|12", "1024", "-1", "a|b", "1|2 ", "00001", "1|1|1|1|1|1|1|1|1|1|1|1|1|1|1|1|1"} {
		if v, ok := ParseLine([]byte(bad)); ok {
			t.Errorf("%q accepted as %v", bad, v)
		}
	}
}

func TestFilter(t *testing.T) {
	var f Filter
	if _, moved := f.Update([]float64{.5, .5}, NoiseNormal); !slices.Equal(moved, []int{0, 1}) {
		t.Fatalf("first reading must count as moved, got %v", moved)
	}
	if _, moved := f.Update([]float64{.51, .49}, NoiseNormal); moved != nil {
		t.Fatalf("jitter got through: %v", moved)
	}
	if v, moved := f.Update([]float64{.51, .60}, NoiseNormal); !slices.Equal(moved, []int{1}) || v[0] != .5 || v[1] != .6 {
		t.Fatalf("got %v %v", v, moved)
	}
	f.Update([]float64{.01, .99}, NoiseNormal)
	if v, _ := f.Update([]float64{0, 1}, NoiseNormal); v[0] != 0 || v[1] != 1 {
		t.Fatalf("ends must be reachable, got %v", v)
	}
}

type fakePort struct {
	lines []string
	after error // returned once the lines run out; nil means silence
}

func (p *fakePort) Read(b []byte) (int, error) {
	if len(p.lines) == 0 {
		if p.after != nil {
			return 0, p.after
		}
		time.Sleep(time.Millisecond)
		return 0, nil
	}
	n := copy(b, p.lines[0])
	p.lines = p.lines[1:]
	return n, nil
}
func (p *fakePort) Close() error { return nil }

type fakeDialer struct {
	mu     sync.Mutex
	ports  []Port
	open   func(name string, try int) (io.ReadCloser, error)
	opened map[string]int
}

func (d *fakeDialer) List() ([]Port, error) { return d.ports, nil }
func (d *fakeDialer) Open(name string) (io.ReadCloser, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.opened == nil {
		d.opened = map[string]int{}
	}
	d.opened[name]++
	return d.open(name, d.opened[name])
}

// follow runs the link until want statuses were seen, and returns them.
func follow(t *testing.T, d Dialer, fixed, known string, want int) []Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	l := NewLink(d, fixed, known)
	l.Quiet, l.Retry = 20*time.Millisecond, time.Millisecond
	var seen []Status
	l.OnStatus = func(s Status) {
		seen = append(seen, s)
		if len(seen) == want {
			cancel()
		}
	}
	l.Run(ctx)
	if len(seen) < want {
		t.Fatalf("only saw %v", seen)
	}
	return seen
}

func good() *fakePort { return &fakePort{lines: []string{"3|4\r\n", "1|2|3|4\r\n", "1|2|3|4\r\n"}} }

func TestLinkReconnects(t *testing.T) {
	d := &fakeDialer{ports: []Port{{"COM3", true}}, open: func(_ string, try int) (io.ReadCloser, error) {
		p := good()
		p.after = errors.New("unplugged")
		return p, nil
	}}
	seen := follow(t, d, "", "", 3)
	up := Status{Connected, "COM3", 4}
	if seen[0] != up || seen[1].State != Searching || seen[2] != up {
		t.Fatalf("got %v", seen)
	}
}

func TestLinkLeavesOtherDevicesAlone(t *testing.T) {
	d := &fakeDialer{ports: []Port{{"COM1", false}, {"COM7", true}, {"COM3", true}}}
	d.open = func(name string, try int) (io.ReadCloser, error) {
		if name == "COM7" {
			return &fakePort{lines: []string{"hello\n", "T:21.5 B:60\n"}}, nil
		}
		if try < 4 {
			return nil, ErrBusy
		}
		return good(), nil
	}
	seen := follow(t, d, "", "", 2)
	if seen[0] != (Status{Busy, "COM3", 0}) || seen[1].State != Connected {
		t.Fatalf("got %v", seen)
	}
	if d.opened["COM7"] != 1 || d.opened["COM1"] != 0 {
		t.Fatalf("opened %v", d.opened)
	}
}

func TestLinkProblems(t *testing.T) {
	ports := []Port{{"COM3", true}}
	for name, tc := range map[string]struct {
		fixed, known string
		open         func(string, int) (io.ReadCloser, error)
		want         State
	}{
		"not answering": {"", "COM3", func(string, int) (io.ReadCloser, error) { return nil, errors.New("general failure") }, Stuck},
		"gone quiet":    {"", "COM3", func(string, int) (io.ReadCloser, error) { return &fakePort{}, nil }, Stuck},
		"not there":     {"COM9", "", func(string, int) (io.ReadCloser, error) { return nil, ErrMissing }, Missing},
		"not a mixer":   {"", "", func(string, int) (io.ReadCloser, error) { return &fakePort{}, nil }, Missing},
	} {
		if seen := follow(t, &fakeDialer{ports: ports, open: tc.open}, tc.fixed, tc.known, 1); seen[0].State != tc.want {
			t.Errorf("%s: got %v", name, seen)
		}
	}
}

// Windows can give the same board another number, on another computer or socket.
func TestLinkFindsTheMixerOnAnotherPort(t *testing.T) {
	d := &fakeDialer{ports: []Port{{"COM1", false}, {"COM12", true}}}
	d.open = func(string, int) (io.ReadCloser, error) { return good(), nil }
	if seen := follow(t, d, "", "COM3", 1); seen[0] != (Status{Connected, "COM12", 4}) {
		t.Fatalf("got %v", seen)
	}
	if d.opened["COM1"]+d.opened["COM3"] != 0 {
		t.Fatalf("opened %v", d.opened)
	}
}

// An ESP32 restarts when its port opens, and says so at another speed first.
func TestLinkSkipsTheStartOfAnESP32(t *testing.T) {
	d := &fakeDialer{ports: []Port{{"COM5", true}}, open: func(string, int) (io.ReadCloser, error) {
		return &fakePort{lines: []string{"\x00\xfe\x9c\x80|\xf8", "ets Jul 29 2019 12:21:46\r\n", "rst:0x1 (POWERON_RESET)\r\n\r\n", "512|10", "23|0|77\r\n512|1023|0|77\r\n"}}, nil
	}}
	if seen := follow(t, d, "", "", 1); seen[0] != (Status{Connected, "COM5", 4}) {
		t.Fatalf("got %v", seen)
	}
}
