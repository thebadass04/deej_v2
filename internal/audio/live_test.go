package audio

import (
	"os"
	"testing"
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
	for _, x := range m.Refresh() {
		if x.ID == "" || x.App == "" {
			t.Errorf("incomplete session %+v", x)
		}
		t.Logf("%-24s active=%v %s", x.App, x.Active, x.Path)
	}
}
