package docker

import (
	"os"
	"regexp"
	"strings"
)

// vars are the values that a compose file can use, from the .env file next to it.
type vars map[string]string

func (v vars) get(name string) (string, bool) {
	if s, ok := os.LookupEnv(name); ok { // docker compose does so too
		return s, true
	}
	s, ok := v[name]
	return s, ok
}

// line is one value in a .env file, from start to end in its text.
type line struct {
	key, value string
	start, end int
}

var envKey = regexp.MustCompile(`^[ \t]*(?:export[ \t]+)?([A-Za-z_][A-Za-z0-9_.-]*)[ \t]*[=:]`)

// dotenv reads a .env file by the rules of docker compose.
func dotenv(text string) (vars, []line) {
	v, lines := vars{}, []line{}
	for at := 0; at < len(text); {
		end := len(text)
		if i := strings.IndexByte(text[at:], '\n'); i >= 0 {
			end = at + i
		}
		m := envKey.FindStringSubmatch(text[at:end])
		if m == nil {
			at = end + 1
			continue
		}
		from := at + len(m[0])
		for from < end && (text[from] == ' ' || text[from] == '\t') {
			from++
		}
		value := ""
		if from < end && (text[from] == '\'' || text[from] == '"') {
			quote, i := text[from], from+1
			var b strings.Builder
			for ; i < len(text) && text[i] != quote; i++ { // it can go on for several lines
				if text[i] == '\\' && i+1 < len(text) && (quote == '"' || text[i+1] == '\'') {
					i++
					switch c := text[i]; {
					case quote == '\'':
						b.WriteByte(c)
					case c == 'n':
						b.WriteByte('\n')
					case c == 'r':
						b.WriteByte('\r')
					case c == 't':
						b.WriteByte('\t')
					case c == '$':
						b.WriteString("$$")
					default:
						b.WriteByte(c)
					}
					continue
				}
				b.WriteByte(text[i])
			}
			if value = b.String(); quote == '"' {
				value = v.expand(value)
			}
			end = len(text)
			if i < len(text) {
				if n := strings.IndexByte(text[i:], '\n'); n >= 0 {
					end = i + n
				}
			}
		} else {
			value = text[from:end]
			if i := strings.Index(value, " #"); i >= 0 {
				value = value[:i]
			}
			value = v.expand(strings.TrimSpace(value))
		}
		v[m[1]] = value
		lines = append(lines, line{m[1], value, at, end})
		at = end + 1
	}
	return v, lines
}

// setDotenv changes one value in a .env file, or adds it.
func setDotenv(text, key, value string) string {
	quoted := "'" + value + "'"
	if strings.ContainsAny(value, "'\\\n\r") {
		quoted = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "\n", `\n`, "\r", `\r`).Replace(value) + `"`
	}
	_, lines := dotenv(text)
	for i := len(lines) - 1; i >= 0; i-- {
		if l := lines[i]; l.key == key { // the last one counts
			return text[:l.start] + key + "=" + quoted + text[l.end:]
		}
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + key + "=" + quoted + "\n"
}

func nameEnd(s string) int {
	for i, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return i
		}
	}
	return len(s)
}

// closing is where the brace ends that s begins with, or -1.
func closing(s string) int {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// expand puts values in place of ${NAME}, as docker compose does.
func (v vars) expand(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '$' {
			b.WriteByte(s[i])
			i++
			continue
		}
		rest := s[i+1:]
		if strings.HasPrefix(rest, "$") {
			b.WriteByte('$')
			i += 2
			continue
		}
		if n := nameEnd(rest); n > 0 {
			value, _ := v.get(rest[:n])
			b.WriteString(value)
			i += 1 + n
			continue
		}
		end := -1
		if strings.HasPrefix(rest, "{") {
			end = closing(rest)
		}
		if end < 0 {
			b.WriteByte('$')
			i++
			continue
		}
		inside := rest[1:end]
		n := nameEnd(inside)
		value, set := v.get(inside[:n])
		op, other := inside[n:], ""
		full := set
		if strings.HasPrefix(op, ":") {
			op, full = op[1:], value != ""
		}
		if op != "" {
			op, other = op[:1], op[1:]
		}
		switch {
		case op == "+" && full, op == "-" && !full:
			value = v.expand(other)
		case op == "+":
			value = ""
		}
		b.WriteString(value)
		i += 2 + end
	}
	return b.String()
}

// parts cuts s at each sep that isn't inside ${}.
func parts(s string, sep byte) []string {
	out, from, depth := []string{}, 0, 0
	for i := range len(s) {
		switch {
		case s[i] == '{' && i > 0 && s[i-1] == '$':
			depth++
		case s[i] == '}' && depth > 0:
			depth--
		case s[i] == sep && depth == 0:
			out, from = append(out, s[from:i]), i+1
		}
	}
	return append(out, s[from:])
}
