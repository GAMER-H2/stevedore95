package docker

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Setup is what can be changed about one service of a compose file without writing one. Values from the .env file are
// filled in. An entry of a list that was there before has its place, counted from 1, in From.
type Setup struct {
	Image    string `json:"image"`
	Command  string `json:"command"`
	Hostname string `json:"hostname"`
	// Network is empty for the app's own one. It can also be host, none, bridge, the name of another network, or
	// custom for what only the compose file can say.
	Network      string    `json:"network"`
	Ports        []PortMap `json:"ports"`
	Volumes      []Mount   `json:"volumes"`
	Env          []Var     `json:"env"`
	Devices      []Device  `json:"devices"`
	Privileged   bool      `json:"privileged"`
	Capabilities []string  `json:"capabilities"`
	Memory       int64     `json:"memory"` // the limit in MB, or 0
	CPUs         float64   `json:"cpus"`   // the limit in cores, or 0
	Shares       int       `json:"shares"` // of the processor when it is busy; 0 is the usual 1024
}

type PortMap struct {
	Host      string `json:"host"` // can have an address in front, or be a range
	Container string `json:"container"`
	Protocol  string `json:"protocol"`
	From      int    `json:"from,omitempty"`
}

type Mount struct {
	Source   string `json:"source"` // a folder, or the name of a volume
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly"`
	From     int    `json:"from,omitempty"`
}

type Var struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	From  int    `json:"from,omitempty"`
}

type Device struct {
	Host      string `json:"host"`
	Container string `json:"container"`
	From      int    `json:"from,omitempty"`
}

// Stamp changes whenever the files do.
func (s Source) Stamp() string {
	sum := sha256.Sum256([]byte(s.Compose + "\x00" + s.Env))
	return hex.EncodeToString(sum[:8])
}

var (
	volumeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	portRange  = regexp.MustCompile(`^(\d{1,5})(?:-(\d{1,5}))?$`)
	imageName  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/:@-]*$`)
	hostName   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,62}$`)
	sole       = regexp.MustCompile(`^\$(?:([A-Za-z_]\w*)|\{([A-Za-z_]\w*)(?::?[-?][^{}]*)?\})$`)
	sizes      = regexp.MustCompile(`(?i)^\s*([\d.]+)\s*([bkmgt]?)(?:i?b)?\s*$`)
)

func isPort(s string) bool {
	m := portRange.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	return a > 0 && a <= 65535 && (m[2] == "" || b >= a && b <= 65535)
}

