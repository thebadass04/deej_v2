// Package mixer talks to a deej-compatible volume mixer over a serial port.
//
// The protocol is one line per reading, with every slider separated by a pipe:
//
//	512|1023|0|77\r\n
package mixer

import (
	"bytes"
	"math"
	"strconv"
)

const (
	maxReading = 1023
	maxSliders = 16
	maxLine    = maxSliders*5 + 2
)

// ParseLine decodes one reading into positions between 0 and 1.
func ParseLine(line []byte) ([]float64, bool) {
	line = bytes.TrimRight(line, "\r\n")
	if len(line) == 0 || len(line) > maxLine {
		return nil, false
	}
	fields := bytes.Split(line, []byte("|"))
	if len(fields) > maxSliders {
		return nil, false
	}
	out := make([]float64, len(fields))
	for i, f := range fields {
		if len(f) == 0 || len(f) > 4 {
			return nil, false
		}
		for _, c := range f {
			if c < '0' || c > '9' {
				return nil, false
			}
		}
		n, _ := strconv.Atoi(string(f))
		if n > maxReading {
			return nil, false
		}
		out[i] = float64(n) / maxReading
	}
	return out, true
}

// Noise is how much a slider must move before it counts as a move.
type Noise string

const (
	NoiseLow    Noise = "low"
	NoiseNormal Noise = "default"
	NoiseHigh   Noise = "high"
)

func (n Noise) threshold() float64 {
	switch n {
	case NoiseLow:
		return 0.015
	case NoiseHigh:
		return 0.035
	}
	return 0.025
}

// Filter drops the jitter of cheap potentiometers.
type Filter struct{ last []float64 }

// Reset makes every slider count as moved on the next reading.
func (f *Filter) Reset() { f.last = nil }

// Update returns the indexes of the sliders that really moved and the position
// each slider should have, rounded to whole percents.
func (f *Filter) Update(positions []float64, noise Noise) (values []float64, moved []int) {
	if len(f.last) != len(positions) {
		f.last = make([]float64, len(positions))
		for i := range f.last {
			f.last[i] = -1
		}
	}
	for i, p := range positions {
		p = math.Round(p*100) / 100
		old := f.last[i]
		// The ends always get through, so a slider can reach exactly 0 and 100%.
		atNewEnd := (p == 0 || p == 1) && p != old
		if old < 0 || atNewEnd || math.Abs(p-old) >= noise.threshold() {
			f.last[i] = p
			moved = append(moved, i)
		}
	}
	return append([]float64(nil), f.last...), moved
}
