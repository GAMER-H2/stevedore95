package docker

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

// document is a compose file that is changed key by key. What isn't changed stays as it was written, with its
// comments and empty lines.
type document struct{ text string }

var errByHand = errors.New("this compose file can only be changed in the Compose Editor")

func (d *document) root() (*yaml.Node, *yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(d.text), &doc); err != nil {
		return nil, nil, fmt.Errorf("compose file: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, errors.New("the compose file has no services")
	}
	return &doc, doc.Content[0], nil
}

func scalar(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func mapping(key string, value *yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{scalar(key), value}}
}

func at(m *yaml.Node, key string) int {
	if m != nil && m.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				return i
			}
		}
	}
	return -1
}

func real(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// find reads a value, also one that comes from an anchor. It is nil if there is none.
func find(m *yaml.Node, path ...string) *yaml.Node {
	m = real(m)
	if len(path) == 0 || m == nil {
		return m
	}
	if i := at(m, path[0]); i >= 0 {
		return find(m.Content[i+1], path[1:]...)
	}
	if i := at(m, "<<"); i >= 0 {
		from := []*yaml.Node{m.Content[i+1]}
		if from[0].Kind == yaml.SequenceNode {
			from = from[0].Content
		}
		for _, f := range from {
			if n := find(f, path[0]); n != nil {
				return find(n, path[1:]...)
			}
		}
	}
	return nil
}

func empty(n *yaml.Node) bool { return n == nil || n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

// set changes one key in the mapping at path. Without a value, it takes the key out.
func (d *document) set(path []string, key string, value *yaml.Node) error {
	doc, m, err := d.root()
	if err != nil {
		return err
	}
	above := []*yaml.Node{}
	for n, p := range path {
		i := at(m, p)
		if i < 0 || empty(m.Content[i+1]) {
			if value == nil {
				return nil
			}
			for j := len(path) - 1; j > n; j-- {
				value, key = mapping(key, value), path[j]
			}
			return d.set(path[:n], p, mapping(key, value))
		}
		above = append(above, m)
		if m = m.Content[i+1]; m.Kind != yaml.MappingNode {
			return errByHand
		}
	}
	i := at(m, key)
	if i < 0 && value == nil {
		return nil
	}
	text, neat := splice(d.text, m, key, value)
	inner := m
	switch {
	case value == nil:
		m.Content = append(m.Content[:i:i], m.Content[i+2:]...)
	case i >= 0:
		m.Content[i+1] = value
	default:
		m.Content = append(m.Content, scalar(key), value)
	}
	whole, err := encode(doc)
	if err != nil {
		return err
	}
	// A mapping on one line is written again as a whole, and so is one that is empty now.
	for n := len(above) - 1; !(neat && alike(text, whole)) && n >= 0; n-- {
		text, neat = splice(d.text, above[n], path[n], inner)
		inner = above[n]
	}
	if neat && alike(text, whole) {
		whole = text
	}
	var check any
	if yaml.Unmarshal([]byte(whole), &check) != nil {
		return errByHand
	}
	d.text = whole
	return nil
}

func encode(n *yaml.Node) (string, error) {
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	if err := e.Encode(n); err != nil {
		return "", err
	}
	return b.String(), e.Close()
}

func same(a, b *yaml.Node) bool {
	x, err1 := encode(a)
	y, err2 := encode(b)
	return err1 == nil && err2 == nil && x == y
}

func alike(a, b string) bool {
	var x, y any
	return yaml.Unmarshal([]byte(a), &x) == nil && yaml.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

// splice changes only the lines of one key. It can't do so in every file; the caller checks what came out.
func splice(text string, m *yaml.Node, key string, value *yaml.Node) (string, bool) {
	if m.Style&yaml.FlowStyle != 0 || len(m.Content) == 0 || value == nil && len(m.Content) == 2 {
		return "", false
	}
	i, left := at(m, key), m.Content[0].Column-1
	name := scalar(key)
	last := m.Content[len(m.Content)-2]
	if i >= 0 {
		last = m.Content[i]
		name = &yaml.Node{Kind: yaml.ScalarNode, Tag: last.Tag, Value: last.Value, Style: last.Style, LineComment: last.LineComment}
	}
	lines := strings.SplitAfter(text, "\n")
	start := last.Line - 1
	if start < 0 || start >= len(lines) || len(lines[start]) < left || strings.TrimSpace(lines[start][:left]) != "" {
		return "", false
	}
	end := start + 1
	for n := end; n < len(lines); n++ {
		body := strings.TrimSpace(lines[n])
		if body == "" || body[0] == '#' {
			continue
		}
		if in := len(lines[n]) - len(strings.TrimLeft(lines[n], " ")); in < left || in == left && body != "-" && !strings.HasPrefix(body, "- ") {
			break
		}
		end = n + 1
	}
	out := ""
	if value != nil {
		part, err := encode(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{name, value}})
		if err != nil {
			return "", false
		}
		for l := range strings.SplitAfterSeq(part, "\n") {
			if strings.TrimSpace(l) != "" {
				l = strings.Repeat(" ", left) + l
			}
			out += l
		}
	}
	if i < 0 {
		start = end
	}
	before := strings.Join(lines[:start], "")
	if before != "" && !strings.HasSuffix(before, "\n") {
		before += "\n"
	}
	return before + out + strings.Join(lines[end:], ""), true
}
