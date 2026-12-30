package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestStatic(t *testing.T) {
	gz := func(s string) *fstest.MapFile {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		io.WriteString(w, s)
		w.Close()
		return &fstest.MapFile{Data: b.Bytes()}
	}
	h := (&Server{Assets: fstest.MapFS{"index.html.gz": gz("<p>desktop"), "assets/a.js.gz": gz("run()"), "assets/w.mjs.gz": gz("run()"), "assets/f.ttf.gz": gz("font"), "assets/x.woff2": {Data: []byte("woff")}}}).static()
	for _, x := range []struct{ path, accept, kind, body string }{
		{"/", "gzip, deflate", "text/html; charset=utf-8", "<p>desktop"}, {"/", "", "text/html; charset=utf-8", "<p>desktop"},
		{"/assets/a.js", "gzip", "text/javascript; charset=utf-8", "run()"}, {"/assets/a.js", "br", "text/javascript; charset=utf-8", "run()"},
		{"/assets/w.mjs", "gzip", "text/javascript; charset=utf-8", "run()"}, {"/assets/f.ttf", "gzip", "", "font"}, {"/assets/x.woff2", "gzip", "", "woff"},
		{"/assets/../index.html", "gzip", "", "<p>desktop"}, {"/assets/none.js", "gzip", "", ""}, {"/../../etc/passwd", "gzip", "", ""},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = x.path
		r.Header.Set("Accept-Encoding", x.accept)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		got := w.Body.Bytes()
		if w.Header().Get("Content-Encoding") == "gzip" {
			z, err := gzip.NewReader(bytes.NewReader(got))
			if err != nil || x.accept == "" {
				t.Fatal(x, err)
			}
			got, _ = io.ReadAll(z)
		}
		if x.body == "" {
			if w.Code != http.StatusNotFound || w.Header().Get("Cache-Control") != "" {
				t.Error(x, w.Code, w.Header())
			}
		} else if w.Code != 200 || string(got) != x.body || x.kind != "" && w.Header().Get("Content-Type") != x.kind {
			t.Errorf("%v: %d %q %v", x, w.Code, got, w.Header())
		}
	}
}
