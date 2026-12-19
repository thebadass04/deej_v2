package audio

import (
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"deej_v2/internal/system"
)

// Mixer owns the Core Audio objects. They all live on one OS thread.
type Mixer struct {
	jobs chan func()

	enum     *object
	master   *object
	mic      *object
	sessions []session
}

type session struct {
	app    string
	system bool
	volume *object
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
		m.enum, err = createInstance(clsidDeviceEnumerator, iidDeviceEnumerator)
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
		m.master = m.endpointVolume(0)
		m.mic = m.endpointVolume(1)

		outputs, err := m.enum.get(3, 0, 1) // EnumAudioEndpoints(render, active)
		if err != nil {
			return
		}
		defer outputs.release()
		names := system.ProcessNames()
		for i := range count(outputs) {
			if device, err := outputs.get(4, uintptr(i)); err == nil {
				m.readDevice(device, names, &found)
				device.release()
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
				m.master.call(7, bits, 0)
			}
		case Mic:
			if m.mic != nil {
				m.mic.call(7, bits, 0)
			}
		default:
			for _, s := range m.sessions {
				if s.system == (kind == System) && (s.system || s.app == app) {
					s.volume.call(3, bits, 0)
				}
			}
		}
	})
}

func (m *Mixer) forget() {
	m.master.release()
	m.mic.release()
	for _, s := range m.sessions {
		s.volume.release()
	}
	m.master, m.mic, m.sessions = nil, nil, nil
}

func (m *Mixer) endpointVolume(flow uintptr) *object {
	device, err := m.enum.get(4, flow, 0) // GetDefaultAudioEndpoint
	if err != nil {
		return nil
	}
	defer device.release()
	v, err := device.get(3, uintptr(unsafe.Pointer(iidEndpointVolume)), clsctxAll, 0)
	if err != nil {
		return nil
	}
	return v
}

func (m *Mixer) readDevice(device *object, names map[uint32]string, found *[]Session) {
	manager, err := device.get(3, uintptr(unsafe.Pointer(iidSessionManager2)), clsctxAll, 0)
	if err != nil {
		return
	}
	defer manager.release()
	list, err := manager.get(5)
	if err != nil {
		return
	}
	defer list.release()
	for i := range count(list) {
		if control, err := list.get(4, uintptr(i)); err == nil {
			m.readSession(control, names, found)
			control.release()
		}
	}
}

func (m *Mixer) readSession(control *object, names map[uint32]string, found *[]Session) {
	const active, expired = 1, 2
	state, err := read[int32](control, 3)
	if err != nil || state == expired {
		return
	}
	info, err := control.query(iidSessionControl2)
	if err != nil {
		return
	}
	defer info.release()
	volume, err := control.query(iidSimpleVolume)
	if err != nil {
		return
	}
	if info.call(15) == 0 { // IsSystemSoundsSession
		m.sessions = append(m.sessions, session{system: true, volume: volume})
		return
	}
	pid, _ := read[uint32](info, 14)
	path := system.ProcessPath(pid)
	name := names[pid]
	if name == "" && path != "" {
		name = filepath.Base(path)
	}
	if pid == 0 || name == "" {
		volume.release()
		return
	}
	s := Session{App: strings.ToLower(name), Path: path, Active: state == active}
	if id, err := read[*uint16](info, 13); err == nil && id != nil {
		s.ID = windows.UTF16PtrToString(id)
		windows.CoTaskMemFree(unsafe.Pointer(id))
	}
	*found = append(*found, s)
	m.sessions = append(m.sessions, session{app: s.App, volume: volume})
}

func count(list *object) int32 {
	n, _ := read[int32](list, 3)
	return n
}
