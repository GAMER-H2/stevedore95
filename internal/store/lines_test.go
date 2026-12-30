package store

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLinesAfterAPowerCut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	long := strings.Repeat("x", 3<<20)
	for _, l := range []string{"one", long} {
		if err := Append(path, []byte(l)); err != nil {
			t.Fatal(err)
		}
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("hal")
	f.Close()
	read := func() (out []string) {
		if err := Lines(path, func(l []byte) { out = append(out, strings.TrimSuffix(string(l), "\n")) }); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got := read(); !slices.Equal(got, []string{"one", long, "hal"}) {
		t.Fatal(len(got))
	}
	Append(path, []byte("four"))
	if got := read(); !slices.Equal(got, []string{"one", long, "hal", "four"}) {
		t.Fatal(len(got))
	}
	if err := Lines(path+"-none", nil); err != nil {
		t.Fatal(err)
	}
}
