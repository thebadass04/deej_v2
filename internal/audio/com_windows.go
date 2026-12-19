package audio

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// object is a COM interface pointer, called by position in its vtable. Only
// the handful of Core Audio methods this app needs are used.
type object struct{ vtbl *[32]uintptr }

func (o *object) call(method int, args ...uintptr) uintptr {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[method], all...)
	return r
}

func (o *object) try(method int, args ...uintptr) error {
	if hr := o.call(method, args...); int32(hr) < 0 {
		return fmt.Errorf("COM method %d failed: 0x%08X", method, uint32(hr))
	}
	return nil
}

// get calls a method whose last argument returns another interface.
func (o *object) get(method int, args ...uintptr) (*object, error) {
	out := new(*object) // on the heap: the stack may move during the call
	if err := o.try(method, append(args, uintptr(unsafe.Pointer(out)))...); err != nil {
		return nil, err
	}
	if *out == nil {
		return nil, fmt.Errorf("COM method %d returned nothing", method)
	}
	return *out, nil
}

// read calls a method whose only argument returns a plain value.
func read[T any](o *object, method int) (T, error) {
	out := new(T)
	err := o.try(method, uintptr(unsafe.Pointer(out)))
	return *out, err
}

func (o *object) query(iid *windows.GUID) (*object, error) {
	return o.get(0, uintptr(unsafe.Pointer(iid)))
}

func (o *object) release() {
	if o != nil {
		o.call(2)
	}
}

func guid(s string) *windows.GUID {
	g, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return &g
}

var (
	clsidDeviceEnumerator = guid("BCDE0395-E52F-467C-8E3D-C4579291692E")
	iidDeviceEnumerator   = guid("A95664D2-9614-4F35-A746-DE8DB63617E6")
	iidSessionManager2    = guid("77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F")
	iidSessionControl2    = guid("BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D")
	iidSimpleVolume       = guid("87CE5498-68D6-44E5-9215-6DA47EF883D8")
	iidEndpointVolume     = guid("5CDF2C82-841E-4546-9722-0CF74078229A")

	ole32            = windows.NewLazySystemDLL("ole32.dll")
	coCreateInstance = ole32.NewProc("CoCreateInstance")
)

const clsctxAll = 23

func createInstance(clsid, iid *windows.GUID) (*object, error) {
	out := new(*object)
	hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxAll,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(out)))
	if int32(hr) < 0 || *out == nil {
		return nil, fmt.Errorf("CoCreateInstance failed: 0x%08X", uint32(hr))
	}
	return *out, nil
}
