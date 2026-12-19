package system

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	locateDevNode  = windows.NewLazySystemDLL("cfgmgr32.dll").NewProc("CM_Locate_DevNodeW")

	ErrDeclined = errors.New("the Windows permission request was declined")
	ErrNoDevice = errors.New("no USB device is using that port")

	safeID = regexp.MustCompile(`^USB\\[0-9A-Za-z_&.\-]+\\[0-9A-Za-z_&.\-]+$`)
)

// RestartDevice restarts the USB device behind a serial port. Windows asks the
// user for permission.
func RestartDevice(port string) error {
	id := DeviceOn(port)
	if !safeID.MatchString(id) {
		return ErrNoDevice
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
		defer windows.CoUninitialize()
	}
	text := func(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
	info := &struct {
		size, mask              uint32
		window                  uintptr
		verb, file, params, dir *uint16
		show                    int32
		instance, idList        uintptr
		class                   *uint16
		classKey                uintptr
		hotKey                  uint32
		icon                    uintptr
		process                 windows.Handle
	}{
		mask: 0x40, // keep the process handle
		verb: text("runas"), file: text(filepath.Join(dir, "pnputil.exe")),
		params: text(fmt.Sprintf(`/restart-device "%s"`, id)),
	}
	info.size = uint32(unsafe.Sizeof(*info))
	if ok, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(info))); ok == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return ErrDeclined
		}
		return err
	}
	defer windows.CloseHandle(info.process)
	if r, _ := windows.WaitForSingleObject(info.process, 30_000); r != windows.WAIT_OBJECT_0 {
		return errors.New("pnputil did not finish in 30 seconds")
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("pnputil ended with code %d", code)
	}
	return nil
}

// DeviceOn finds the connected USB device that owns a serial port, or "".
func DeviceOn(port string) string {
	const root = `SYSTEM\CurrentControlSet\Enum\USB`
	for _, model := range subkeys(root) {
		for _, serial := range subkeys(root + `\` + model) {
			k, err := registry.OpenKey(registry.LOCAL_MACHINE, root+`\`+model+`\`+serial+`\Device Parameters`, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			name, _, _ := k.GetStringValue("PortName")
			k.Close()
			if !strings.EqualFold(name, port) {
				continue
			}
			id := `USB\` + model + `\` + serial
			p, err := windows.UTF16PtrFromString(id)
			if err != nil {
				continue
			}
			// Unplugged devices stay in the registry; only a present one is located.
			node := new(uint32)
			if r, _, _ := locateDevNode.Call(uintptr(unsafe.Pointer(node)), uintptr(unsafe.Pointer(p)), 0); r == 0 {
				return id
			}
		}
	}
	return ""
}

func subkeys(path string) []string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	return names
}
