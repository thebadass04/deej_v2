package mixer

import (
	"errors"
	"io"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// Serial opens the real ports of this computer.
type Serial struct{ Baud func() int }

func (s Serial) List() ([]Port, error) {
	found, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, err
	}
	ports := make([]Port, 0, len(found))
	for _, p := range found {
		ports = append(ports, Port{Name: p.Name, USB: p.IsUSB})
	}
	return ports, nil
}

func (s Serial) Open(name string) (io.ReadCloser, error) {
	port, err := serial.Open(name, &serial.Mode{BaudRate: s.Baud()})
	if err != nil {
		var pe *serial.PortError
		if errors.As(err, &pe) {
			switch pe.Code() {
			case serial.PortBusy, serial.PermissionDenied:
				return nil, ErrBusy
			case serial.PortNotFound:
				return nil, ErrMissing
			}
		}
		return nil, err
	}
	if err := port.SetReadTimeout(250 * time.Millisecond); err != nil {
		port.Close()
		return nil, err
	}
	return port, nil
}
