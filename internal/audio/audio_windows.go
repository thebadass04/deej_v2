package audio

import (
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"deej_v2/internal/com"
	"deej_v2/internal/system"
)

var (
	clsidDeviceEnumerator = com.GUID("BCDE0395-E52F-467C-8E3D-C4579291692E")
	iidDeviceEnumerator   = com.GUID("A95664D2-9614-4F35-A746-DE8DB63617E6")
	iidSessionManager2    = com.GUID("77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F")
	iidSessionControl2    = com.GUID("BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D")
	iidSimpleVolume       = com.GUID("87CE5498-68D6-44E5-9215-6DA47EF883D8")
	iidEndpointVolume     = com.GUID("5CDF2C82-841E-4546-9722-0CF74078229A")
	iidMeter              = com.GUID("C02216F6-8C67-4B5B-9D00-D008E73E0064")
)

const clsctxAll = 23

// Mixer owns the Core Audio objects. They all live on one OS thread.
type Mixer struct {
	jobs chan func()

	enum        *com.Object
	master      *com.Object
	masterMeter *com.Object
	mic         *com.Object
	micMeter    *com.Object
	sessions    []session
}

type session struct {
	app    string
	system bool
	volume *com.Object
	meter  *com.Object // nil when Windows has none
}

// New starts the audio thread.
func New() (*Mixer, error) {
	m := &Mixer{jobs: make(chan func())}
	ready := make(chan error)
	go func() {
		runtime.LockOSThread()
		if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil {
			ready <- err
			return
		}
		var err error
		m.enum, err = com.Create(clsidDeviceEnumerator, iidDeviceEnumerator)
		ready <- err
		if err != nil {
			return
		}
		for job := range m.jobs {
			job()
		}
	}()
	return m, <-ready
}

func (m *Mixer) do(job func()) {
	done := make(chan struct{})
	m.jobs <- func() { job(); close(done) }
	<-done
}

// Refresh reads every session on every output, and remembers them so that Set
// is immediate.
func (m *Mixer) Refresh() (found []Session) {
	m.do(func() {
		m.forget()
		m.master, m.masterMeter = m.endpoint(0)
		m.mic, m.micMeter = m.endpoint(1)

		outputs, err := m.enum.Get(3, 0, 1) // EnumAudioEndpoints(render, active)
		if err != nil {
			return
		}
		defer outputs.Release()
		names := system.ProcessNames()
		for i := range count(outputs) {
			if device, err := outputs.Get(4, uintptr(i)); err == nil {
				m.readDevice(device, names, &found)
				device.Release()
			}
		}
	})
	return found
}

// Set changes a volume, between 0 and 1. app is only used with App.
func (m *Mixer) Set(kind Kind, app string, v float64) {
	bits := uintptr(math.Float32bits(float32(min(max(v, 0), 1))))
	m.do(func() {
		switch kind {
		case Master:
			if m.master != nil {
				m.master.Call(7, bits, 0)
			}
		case Mic:
			if m.mic != nil {
				m.mic.Call(7, bits, 0)
			}
		default:
			for _, s := range m.sessions {
				if s.system == (kind == System) && (s.system || s.app == app) {
					s.volume.Call(3, bits, 0)
				}
			}
		}
	})
}

// Peaks reads the meters of everything found by the last Refresh.
func (m *Mixer) Peaks() Peaks {
	p := Peaks{Apps: map[string]float64{}}
	m.do(func() {
		p.Master, p.Mic = peak(m.masterMeter), peak(m.micMeter)
		for _, s := range m.sessions {
			if s.system {
				p.System = max(p.System, peak(s.meter))
			} else {
				p.Apps[s.app] = max(p.Apps[s.app], peak(s.meter))
			}
		}
	})
	return p
}

func peak(meter *com.Object) float64 {
	if meter == nil {
		return 0
	}
	v, _ := com.Read[float32](meter, 3)
	return float64(v)
}

func (m *Mixer) forget() {
	for _, o := range []*com.Object{m.master, m.masterMeter, m.mic, m.micMeter} {
		o.Release()
	}
	for _, s := range m.sessions {
		s.volume.Release()
		s.meter.Release()
	}
	m.master, m.masterMeter, m.mic, m.micMeter, m.sessions = nil, nil, nil, nil, nil
}

// endpoint returns the controls of the default output (0) or input (1), or nil.
func (m *Mixer) endpoint(flow uintptr) (volume, meter *com.Object) {
	device, err := m.enum.Get(4, flow, 0) // GetDefaultAudioEndpoint
	if err != nil {
		return nil, nil
	}
	defer device.Release()
	volume, _ = device.Get(3, uintptr(unsafe.Pointer(iidEndpointVolume)), clsctxAll, 0)
	meter, _ = device.Get(3, uintptr(unsafe.Pointer(iidMeter)), clsctxAll, 0)
	return volume, meter
}

func (m *Mixer) readDevice(device *com.Object, names map[uint32]string, found *[]Session) {
	manager, err := device.Get(3, uintptr(unsafe.Pointer(iidSessionManager2)), clsctxAll, 0)
	if err != nil {
		return
	}
	defer manager.Release()
	list, err := manager.Get(5)
	if err != nil {
		return
	}
	defer list.Release()
	for i := range count(list) {
		if control, err := list.Get(4, uintptr(i)); err == nil {
			m.readSession(control, names, found)
			control.Release()
		}
	}
}

func (m *Mixer) readSession(control *com.Object, names map[uint32]string, found *[]Session) {
	const active, expired = 1, 2
	state, err := com.Read[int32](control, 3)
	if err != nil || state == expired {
		return
	}
	info, err := control.Query(iidSessionControl2)
	if err != nil {
		return
	}
	defer info.Release()
	volume, err := control.Query(iidSimpleVolume)
	if err != nil {
		return
	}
	meter, _ := control.Query(iidMeter)
	if info.Call(15) == 0 { // IsSystemSoundsSession
		m.sessions = append(m.sessions, session{system: true, volume: volume, meter: meter})
		return
	}
	pid, _ := com.Read[uint32](info, 14)
	path := system.ProcessPath(pid)
	name := names[pid]
	if name == "" && path != "" {
		name = filepath.Base(path)
	}
	if pid == 0 || name == "" {
		volume.Release()
		meter.Release()
		return
	}
	s := Session{App: strings.ToLower(name), Path: path, Active: state == active}
	if id, err := com.Read[*uint16](info, 13); err == nil && id != nil {
		s.ID = windows.UTF16PtrToString(id)
		windows.CoTaskMemFree(unsafe.Pointer(id))
	}
	*found = append(*found, s)
	m.sessions = append(m.sessions, session{app: s.App, volume: volume, meter: meter})
}

func count(list *com.Object) int32 {
	n, _ := com.Read[int32](list, 3)
	return n
}
