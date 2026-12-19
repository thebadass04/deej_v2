// Package system holds the Windows odds and ends: processes, app names and
// icons, the window in front, and recovering a mixer that stopped answering.
package system

import (
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var enumChildWindows = user32.NewProc("EnumChildWindows")

// ProcessNames maps every running process to its executable name.
func ProcessNames() map[uint32]string {
	names := map[uint32]string{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return names
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		names[e.ProcessID] = windows.UTF16ToString(e.ExeFile[:])
	}
	return names
}

// ProcessPath returns the full path of a process, or "" when Windows refuses.
func ProcessPath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// Windows callbacks are never freed, so all calls share one.
var (
	childMu       sync.Mutex
	childSeen     func(windows.HWND)
	childCallback = syscall.NewCallback(func(w windows.HWND, _ uintptr) uintptr {
		childSeen(w)
		return 1
	})
)

// ForegroundApps returns the executables that own the window in front, in
// lower case. Store apps live inside a host process, so there can be several.
func ForegroundApps() []string {
	window := windows.GetForegroundWindow()
	if window == 0 {
		return nil
	}
	pids := map[uint32]bool{}
	add := func(w windows.HWND) {
		var pid uint32
		windows.GetWindowThreadProcessId(w, &pid)
		pids[pid] = true
	}
	add(window)
	childMu.Lock()
	childSeen = add
	enumChildWindows.Call(uintptr(window), childCallback, 0)
	childMu.Unlock()

	var apps []string
	for pid := range pids {
		if path := ProcessPath(pid); path != "" {
			apps = append(apps, strings.ToLower(filepath.Base(path)))
		}
	}
	return apps
}

// FindDeej returns the path of the running deej, or "".
func FindDeej() string {
	for pid, name := range ProcessNames() {
		if strings.EqualFold(name, "deej.exe") {
			if path := ProcessPath(pid); path != "" {
				return path
			}
		}
	}
	return ""
}

// CloseDeej ends every running deej, which holds on to the mixer's port.
func CloseDeej() error {
	var failed error
	for pid, name := range ProcessNames() {
		if !strings.EqualFold(name, "deej.exe") {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
		if err != nil {
			failed = err
			continue
		}
		if err := windows.TerminateProcess(h, 0); err != nil {
			failed = err
		} else {
			windows.WaitForSingleObject(h, 5000)
		}
		windows.CloseHandle(h)
	}
	return failed
}
