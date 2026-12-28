// Command texts lists every text the server can show, for the translations:
// go run ./dev/texts. Values are numbered, as in "there is no folder {0}".
//
// It finds string literals that read like a sentence, joined with + or in a
// format. texts.txt corrects what it gets wrong.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	catalogfiles "github.com/GAMER-H2/stevedore95/catalog"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
)

func main() {
	list, err := Texts(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(false)
	out.SetIndent("", " ")
	out.Encode(list)
}

var (
	verb   = regexp.MustCompile(`%[-+#0 ]*[0-9.*]*[a-zA-Z]`)
	spoken = regexp.MustCompile(`[a-z]{2,}[,:;]? [a-z{(]|[A-Z][a-z]+ [a-zA-Z{]|\{\d\} [a-z]`)
	code   = regexp.MustCompile("^\\s*[-/<#\\[]|[<>|$=`]|^(apt|dnf|zypper|pacman|nix|nixos-rebuild|sudo|docker|systemctl)\\b|\\n")
)

// pattern turns an expression into a text with numbered values.
func pattern(e ast.Expr, n *int) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			s, err := strconv.Unquote(e.Value)
			return s, err == nil
		}
	case *ast.ParenExpr:
		return pattern(e.X, n)
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			a, x := pattern(e.X, n)
			b, y := pattern(e.Y, n)
			return a + b, x || y
		}
	}
	*n++
	return "{" + strconv.Itoa(*n-1) + "}", false
}

func isFormat(name string) bool { return name == "Errorf" || name == "Sprintf" || name == "Fprintf" }

// Texts reads the source below root, and the catalogue.
func Texts(root string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "dev/texts/texts.txt"))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{"": true}
	var out []string
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, l := range strings.Split(string(raw), "\n") {
		if s, ok := strings.CutPrefix(l, "- "); ok {
			seen[s] = true
		} else if s, ok := strings.CutPrefix(l, "+ "); ok {
			add(s)
		}
	}
	err = filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || slices.Contains(strings.Split(path, "/"), "fakehost") || slices.Contains(strings.Split(path, "/"), "cli") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.Field:
				n.Tag = nil // `json:"name"`
			case *ast.CallExpr:
				f, _ := n.Fun.(*ast.SelectorExpr)
				if f == nil {
					return true
				}
				if x, ok := f.X.(*ast.Ident); ok && (x.Name == "log" || x.Name == "regexp") {
					return false
				}
				if isFormat(f.Sel.Name) {
					for i, a := range n.Args {
						if lit, ok := a.(*ast.BasicLit); ok && lit.Kind == token.STRING && i < 2 {
							s, _ := strconv.Unquote(lit.Value)
							k := -1
							s = verb.ReplaceAllStringFunc(strings.ReplaceAll(s, "%%", "\x00"), func(v string) string {
								k++
								if strings.HasSuffix(v, "q") {
									return `"{` + strconv.Itoa(k) + `}"`
								}
								return "{" + strconv.Itoa(k) + "}"
							})
							if s = strings.ReplaceAll(s, "\x00", "%"); spoken.MatchString(s) && !code.MatchString(s) {
								add(s)
							}
						}
					}
					return true
				}
			case ast.Expr:
				k := 0
				if s, ok := pattern(n, &k); ok {
					if spoken.MatchString(s) && !code.MatchString(s) && !verb.MatchString(s) {
						add(s)
					}
					return false
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	apps, err := catalog.Load(catalogfiles.Files)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		for _, s := range append([]string{a.Category, a.Tagline, a.Description, a.Notes}, labels(a)...) {
			add(s)
		}
	}
	return out, nil
}

func labels(a catalog.App) (out []string) {
	for _, in := range a.Inputs {
		out = append(out, in.Label, in.Help)
	}
	return out
}
