package config

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"deej_v2/internal/mixer"
)

// ImportDeej copies the settings of a deej config.yaml. skipped lists the
// targets that have no equivalent here, such as device names.
func (c *Config) ImportDeej(path string) (skipped []string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var in struct {
		Mapping map[string]any `yaml:"slider_mapping"`
		Invert  bool           `yaml:"invert_sliders"`
		Port    string         `yaml:"com_port"`
		Baud    int            `yaml:"baud_rate"`
		Noise   string         `yaml:"noise_reduction"`
	}
	if err := yaml.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &in); err != nil {
		return nil, err
	}
	if in.Mapping == nil {
		return nil, fmt.Errorf("%s has no slider_mapping", path)
	}
	sliders := [][]string{}
	for key, value := range in.Mapping {
		i, err := strconv.Atoi(key)
		if err != nil || i < 0 || i >= 16 {
			continue
		}
		for len(sliders) <= i {
			sliders = append(sliders, []string{})
		}
		list, ok := value.([]any)
		if !ok {
			list = []any{value}
		}
		for _, item := range list {
			if item == nil {
				continue
			}
			raw := strings.TrimSpace(fmt.Sprint(item))
			if t := Normalize(raw); t != "" {
				sliders[i] = append(sliders[i], t)
			} else if raw != "" {
				skipped = append(skipped, raw)
			}
		}
	}
	c.Sliders = sliders
	c.SliderCount = max(len(sliders), 1)
	c.Settings.Invert = in.Invert
	c.Settings.Noise = mixer.Noise(in.Noise)
	c.Baud = in.Baud
	// A hint, not a fixed port: Windows can give the mixer another one later.
	c.LastPort = strings.ToUpper(in.Port)
	c.repair()
	return skipped, nil
}
