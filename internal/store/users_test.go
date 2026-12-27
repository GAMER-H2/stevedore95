package store

import (
	"os"
	"strings"
	"testing"
)

func TestLanguages(t *testing.T) {
	files, err := os.ReadDir("../../web/src/lang")
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"", "en-GB", "wingdings"}
	for _, f := range files {
		ids = append(ids, strings.TrimSuffix(f.Name(), ".json"))
	}
	for _, id := range ids {
		p := DefaultPrefs
		p.Language = id
		if err := p.Check(); err != nil {
			t.Errorf("%q: %v", id, err)
		}
	}
	if len(ids) != len(languages) {
		t.Errorf("%d languages have texts, %d can be chosen", len(ids), len(languages))
	}
	p := DefaultPrefs
	p.Language = "xx"
	if p.Check() == nil {
		t.Error("an unknown language is accepted")
	}
}
