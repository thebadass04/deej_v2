package system

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	gdi32               = windows.NewLazySystemDLL("gdi32.dll")
	privateExtractIcons = user32.NewProc("PrivateExtractIconsW")
	getIconInfo         = user32.NewProc("GetIconInfo")
	destroyIcon         = user32.NewProc("DestroyIcon")
	getDC               = user32.NewProc("GetDC")
	releaseDC           = user32.NewProc("ReleaseDC")
	getDIBits           = gdi32.NewProc("GetDIBits")
	deleteObject        = gdi32.NewProc("DeleteObject")
)

// AppName returns the name a program gives itself, e.g. "Google Chrome" for
// chrome.exe, or "" when it has none.
func AppName(path string) string {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 {
		return ""
	}
	data := make([]byte, size)
	if windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&data[0])) != nil {
		return ""
	}
	var langs *[2]uint16
	var n uint32
	if windows.VerQueryValue(unsafe.Pointer(&data[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&langs), &n) != nil || n < 4 {
		return ""
	}
	var text *uint16
	key := `\StringFileInfo\` + hex4(langs[0]) + hex4(langs[1]) + `\FileDescription`
	if windows.VerQueryValue(unsafe.Pointer(&data[0]), key, unsafe.Pointer(&text), &n) != nil || n == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16PtrToString(text))
}

func hex4(v uint16) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[v>>12], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}

// AppIcon returns the icon of an executable as a PNG, or nil.
func AppIcon(path string) []byte {
	const size = 64
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	icon, id := new(uintptr), new(uint32)
	n, _, _ := privateExtractIcons.Call(uintptr(unsafe.Pointer(p)), 0, size, size,
		uintptr(unsafe.Pointer(icon)), uintptr(unsafe.Pointer(id)), 1, 0)
	if n == 0 || uint32(n) == 0xFFFFFFFF || *icon == 0 {
		return nil
	}
	defer destroyIcon.Call(*icon)

	info := new(struct {
		isIcon, x, y uint32
		mask, colour uintptr
	})
	if ok, _, _ := getIconInfo.Call(*icon, uintptr(unsafe.Pointer(info))); ok == 0 {
		return nil
	}
	defer deleteObject.Call(info.mask)
	if info.colour == 0 {
		return nil
	}
	defer deleteObject.Call(info.colour)

	pixels, mask := bitmap(info.colour, size), bitmap(info.mask, size)
	if pixels == nil {
		return nil
	}
	// Old icons have no alpha channel and keep the transparency in the mask.
	hasAlpha := false
	for i := 3; i < len(pixels); i += 4 {
		hasAlpha = hasAlpha || pixels[i] != 0
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i := range size * size {
		a := pixels[i*4+3]
		if !hasAlpha {
			a = 255
			if mask != nil && mask[i*4] != 0 {
				a = 0
			}
		}
		img.SetNRGBA(i%size, i/size, color.NRGBA{R: pixels[i*4+2], G: pixels[i*4+1], B: pixels[i*4], A: a})
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil {
		return nil
	}
	return out.Bytes()
}

func bitmap(handle uintptr, size int32) []byte {
	header := &struct {
		size          uint32
		width, height int32
		planes, bits  uint16
		rest          [8]uint32 // the last two are room for the colours of the mask
	}{size: 40, width: size, height: -size, planes: 1, bits: 32}
	dc, _, _ := getDC.Call(0)
	defer releaseDC.Call(0, dc)
	out := make([]byte, size*size*4)
	n, _, _ := getDIBits.Call(dc, handle, 0, uintptr(size), uintptr(unsafe.Pointer(&out[0])), uintptr(unsafe.Pointer(header)), 0)
	if int32(n) != size {
		return nil
	}
	return out
}
