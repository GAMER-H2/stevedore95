package docker

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Web says where an app's web page is. Port is the container port, unless
// Published is set, in which case it is already the port on the server.
type Web struct {
	Service   string `yaml:"service" json:"service"`
	Port      int    `yaml:"port" json:"port"`
	Scheme    string `yaml:"scheme" json:"scheme,omitempty"`
	Path      string `yaml:"path" json:"path,omitempty"`
	Published bool   `yaml:"-" json:"-"`
}

// Meta is the x-stevedore95 block of a compose file.
type Meta struct {
	Title       string  `yaml:"title" json:"title"`
	Icon        string  `yaml:"icon" json:"icon"`
	Category    string  `yaml:"category" json:"category"`
	Tagline     string  `yaml:"tagline" json:"tagline"`
	Description string  `yaml:"description" json:"description"`
	Website     string  `yaml:"website" json:"website"`
	Notes       string  `yaml:"notes" json:"notes,omitempty"`
	Web         Web     `yaml:"web" json:"web"`
	Inputs      []Input `yaml:"inputs" json:"inputs"`
}

// Input is a value the store asks for before installing. It ends up in .env.
type Input struct {
	Key     string `yaml:"key" json:"key"`
	Label   string `yaml:"label" json:"label"`
	Type    string `yaml:"type" json:"type"` // text, password, port, path
	Default string `yaml:"default" json:"default"`
	Help    string `yaml:"help" json:"help,omitempty"`
}

type Compose struct {
	Name     string `yaml:"name"`
	Services map[string]struct {
		Image string `yaml:"image"`
	} `yaml:"services"`
	Meta   *Meta          `yaml:"x-stevedore95"`
	CasaOS map[string]any `yaml:"x-casaos"`
}

func ParseCompose(raw []byte) (Compose, error) {
	var c Compose
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("compose file: %w", err)
	}
	if c.Meta == nil && c.CasaOS != nil {
		c.Meta = fromCasaOS(c.CasaOS)
	}
	return c, nil
}

// fromCasaOS keeps names, icons and web ports of apps first installed with CasaOS.
func fromCasaOS(x map[string]any) *Meta {
	str := func(k string) string {
		switch v := x[k].(type) {
		case string:
			return v
		case int:
			return fmt.Sprint(v)
		case map[string]any: // translated text
			for _, lang := range []string{"custom", "en_us", "en_US"} {
				if s, ok := v[lang].(string); ok && s != "" {
					return s
				}
			}
		}
		return ""
	}
	m := &Meta{Title: str("title"), Icon: str("icon"), Tagline: str("tagline"), Category: str("category")}
	m.Web = Web{Service: str("main"), Scheme: str("scheme"), Path: str("index"), Published: true}
	fmt.Sscan(str("port_map"), &m.Web.Port)
	return m
}

// ProjectName applies compose's own rule for turning a folder into a project name.
func ProjectName(dir string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(dir) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	return strings.TrimLeft(b.String(), "_-")
}