// tidy checks what somebody entered, and brings it into the form that reading it gives.
func (s *Setup) tidy() error {
	for _, p := range []*string{&s.Image, &s.Command, &s.Hostname, &s.Network} {
		*p = strings.TrimSpace(*p)
	}
	if s.Image != "" && !imageName.MatchString(s.Image) {
		return errors.New("enter the name of a Docker image, such as nginx:latest")
	}
	if s.Hostname != "" && !hostName.MatchString(s.Hostname) {
		return errors.New("the host name can only have letters, numbers, dots and hyphens")
	}
	for i := range s.Ports {
		p := &s.Ports[i]
		p.Host, p.Container, p.Protocol = strings.TrimSpace(p.Host), strings.TrimSpace(p.Container), strings.ToLower(strings.TrimSpace(p.Protocol))
		if p.Protocol == "" {
			p.Protocol = "tcp"
		}
		host := p.Host
		if n := strings.LastIndexByte(host, ':'); n >= 0 {
			if net.ParseIP(strings.Trim(host[:n], "[]")) == nil {
				return fmt.Errorf("%s isn't a port", p.Host)
			}
			host = host[n+1:]
		}
		if !isPort(p.Container) || host != "" && !isPort(host) {
			return errors.New("ports are numbers from 1 to 65535")
		}
	}
	for i := range s.Volumes {
		v := &s.Volumes[i]
		v.Source, v.Target = strings.TrimSpace(v.Source), strings.TrimSpace(v.Target)
		if !strings.HasPrefix(v.Target, "/") || strings.ContainsAny(v.Source+v.Target, ":\n") {
			return errors.New("the folder in the container must be a full path such as /data")
		}
		if v.Source != "" && !strings.ContainsAny(v.Source[:1], "/.~") && !volumeName.MatchString(v.Source) {
			return errors.New("folders on the server must be full paths such as /srv/media")
		}
	}
	seen := map[string]bool{}
	for i := range s.Env {
		v := &s.Env[i]
		if v.Key = strings.TrimSpace(v.Key); v.Key == "" || strings.ContainsAny(v.Key, "= \t\n") {
			return errors.New("the name of a variable can't be empty or have spaces")
		}
		if seen[v.Key] {
			return fmt.Errorf("the variable %s is there twice", v.Key)
		}
		seen[v.Key] = true
	}
	for i := range s.Devices {
		d := &s.Devices[i]
		d.Host, d.Container = strings.TrimSpace(d.Host), strings.TrimSpace(d.Container)
		if d.Container == "" {
			d.Container = d.Host
		}
		if !strings.HasPrefix(d.Host, "/") || !strings.HasPrefix(d.Container, "/") || strings.Contains(d.Host+d.Container, ":") {
			return errors.New("devices are paths such as /dev/dri")
		}
	}
	caps := []string{}
	for _, c := range s.Capabilities {
		if c = strings.ToUpper(strings.TrimSpace(c)); c != "" {
			caps = append(caps, c)
		}
	}
	s.Capabilities = caps
	if s.Memory < 0 || s.CPUs < 0 || s.Shares < 0 || s.Memory > 0 && s.Memory < 6 {
		return errors.New("the limits are too low")
	}
	return nil
}

// Plain is a copy without places in a file, and with empty lists rather than none.
func (s Setup) Plain() Setup {
	s.Ports, s.Volumes, s.Env, s.Devices, s.Capabilities = append([]PortMap{}, s.Ports...), append([]Mount{}, s.Volumes...), append([]Var{}, s.Env...), append([]Device{}, s.Devices...), append([]string{}, s.Capabilities...)
	for i := range s.Ports {
		s.Ports[i].From = 0
	}
	for i := range s.Volumes {
		s.Volumes[i].From = 0
	}
	for i := range s.Env {
		s.Env[i].From = 0
	}
	for i := range s.Devices {
		s.Devices[i].From = 0
	}
	return s
}

// --- reading

func (v vars) value(n *yaml.Node) string {
	if n = real(n); empty(n) || n.Kind != yaml.ScalarNode {
		return ""
	}
	return v.expand(n.Value)
}

func (v vars) port(n *yaml.Node) (PortMap, bool) {
	n = real(n)
	if n.Kind == yaml.MappingNode {
		p := PortMap{Host: v.value(find(n, "published")), Container: v.value(find(n, "target")), Protocol: first(v.value(find(n, "protocol")), "tcp")}
		if ip := v.value(find(n, "host_ip")); ip != "" {
			p.Host = ip + ":" + p.Host
		}
		return p, isPort(p.Container)
	}
	list := parts(n.Value, ':')
	container := parts(list[len(list)-1], '/')
	p := PortMap{Host: v.expand(strings.Join(list[:len(list)-1], ":")), Container: v.expand(container[0]), Protocol: "tcp"}
	if len(container) > 1 {
		p.Protocol = v.expand(container[1])
	}
	return p, isPort(p.Container)
}

func (v vars) mount(n *yaml.Node) (Mount, bool) {
	n = real(n)
	if n.Kind == yaml.MappingNode {
		kind := v.value(find(n, "type"))
		return Mount{Source: v.value(find(n, "source")), Target: v.value(find(n, "target")), ReadOnly: v.value(find(n, "read_only")) == "true"}, kind == "bind" || kind == "volume"
	}
	list := parts(n.Value, ':')
	switch len(list) {
	case 1:
		m := Mount{Target: v.expand(list[0])}
		return m, !strings.Contains(m.Target, ":")
	case 2, 3:
		m := Mount{Source: v.expand(list[0]), Target: v.expand(list[1])}
		if len(list) == 3 {
			m.ReadOnly = slices.Contains(strings.Split(v.expand(list[2]), ","), "ro")
		}
		return m, true
	}
	return Mount{}, false
}

