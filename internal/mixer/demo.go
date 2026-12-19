package mixer

import (
	"fmt"
	"io"
	"math"
	"time"
)

// Demo is a pretend mixer with four sliders that move by themselves.
type Demo struct{}

func (Demo) List() ([]Port, error) { return []Port{{Name: "DEMO", USB: true}}, nil }

func (Demo) Open(string) (io.ReadCloser, error) { return &demoPort{start: time.Now()}, nil }

type demoPort struct{ start time.Time }

func (d *demoPort) Read(b []byte) (int, error) {
	time.Sleep(20 * time.Millisecond)
	// Each slider rests most of the time and glides now and then.
	t := time.Since(d.start).Seconds()
	at := func(base, reach, period, shift float64) int {
		s := math.Sin(2 * math.Pi * (t/period + shift))
		return int(1023 * (base + reach*s*s*s))
	}
	return copy(b, fmt.Sprintf("%d|%d|%d|%d\r\n",
		at(.72, .12, 9, 0), at(.46, .30, 13, .3), at(.30, .18, 11, .6), at(.86, .10, 17, .1))), nil
}

func (d *demoPort) Close() error { return nil }
