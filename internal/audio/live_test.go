package audio

import (
	"os"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
)

// TestLive only reads, and needs a real sound card: DEEJ_V2_LIVE=1 go test -v
func TestLive(t *testing.T) {
	if os.Getenv("DEEJ_V2_LIVE") == "" {
		t.Skip("set DEEJ_V2_LIVE=1 to read the real Windows mixer")
	}
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for range 50 {
		m.Refresh()
	}
	start := time.Now()
	for range 100 {
		for app, v := range m.Peaks().Apps {
			if v < 0 || v > 1 {
				t.Errorf("%s peaks at %v", app, v)
			}
		}
	}
	t.Logf("peaks %+v, each read %v", m.Peaks(), time.Since(start)/100)
	start = time.Now()
	found := m.Refresh()
	t.Logf("refresh %v", time.Since(start))
	for _, x := range found {
		if x.ID == "" || x.App == "" {
			t.Errorf("incomplete session %+v", x)
		}
		t.Logf("%-24s active=%v %s", x.App, x.Active, x.Path)
	}
}

// Like TestInstalledWhileCollectingGarbage, for the calls that read the sound.
func TestReadWhileCollectingGarbage(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Skip("no Windows audio here: ", err)
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
				debug.FreeOSMemory()
			}
		}
	}()
	for range 20 {
		m.Refresh()
		for range 20 {
			m.Peaks()
		}
	}
	close(stop)
	<-stopped
}