func (v vars) device(n *yaml.Node) (Device, bool) {
	if n = real(n); n.Kind != yaml.ScalarNode {
		return Device{}, false
	}
	list := parts(n.Value, ':')
	d := Device{Host: v.expand(list[0])}
	if d.Container = d.Host; len(list) > 1 {
		d.Container = v.expand(list[1])
	}
	return d, strings.HasPrefix(d.Host, "/")
}

func (v vars) env(n *yaml.Node) []Var {
	out := []Var{}
	if n = real(n); empty(n) {
		return out
	}
	for i, x := range n.Content {
		if n.Kind == yaml.MappingNode {
			if i%2 == 1 || x.Value == "<<" {
				continue
			}
			value := v.value(n.Content[i+1])
			if empty(real(n.Content[i+1])) {
				value, _ = v.get(x.Value) // it is handed through
			}
			out = append(out, Var{x.Value, value, i/2 + 1})
		} else if key, value, ok := strings.Cut(real(x).Value, "="); ok {
			out = append(out, Var{key, v.expand(value), i + 1})
		} else {
			value, _ = v.get(key)
			out = append(out, Var{key, value, i + 1})
		}
	}
	return out
}

func each[T any](n *yaml.Node, read func(*yaml.Node) (T, bool), place func(*T, int)) []T {
	out := []T{}
	if n = real(n); n == nil || n.Kind != yaml.SequenceNode {
		return out
	}
	for i, x := range n.Content {
		if v, ok := read(x); ok {
			place(&v, i+1)
			out = append(out, v)
		}
	}
	return out
}

