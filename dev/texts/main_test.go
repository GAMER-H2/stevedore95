package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every text the server says must exist in every language; "npm run lang" in web helps with that.
func TestTranslated(t *testing.T) {
	texts, err := Texts("../..")
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("../../web/src/lang/*.json")
	if len(files) < 2 || len(texts) < 100 {
		t.Fatal("nothing to check")
	}
	value := regexp.MustCompile(`\\\{\d\\\}`)
	for _, f := range files {
		if strings.HasSuffix(f, "en-US.json") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var lang struct{ UI, Server map[string]string }
		if err := json.Unmarshal(raw, &lang); err != nil {
			t.Fatal(err)
		}
		known := map[string]bool{}
		var patterns []*regexp.Regexp
		for _, part := range []map[string]string{lang.UI, lang.Server} {
			for k := range part {
				known[strings.ToLower(k)] = true
			}
		}
		for k := range lang.Server {
			if strings.Contains(k, "{0}") {
				patterns = append(patterns, regexp.MustCompile(`(?is)^`+value.ReplaceAllString(regexp.QuoteMeta(k), `.*?`)+`$`))
			}
		}
	next:
		for _, s := range texts {
			if known[strings.ToLower(s)] {
				continue
			}
			for _, p := range patterns {
				if p.MatchString(s) {
					continue next
				}
			}
			t.Errorf("%s has no translation of %q", filepath.Base(f), s)
		}
	}
}
