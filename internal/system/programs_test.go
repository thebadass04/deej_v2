package system

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"testing"
)

const storeManifest = `<?xml version="1.0"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10" xmlns:uap="u" xmlns:uap3="u3" xmlns:desktop="d">
  <Identity Name="Example.Music"/>
  <Applications>
    <Application Id="Music" Executable="Migrator.exe">
      <uap:VisualElements DisplayName="ms-resource:Title"/>
      <Extensions><uap3:Extension><uap3:AppExecutionAlias><desktop:ExecutionAlias Alias="Music.exe"/></uap3:AppExecutionAlias></uap3:Extension></Extensions>
    </Application>
    <Application Id="Cli" Executable="cli.exe"><uap:VisualElements DisplayName="Cli" AppListEntry="none"/></Application>
    <Application Id="App" Executable="sub\Player.exe"><uap:VisualElements DisplayName="Player"/></Application>
    <Application Id="Outside" Executable="..\outside.exe"><uap:VisualElements DisplayName="Outside"/></Application>
  </Applications>
</Package>`

func TestManifestPrograms(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pkg")
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	for _, f := range []string{"Music.exe", "Migrator.exe", "cli.exe", `sub\Player.exe`, `..\outside.exe`} {
		os.WriteFile(filepath.Join(dir, f), nil, 0o644)
	}
	got := manifestPrograms([]byte(storeManifest), dir, func(text, identity string) string { return identity + "/" + text })
	want := []Program{
		{Name: "Example.Music/ms-resource:Title", Path: filepath.Join(dir, "Music.exe")},
		{Name: "Example.Music/Player", Path: filepath.Join(dir, `sub\Player.exe`)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestStartedThroughUpdater(t *testing.T) {
	for args, want := range map[string]string{
		`--processStart Discord.exe`: "Discord.exe", `--processStart "My App.exe" --x`: "My App.exe",
		`--processStart ..\evil.exe`: "", `--other`: "",
	} {
		got := ""
		if m := started.FindStringSubmatch(args); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%s: got %q", args, got)
		}
	}
}

// TestInstalled only reads, and shows what this computer has: DEEJ_V2_LIVE=1 go test -v
func TestInstalled(t *testing.T) {
	if os.Getenv("DEEJ_V2_LIVE") == "" {
		t.Skip("set DEEJ_V2_LIVE=1 to list the programs of this computer")
	}
	list := InstalledPrograms()
	for _, p := range list {
		t.Logf("%-36s %s", p.App, p.Name)
	}
	if len(list) == 0 {
		t.Fatal("nothing found")
	}
}

// Windows reads memory that belongs to Go during each call. Collecting garbage
// all the time brings out any that was not kept alive, as a crash.
func TestInstalledWhileCollectingGarbage(t *testing.T) {
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
				debug.FreeOSMemory()
			}
		}
	}()
	want := len(InstalledPrograms())
	for range 3 {
		if got := len(InstalledPrograms()); got != want {
			t.Errorf("found %d programs, then %d", want, got)
		}
	}
	close(stop)
	<-stopped
}