func words(n *yaml.Node, v vars) string {
	if n = real(n); empty(n) {
		return ""
	}
	if n.Kind == yaml.ScalarNode {
		return strings.TrimSpace(v.expand(n.Value))
	}
	out := []string{}
	for _, x := range n.Content {
		w := v.value(x)
		if w == "" || strings.ContainsAny(w, " \t\n'\"\\$`;&|<>()*?#~") {
			w = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

func megabytes(s string) int64 {
	m := sizes.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	unit := map[string]float64{"": 1, "b": 1, "k": 1 << 10, "m": 1 << 20, "g": 1 << 30, "t": 1 << 40}[strings.ToLower(m[2])]
	return int64(math.Ceil(n * unit / (1 << 20)))
}

var limits = []string{"deploy", "resources", "limits"}

// network says which one of the choices a service has.
func (v vars) network(root, svc *yaml.Node) string {
	if mode := v.value(find(svc, "network_mode")); mode != "" {
		if slices.Contains([]string{"host", "none", "bridge"}, mode) {
			return mode
		}
		return "custom"
	}
	n, names := find(svc, "networks"), []string{}
	if !empty(n) {
		for i, x := range n.Content {
			if n.Kind == yaml.SequenceNode {
				names = append(names, v.value(x))
			} else if i%2 == 0 {
				if !empty(real(n.Content[i+1])) {
					return "custom" // with an address or another name in it
				}
				names = append(names, x.Value)
			}
		}
	}
	names = slices.DeleteFunc(names, func(s string) bool { return s == "default" })
	if len(names) == 0 {
		return ""
	}
	if top := find(root, "networks", names[0]); len(names) == 1 && v.value(find(top, "external")) == "true" {
		return first(v.value(find(top, "name")), names[0])
	}
	return "custom"
}

func (v vars) setup(root, svc *yaml.Node) Setup {
	s := Setup{
		Image: v.value(find(svc, "image")), Command: words(find(svc, "command"), v), Hostname: v.value(find(svc, "hostname")), Network: v.network(root, svc),
		Ports:      each(find(svc, "ports"), v.port, func(p *PortMap, i int) { p.From = i }),
		Volumes:    each(find(svc, "volumes"), v.mount, func(m *Mount, i int) { m.From = i }),
		Devices:    each(find(svc, "devices"), v.device, func(d *Device, i int) { d.From = i }),
		Env:        v.env(find(svc, "environment")),
		Privileged: v.value(find(svc, "privileged")) == "true", Capabilities: []string{},
		Memory: megabytes(first(v.value(find(svc, append(limits, "memory")...)), v.value(find(svc, "mem_limit")))),
	}
	s.CPUs, _ = strconv.ParseFloat(first(v.value(find(svc, append(limits, "cpus")...)), v.value(find(svc, "cpus"))), 64)
	s.Shares, _ = strconv.Atoi(v.value(find(svc, "cpu_shares")))
	if n := find(svc, "cap_add"); n != nil {
		for _, x := range n.Content {
			s.Capabilities = append(s.Capabilities, strings.ToUpper(v.value(x)))
		}
	}
	return s
}

func (s Source) service(name string) (root, svc *yaml.Node, v vars, err error) {
	_, root, err = (&document{s.Compose}).root()
	if err != nil {
		return nil, nil, nil, err
	}
	if svc = find(root, "services", name); svc == nil || svc.Kind != yaml.MappingNode {
		return nil, nil, nil, errByHand
	}
	v, _ = dotenv(s.Env)
	return root, svc, v, nil
}

// Setup reads one service.
func (s Source) Setup(service string) (Setup, error) {
	root, svc, v, err := s.service(service)
	if err != nil {
		return Setup{}, err
	}
	return v.setup(root, svc), nil
}

// --- writing

// editor changes one service. A value that comes from the .env file as a whole is changed there, unless literal is set.
type editor struct {
	document
	vars
	path    []string
	env     string
	literal bool
}

func escape(s string) string { return strings.ReplaceAll(s, "$", "$$") }

func (e *editor) text(raw, now string) string {
	if e.expand(raw) == now {
		return raw
	}
	if m := sole.FindStringSubmatch(raw); m != nil && !e.literal {
		e.env = setDotenv(e.env, m[1]+m[2], now)
		return raw
	}
	return escape(now)
}

func edited(n *yaml.Node, value string) *yaml.Node {
	c := *real(n)
	c.Value, c.Tag, c.Anchor, c.FootComment = value, "!!str", "", ""
	return &c
}

func quoted(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s, Style: yaml.DoubleQuotedStyle}
}

// field changes one key of an entry that is written as a mapping.
func (e *editor) field(m *yaml.Node, key, now string) {
	i := at(m, key)
	switch {
	case i >= 0 && now != "":
		if raw := real(m.Content[i+1]).Value; e.text(raw, now) != raw {
			m.Content[i+1] = edited(m.Content[i+1], e.text(raw, now))
		}
	case i >= 0:
		m.Content = append(m.Content[:i:i], m.Content[i+2:]...)
	case now != "":
		m.Content = append(m.Content, scalar(key), scalar(escape(now)))
	}
}

func cloned(n *yaml.Node) *yaml.Node {
	c := *real(n)
	c.Anchor, c.Content = "", slices.Clone(c.Content)
	return &c
}

func (e *editor) writePort(n *yaml.Node, old, p PortMap) *yaml.Node {
	if n == nil {
		s := escape(p.Container)
		if p.Host != "" {
			s = escape(p.Host) + ":" + s
		}
		if p.Protocol != "tcp" {
			s += "/" + escape(p.Protocol)
		}
		return quoted(s)
	}
	if n = real(n); n.Kind == yaml.MappingNode {
		c, ip, host := cloned(n), "", p.Host
		if i := strings.LastIndexByte(host, ':'); i >= 0 {
			ip, host = host[:i], host[i+1:]
		}
		e.field(c, "host_ip", ip)
		e.field(c, "published", host)
		e.field(c, "target", p.Container)
		if p.Protocol != old.Protocol {
			e.field(c, "protocol", p.Protocol)
		}
		return c
	}
	list := parts(n.Value, ':')
	container := parts(list[len(list)-1], '/')
	s := e.text(container[0], p.Container)
	if p.Protocol != old.Protocol {
		if p.Protocol != "tcp" {
			s += "/" + p.Protocol
		}
	} else if len(container) > 1 {
		s += "/" + container[1]
	}
	if host := e.text(strings.Join(list[:len(list)-1], ":"), p.Host); host != "" {
		s = host + ":" + s
	}
	c := edited(n, s)
	c.Style = yaml.DoubleQuotedStyle
	return c
}

func (e *editor) writeMount(n *yaml.Node, old, m Mount) *yaml.Node {
	if n == nil {
		s := escape(m.Target)
		if m.Source != "" {
			s = escape(m.Source) + ":" + s
		}
		if m.ReadOnly && m.Source != "" {
			s += ":ro"
		}
		return scalar(s)
	}
	if n = real(n); n.Kind == yaml.MappingNode {
		c := cloned(n)
		e.field(c, "source", m.Source)
		e.field(c, "target", m.Target)
		if m.ReadOnly != old.ReadOnly {
			i := at(c, "read_only")
			if i >= 0 {
				c.Content = append(c.Content[:i:i], c.Content[i+2:]...)
			}
			if m.ReadOnly {
				c.Content = append(c.Content, scalar("read_only"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
			}
		}
		if i := at(c, "type"); i >= 0 && m.Source != old.Source {
			kind := "bind"
			if volumeName.MatchString(m.Source) {
				kind = "volume"
			}
			c.Content[i+1] = scalar(kind)
		}
		return c
	}
	list := parts(n.Value, ':')
	if len(list) == 1 {
		list = []string{"", list[0]}
	}
	mode := []string{}
	if len(list) == 3 {
		mode = strings.Split(list[2], ",")
	}
	if m.ReadOnly != old.ReadOnly {
		mode = slices.DeleteFunc(mode, func(s string) bool { return s == "ro" || s == "rw" })
		if m.ReadOnly {
			mode = append([]string{"ro"}, mode...)
		}
	}
	s := e.text(list[1], m.Target)
	if source := e.text(list[0], m.Source); source != "" {
		s = source + ":" + s
		if len(mode) > 0 {
			s += ":" + strings.Join(mode, ",")
		}
	}
	return edited(n, s)
}

func (e *editor) writeDevice(n *yaml.Node, old, d Device) *yaml.Node {
	if n == nil {
		return scalar(escape(d.Host) + ":" + escape(d.Container))
	}
	list := parts(real(n).Value, ':')
	if len(list) == 1 {
		list = append(list, list[0])
	}
	list[0], list[1] = e.text(list[0], d.Host), e.text(list[1], d.Container)
	return edited(n, strings.Join(list, ":"))
}

func (e *editor) writeEnv(n *yaml.Node, old, now []Var) *yaml.Node {
	was := map[int]Var{}
	for _, v := range old {
		was[v.From] = v
	}
	kept := map[int]Var{}
	fresh := []Var{}
	for _, v := range now {
		if _, ok := was[v.From]; ok && v.From > 0 {
			kept[v.From] = v
		} else {
			fresh = append(fresh, v)
		}
	}
	n = real(n)
	if !empty(n) && n.Kind == yaml.SequenceNode {
		out := cloned(n)
		out.Content = nil
		for i, x := range n.Content {
			v, ok := kept[i+1]
			if !ok {
				continue
			}
			if v == was[i+1] {
				out.Content = append(out.Content, x)
				continue
			}
			_, raw, _ := strings.Cut(real(x).Value, "=")
			out.Content = append(out.Content, edited(x, v.Key+"="+e.text(raw, v.Value)))
		}
		for _, v := range fresh {
			out.Content = append(out.Content, scalar(v.Key+"="+escape(v.Value)))
		}
		return out
	}
	out := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if !empty(n) {
		out = cloned(n)
		out.Content = nil
		for i := 0; i+1 < len(n.Content); i += 2 {
			v, ok := kept[i/2+1]
			switch key, value := n.Content[i], n.Content[i+1]; {
			case key.Value == "<<" || ok && v == was[i/2+1]:
				out.Content = append(out.Content, key, value)
			case ok && empty(real(value)):
				out.Content = append(out.Content, edited(key, v.Key), scalar(escape(v.Value)))
			case ok:
				out.Content = append(out.Content, edited(key, v.Key), edited(value, e.text(real(value).Value, v.Value)))
			}
		}
	}
	for _, v := range fresh {
		out.Content = append(out.Content, scalar(v.Key), scalar(escape(v.Value)))
	}
	return out
}

// rewrite makes the new form of a list. Entries that a Setup can't show stay in it.
func rewrite[T comparable](e *editor, n *yaml.Node, old, now []T, from func(T) int, write func(n *yaml.Node, old, now T) *yaml.Node) *yaml.Node {
	was, kept := map[int]T{}, map[int]T{}
	for _, v := range old {
		was[from(v)] = v
	}
	fresh := []T{}
	for _, v := range now {
		if _, ok := was[from(v)]; ok {
			kept[from(v)] = v
		} else {
			fresh = append(fresh, v)
		}
	}
	out := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	if n = real(n); n != nil && n.Kind == yaml.SequenceNode {
		out = cloned(n)
		out.Content = nil
		for i, x := range n.Content {
			before, shown := was[i+1]
			after, ok := kept[i+1]
			switch {
			case !shown || ok && before == after:
				out.Content = append(out.Content, x)
			case ok:
				out.Content = append(out.Content, write(x, before, after))
			}
		}
	}
	var none T
	for _, v := range fresh {
		out.Content = append(out.Content, write(nil, none, v))
	}
	return out
}

func (e *editor) set(key string, n *yaml.Node) error {
	if n != nil && n.Kind != yaml.ScalarNode && len(n.Content) == 0 {
		n = nil
	}
	if _, root, err := e.root(); err == nil && n != nil {
		if old := find(root, append(slices.Clone(e.path), key)...); old != nil && same(old, n) {
			return nil // only the .env file changes
		}
	}
	return e.document.set(e.path, key, n)
}

func (e *editor) apply(root, svc *yaml.Node, old, now Setup) error {
	do := []error{}
	if now.Image != old.Image {
		raw := ""
		if n := find(svc, "image"); n != nil {
			raw = n.Value
		}
		was, is := parts(raw, ':'), parts(now.Image, ':')
		if len(was) == 2 && len(is) == 2 && e.expand(was[0]) == is[0] {
			raw = was[0] + ":" + e.text(was[1], is[1]) // several services can share the version
		} else {
			raw = e.text(raw, now.Image)
		}
		do = append(do, e.set("image", scalar(raw)))
	}
	text := func(key, old, now string) {
		if old == now {
			return
		}
		if now == "" {
			do = append(do, e.set(key, nil))
			return
		}
		raw := ""
		if n := find(svc, key); n != nil && n.Kind == yaml.ScalarNode {
			raw = n.Value
		}
		do = append(do, e.set(key, scalar(e.text(raw, now))))
	}
	text("command", old.Command, now.Command)
	text("hostname", old.Hostname, now.Hostname)
	if now.Network != old.Network {
		do = append(do, e.set("network_mode", nil), e.set("networks", nil))
		switch now.Network {
		case "":
		case "custom":
			return errors.New("unknown setting for the app")
		case "host", "none", "bridge":
			do = append(do, e.set("network_mode", scalar(now.Network)))
		default:
			do = append(do, e.set("networks", &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{scalar("default"), scalar(now.Network)}}),
				e.document.set([]string{"networks"}, now.Network, mapping("external", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})))
		}
	}
	a, b := old.Plain(), now.Plain()
	if !reflect.DeepEqual(a.Ports, b.Ports) {
		do = append(do, e.set("ports", rewrite(e, find(svc, "ports"), old.Ports, now.Ports, func(p PortMap) int { return p.From }, e.writePort)))
		e.casaOS(root, old.Ports, now.Ports, &do)
	}
	if !reflect.DeepEqual(a.Volumes, b.Volumes) {
		do = append(do, e.set("volumes", rewrite(e, find(svc, "volumes"), old.Volumes, now.Volumes, func(m Mount) int { return m.From }, e.writeMount)))
		for _, m := range now.Volumes {
			if volumeName.MatchString(m.Source) && at(find(root, "volumes"), m.Source) < 0 {
				do = append(do, e.document.set([]string{"volumes"}, m.Source, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}))
			}
		}
	}
	if !reflect.DeepEqual(a.Devices, b.Devices) {
		do = append(do, e.set("devices", rewrite(e, find(svc, "devices"), old.Devices, now.Devices, func(d Device) int { return d.From }, e.writeDevice)))
	}
	if !reflect.DeepEqual(a.Env, b.Env) {
		do = append(do, e.set("environment", e.writeEnv(find(svc, "environment"), old.Env, now.Env)))
	}
	if !reflect.DeepEqual(a.Capabilities, b.Capabilities) {
		list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, c := range now.Capabilities {
			list.Content = append(list.Content, scalar(escape(c)))
		}
		do = append(do, e.set("cap_add", list))
	}
	if now.Privileged != old.Privileged {
		var n *yaml.Node
		if now.Privileged {
			n = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"}
		}
		do = append(do, e.set("privileged", n))
	}
	limit := func(short, long, value string) {
		path, key := e.path, short
		if find(svc, append(limits, long)...) != nil {
			path, key = append(slices.Clone(e.path), limits...), long
			if value == "" {
				do = append(do, e.set(short, nil))
			}
		}
		var n *yaml.Node
		if value != "" {
			n = scalar(value)
		}
		do = append(do, e.document.set(path, key, n))
	}
	if now.Memory != old.Memory {
		value := ""
		if now.Memory > 0 {
			value = strconv.FormatInt(now.Memory, 10) + "m"
		}
		limit("mem_limit", "memory", value)
	}
	if now.CPUs != old.CPUs {
		value := ""
		if now.CPUs > 0 {
			value = strconv.FormatFloat(now.CPUs, 'f', -1, 64)
		}
		limit("cpus", "cpus", value)
	}
	if now.Shares != old.Shares {
		var n *yaml.Node
		if now.Shares > 0 {
			n = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(now.Shares)}
		}
		do = append(do, e.set("cpu_shares", n))
	}
	return errors.Join(do...)
}

