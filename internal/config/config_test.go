package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const deejConfig = "slider_mapping:\r\n  0: Discord.exe\r\n  2:\r\n    - chrome.exe\r\n    - Speakers (USB)\r\n    - deej.current\r\n  3: discord.exe\r\n" +
	"invert_sliders: true\r\ncom_port: com3\r\nbaud_rate: 9600\r\nnoise_reduction: high\r\n"

func TestImportDeejAndReload(t *testing.T) {
	dir := t.TempDir()
	yaml := filepath.Join(dir, "config.yaml")
	os.WriteFile(yaml, []byte(deejConfig), 0o644)

	path := filepath.Join(dir, "sub", "config.json")
	c, fresh, err := Load(path)
	if err != nil || !fresh {
		t.Fatal(fresh, err)
	}
	skipped, err := c.ImportDeej(yaml)
	if err != nil || !reflect.DeepEqual(skipped, []string{"Speakers (USB)"}) {
		t.Fatal(skipped, err)
	}
	want := [][]string{{"discord.exe"}, {}, {"chrome.exe", "deej.current"}, {}}
	if !reflect.DeepEqual(c.Sliders, want) || c.LastPort != "COM3" || !c.Settings.Invert || c.Settings.Noise != "high" {
		t.Fatalf("%+v", c)
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	again, fresh, err := Load(path)
	if err != nil || fresh || !reflect.DeepEqual(again, c) {
		t.Fatalf("%v %v\n%+v\n%+v", fresh, err, again, c)
	}
}

func TestBrokenFileIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte("{oops"), 0o644)
	c, _, err := Load(path)
	if err == nil || c.SliderCount != 4 {
		t.Fatal(c, err)
	}
	if _, err := os.Stat(path + ".broken"); err != nil {
		t.Fatal(err)
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{" Discord.EXE ": "discord.exe", "master": "master", "": "", ".exe": "", `..\a.exe`: "", "notepad": ""} {
		if got := Normalize(in); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
}
