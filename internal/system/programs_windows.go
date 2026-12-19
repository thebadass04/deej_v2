package system

import (
	"encoding/xml"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"deej_v2/internal/com"
)

// Program is something installed on this computer that could play sound.
type Program struct {
	App  string // lower-case executable name, as in the Windows mixer
	Name string
	Path string
}

// InstalledPrograms lists the programs of the Start menu and of the Microsoft
// Store, one per executable name.
func InstalledPrograms() []Program {
	found := map[string]bool{}
	var list []Program
	for _, p := range append(storePrograms(), startMenuPrograms()...) {
		p.App = strings.ToLower(filepath.Base(p.Path))
		if p.Name == "" || found[p.App] || uninstaller.MatchString(p.App) {
			continue
		}
		found[p.App] = true
		list = append(list, p)
	}
	return list
}

var (
	uninstaller = regexp.MustCompile(`^unins|uninstall`)
	// Some apps start through an updater: Update.exe --processStart App.exe
	started = regexp.MustCompile(`(?i)--processStart[ =]"?([^"\\/:*?<>|]+?\.exe)`)

	clsidShellLink = com.GUID("00021401-0000-0000-C000-000000000046")
	iidShellLink   = com.GUID("000214F9-0000-0000-C000-000000000046")
	iidPersistFile = com.GUID("0000010B-0000-0000-C000-000000000046")

	loadIndirectString = windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHLoadIndirectString")
)

func startMenuPrograms() []Program {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
		defer windows.CoUninitialize()
	}
	link, err := com.Create(clsidShellLink, iidShellLink)
	if err != nil {
		return nil
	}
	defer link.Release()
	file, err := link.Query(iidPersistFile)
	if err != nil {
		return nil
	}
	defer file.Release()

	var list []Program
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_StartMenu, windows.FOLDERID_CommonStartMenu} {
		root, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			continue
		}
		filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".lnk") {
				return nil
			}
			name, err := windows.UTF16PtrFromString(path)
			if err != nil || file.Try(5, uintptr(unsafe.Pointer(name)), 0) != nil { // IPersistFile.Load, read only
				return nil
			}
			target := linkText(link, 3) // IShellLink.GetPath
			if m := started.FindStringSubmatch(linkText(link, 10)); m != nil {
				target = filepath.Join(filepath.Dir(target), m[1])
			} else if _, err := os.Stat(target); err != nil {
				return nil
			}
			if strings.EqualFold(filepath.Ext(target), ".exe") {
				list = append(list, Program{Name: strings.TrimSuffix(d.Name(), filepath.Ext(path)), Path: target})
			}
			return nil
		})
	}
	return list
}

// linkText calls a method of IShellLink that fills a text buffer.
func linkText(link *com.Object, method int) string {
	buf := make([]uint16, 2048)
	// GetPath has two more arguments, both optional. The others ignore them.
	if link.Try(method, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0) != nil {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// manifest is the part of AppxManifest.xml that says what an app is called.
type manifest struct {
	Identity struct {
		Name string `xml:"Name,attr"`
	}
	Apps []struct {
		ID         string `xml:"Id,attr"`
		Executable string `xml:"Executable,attr"`
		Visual     struct {
			Name string `xml:"DisplayName,attr"`
			List string `xml:"AppListEntry,attr"`
		} `xml:"VisualElements"`
		Aliases []struct {
			Name string `xml:"Alias,attr"`
		} `xml:"Extensions>Extension>AppExecutionAlias>ExecutionAlias"`
	} `xml:"Applications>Application"`
}

func storePrograms() []Program {
	const packages = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
	root, err := registry.OpenKey(registry.CURRENT_USER, packages, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer root.Close()
	names, _ := root.ReadSubKeyNames(-1)

	var list []Program
	for _, full := range names {
		k, err := registry.OpenKey(root, full, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		folder, _, err := k.GetStringValue("PackageRootFolder")
		k.Close()
		if err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(folder, "AppxManifest.xml"))
		if err != nil {
			continue
		}
		list = append(list, manifestPrograms(data, folder, func(text, identity string) string {
			return resourceText(full, identity, text)
		})...)
	}
	return list
}

func manifestPrograms(data []byte, folder string, translate func(text, identity string) string) []Program {
	var m manifest
	if xml.Unmarshal(data, &m) != nil {
		return nil
	}
	var list []Program
	for _, app := range m.Apps {
		if strings.EqualFold(app.Visual.List, "none") {
			continue // hidden helpers
		}
		// The registered executable can be a stub that starts the real one. The
		// command the app offers, or its ID, then carries the name of the latter.
		var candidates []string
		for _, a := range app.Aliases {
			candidates = append(candidates, a.Name)
		}
		for _, exe := range append(candidates, app.ID+".exe", app.Executable) {
			path := filepath.Join(folder, exe)
			if !strings.EqualFold(filepath.Ext(exe), ".exe") || !filepath.IsLocal(exe) {
				continue
			}
			if _, err := os.Stat(path); err == nil {
				list = append(list, Program{Name: translate(app.Visual.Name, m.Identity.Name), Path: path})
				break
			}
		}
	}
	return list
}

// resourceText reads a name that a Store app keeps in its translations.
func resourceText(pkg, identity, text string) string {
	key, isResource := strings.CutPrefix(text, "ms-resource:")
	if !isResource {
		return text
	}
	var uris []string
	if strings.HasPrefix(key, "//") {
		uris = []string{"ms-resource:" + key}
	} else {
		key = strings.TrimPrefix(key, "/")
		uris = []string{"ms-resource://" + identity + "/Resources/" + key, "ms-resource://" + identity + "/" + key}
	}
	for _, uri := range uris {
		source, err := windows.UTF16PtrFromString("@{" + pkg + "?" + uri + "}")
		if err != nil {
			return ""
		}
		buf := make([]uint16, 512)
		hr, _, _ := loadIndirectString.Call(uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
		if hr == 0 {
			return windows.UTF16ToString(buf)
		}
	}
	return ""
}