// casaOS keeps the link to the page of an app from CasaOS, which has the port on the server in it.
func (e *editor) casaOS(root *yaml.Node, old, now []PortMap, do *[]error) {
	link := e.value(find(root, "x-casaos", "port_map"))
	for _, p := range old {
		if link == "" || p.Host != link {
			continue
		}
		for _, q := range now {
			if q.From == p.From && q.Host != p.Host {
				*do = append(*do, e.document.set([]string{"x-casaos"}, "port_map", quoted(q.Host)))
			}
		}
	}
}

// With is the source with a changed service.
func (s Source) With(service string, now Setup) (Source, error) {
	if err := now.tidy(); err != nil {
		return s, err
	}
	root, svc, v, err := s.service(service)
	if err != nil {
		return s, err
	}
	old := v.setup(root, svc)
	if now.Image == "" && old.Image != "" {
		return s, errors.New("enter the name of a Docker image, such as nginx:latest")
	}
	if reflect.DeepEqual(old.Plain(), now.Plain()) {
		return s, nil
	}
	// A value in the .env file can be used in several places. If changing it there would change more of this service
	// than was asked for, it is written into the compose file instead.
	for _, literal := range []bool{false, true} {
		e := &editor{document: document{s.Compose}, vars: v, path: []string{"services", service}, env: s.Env, literal: literal}
		if err := e.apply(root, svc, old, now); err != nil {
			return s, err
		}
		out := Source{Compose: e.document.text, Env: e.env}
		if got, err := out.Setup(service); err == nil && reflect.DeepEqual(got.Plain(), now.Plain()) {
			return out, nil
		}
	}
	return s, errByHand
}

