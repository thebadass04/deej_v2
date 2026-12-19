// Package com calls the few COM interfaces this app needs.
package com

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Object is a COM interface pointer, called by position in its vtable.
type Object struct{ vtbl *[32]uintptr }

// Windows only sees addresses, which do not keep Go's memory alive or in place.
// With go:uintptrescapes, a pointer converted to uintptr in the argument list of
// Call, Try or Get stays valid until they return. Convert it there, not before.

// Call runs a method and returns its raw result.
//
//go:uintptrescapes
func (o *Object) Call(method int, args ...uintptr) uintptr {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[method], all...)
	return r
}

// Try runs a method that returns an HRESULT.
//
//go:uintptrescapes
func (o *Object) Try(method int, args ...uintptr) error {
	if hr := o.Call(method, args...); int32(hr) < 0 {
		return fmt.Errorf("COM method %d failed: 0x%08X", method, uint32(hr))
	}
	return nil
}

// Get calls a method whose last argument returns another interface.
//
//go:uintptrescapes
func (o *Object) Get(method int, args ...uintptr) (*Object, error) {
	out := new(*Object)
	var pin runtime.Pinner // out goes in through a slice, out of reach of the rule above
	pin.Pin(out)
	defer pin.Unpin()
	if err := o.Try(method, append(args, uintptr(unsafe.Pointer(out)))...); err != nil {
		return nil, err
	}
	if *out == nil {
		return nil, fmt.Errorf("COM method %d returned nothing", method)
	}
	return *out, nil
}

// Read calls a method whose only argument returns a plain value.
func Read[T any](o *Object, method int) (T, error) {
	out := new(T)
	err := o.Try(method, uintptr(unsafe.Pointer(out)))
	return *out, err
}

// Query returns another interface of the same object.
func (o *Object) Query(iid *windows.GUID) (*Object, error) {
	return o.Get(0, uintptr(unsafe.Pointer(iid)))
}

// Release gives the object back. It does nothing on nil.
func (o *Object) Release() {
	if o != nil {
		o.Call(2)
	}
}

// GUID parses an interface or class ID.
func GUID(s string) *windows.GUID {
	g, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return &g
}

var (
	ole32            = windows.NewLazySystemDLL("ole32.dll")
	coCreateInstance = ole32.NewProc("CoCreateInstance")
)

const clsctxAll = 23 // any kind of server

// Create makes an object of a class. COM must be initialized on this thread.
func Create(clsid, iid *windows.GUID) (*Object, error) {
	out := new(*Object)
	hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxAll,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(out)))
	if int32(hr) < 0 || *out == nil {
		return nil, fmt.Errorf("CoCreateInstance failed: 0x%08X", uint32(hr))
	}
	return *out, nil
}