// --- starting with the server

func starts(policy string) bool { return policy == "always" || policy == "unless-stopped" }

// Autostart changes whether the services start with the server. Those that only do something once are left alone, and so
// are the ones in skip.
func (s Source) Autostart(on bool, skip map[string]bool) (Source, []string, error) {
	d := document{s.Compose}
	_, root, err := d.root()
	if err != nil {
		return s, nil, err
	}
	v, _ := dotenv(s.Env)
	services := find(root, "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return s, nil, errors.New("the compose file has no services")
	}
	once := map[string]bool{}
	for i := 1; i < len(services.Content); i += 2 {
		if on := find(services.Content[i], "depends_on"); on != nil && on.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(on.Content); j += 2 {
				if v.value(find(on.Content[j+1], "condition")) == "service_completed_successfully" {
					once[on.Content[j].Value] = true
				}
			}
		}
	}
	changed := []string{}
	for i := 0; i+1 < len(services.Content); i += 2 {
		name := services.Content[i].Value
		if once[name] || skip[name] || starts(v.value(find(services.Content[i+1], "restart"))) == on {
			continue
		}
		policy := quoted("no") // otherwise it would be false
		if on {
			policy = scalar("unless-stopped")
		}
		if err := d.set([]string{"services", name}, "restart", policy); err != nil {
			return s, nil, err
		}
		changed = append(changed, name)
	}
	return Source{Compose: d.text, Env: s.Env}, changed, nil
}

// --- new apps

var secretName = regexp.MustCompile(`(?i)pass|secret|token|key`)

// NewSource writes the compose file of an app with one service. Passwords go into its .env file, which only root can
// read.
func NewSource(name string, meta Meta, s Setup) (Source, error) {
	if err := s.tidy(); err != nil {
		return Source{}, err
	}
	if s.Image == "" {
		return Source{}, errors.New("enter the name of a Docker image, such as nginx:latest")
	}
	about := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, x := range [][2]string{{"title", meta.Title}, {"icon", meta.Icon}, {"website", meta.Website}} {
		if x[1] != "" {
			about.Content = append(about.Content, scalar(x[0]), scalar(x[1]))
		}
	}
	if meta.Web.Port > 0 {
		web := mapping("service", scalar(name))
		web.Content = append(web.Content, scalar("port"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(meta.Web.Port)}, scalar("scheme"), scalar(first(meta.Web.Scheme, "http")))
		about.Content = append(about.Content, scalar("web"), web)
	}
	svc := mapping("image", scalar(s.Image))
	svc.Content = append(svc.Content, scalar("restart"), scalar("unless-stopped"))
	env, vars := "", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, v := range s.Env {
		value := escape(v.Value)
		if secretName.MatchString(v.Key) && nameEnd(v.Key) == len(v.Key) && v.Value != "" {
			env, value = setDotenv(env, v.Key, v.Value), "${"+v.Key+"}"
		}
		vars.Content = append(vars.Content, scalar(v.Key), scalar(value))
	}
	if len(vars.Content) > 0 {
		svc.Content = append(svc.Content, scalar("environment"), vars)
	}
	doc := mapping("x-stevedore95", about)
	doc.Content = append(doc.Content, scalar("services"), mapping(name, svc))
	text, err := encode(doc)
	if err != nil {
		return Source{}, err
	}
	return Source{Compose: text, Env: env}.With(name, s)
}

// GuessWebPort is the port in the container most likely to have a web page, or 0.
func GuessWebPort(ports []PortMap) int {
	list := []Port{}
	for _, p := range ports {
		n, err := strconv.Atoi(p.Container)
		if err == nil && p.Protocol != "udp" {
			list = append(list, Port{PrivatePort: n, PublicPort: n, Type: "tcp"})
		}
	}
	if web := guessWeb(list); web != nil {
		return web.Port
	}
	return 0
}
