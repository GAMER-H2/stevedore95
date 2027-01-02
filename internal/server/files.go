package server

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// listing is a folder as u may see it: what a shortcut leads to elsewhere is as good as gone.
func (s *Server) listing(u *store.User, path string) (files.Listing, error) {
	l, err := s.Files.List(path)
	for i := range l.Entries {
		if e := &l.Entries[i]; e.Link != "" && e.Via != "web" && allow(u, e.Link, read) != nil {
			e.Gone, e.Dir, e.Text = true, false, false
			if e.Via != "" {
				e.Via = "file"
			} else {
				e.Size = 0
			}
		}
	}
	return l, err
}

func (s *Server) fileOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Path, Name, Dest, Format string
		Paths                    []string
		Shortcuts                []files.Shortcut
		Keep                     bool // mkdir: the folder may exist
	}](r)
	if err != nil {
		return nil, err
	}
	count := strconv.Itoa(len(in.Paths)) + " item(s)"
	op := r.PathValue("op")
	switch op {
	case "mkdir":
		err = allow(who(r), in.Path, write)
	case "rename":
		err = allow(who(r), in.Path, remove)
	case "delete":
		err = allowAll(who(r), in.Paths, remove)
	case "extract":
		err = errors.Join(allow(who(r), in.Path, read), allow(who(r), in.Dest, write))
	case "shortcut":
		err = allow(who(r), in.Dest, write)
		for i, x := range in.Shortcuts {
			if !files.WebAddress(x.To) {
				err = errors.Join(err, allow(who(r), x.To, read))
				in.Shortcuts[i].Mac = s.onMac(who(r), x.To)
			}
		}
	case "copy", "compress":
		err = errors.Join(allowAll(who(r), in.Paths, read), allow(who(r), in.Dest, write))
	case "move":
		err = errors.Join(allowAll(who(r), in.Paths, remove), allow(who(r), in.Dest, write))
	}
	if err != nil {
		return nil, errNoAccess
	}
	// The same thing twice at once is a mistake, but other files don't have to wait.
	key := strings.Join(append([]string{"files", op, in.Path, in.Dest}, in.Paths...), "\n")
	switch op {
	case "shortcut":
		return nil, s.Files.Link(in.Dest, in.Shortcuts)
	case "extract", "compress":
		var tool string
		if op == "extract" {
			tool, err = files.Needs(in.Path)
		} else {
			tool, err = files.FormatNeeds(in.Format)
		}
		if err != nil || tool != "" {
			return map[string]string{"needs": tool}, err
		}
		if op == "extract" {
			return s.Jobs.StartLong("Extracting "+filepath.Base(in.Path), key, func(ctx context.Context, w io.Writer) error {
				return s.Files.Extract(ctx, w, in.Path, in.Dest)
			})
		}
		return s.Jobs.StartLong("Compressing "+count, key, func(ctx context.Context, w io.Writer) error {
			return s.Files.Compress(ctx, w, in.Paths, in.Dest, in.Name, in.Format)
		})
	case "mkdir":
		return nil, s.Files.Mkdir(in.Path, in.Name, in.Keep)
	case "rename":
		err := s.Files.Rename(in.Path, in.Name)
		if err == nil {
			s.Docs.Moved(in.Path, filepath.Join(filepath.Dir(in.Path), in.Name))
		}
		return nil, err
	case "delete":
		return s.Jobs.Start("Deleting "+count, key, func(_ context.Context, w io.Writer) error { return s.Files.Delete(w, in.Paths) })
	case "copy", "move":
		verb := map[string]string{"copy": "Copying ", "move": "Moving "}[op]
		return s.Jobs.Start(verb+count, key, func(ctx context.Context, w io.Writer) error {
			err := s.Files.Transfer(ctx, w, in.Paths, in.Dest, op == "move")
			for _, p := range in.Paths {
				s.moved(p, filepath.Join(in.Dest, filepath.Base(p)))
			}
			return err
		})
	}
	return nil, bad("unknown operation")
}

// moved lets open texts follow their files, if those are really somewhere else now.
func (s *Server) moved(from, to string) {
	a, err1 := files.Clean(from)
	b, err2 := files.Clean(to)
	if err1 != nil || err2 != nil {
		return
	}
	if _, err := os.Lstat(a); !errors.Is(err, os.ErrNotExist) {
		return
	}
	if _, err := os.Lstat(b); err == nil {
		s.Docs.Moved(from, to)
	}
}

func attachment(name string) string {
	// RFC 5987 encoding covers every character a file name can contain.
	var b strings.Builder
	for _, c := range []byte(name) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)+256, 16)[1:]))
		}
	}
	return "attachment; filename*=UTF-8''" + b.String()
}

// download always sends an attachment: showing a server file as a page here
// would let it run scripts with the user's session.
func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	u := s.auth.redeem(r.FormValue("ticket"))
	if u == nil {
		http.Error(w, "This download link has expired.", http.StatusForbidden)
		return
	}
	path, err := files.Clean(r.FormValue("path"))
	if err == nil {
		err = allow(u, path, read)
	}
	if err == nil {
		var st os.FileInfo
		if st, err = os.Stat(path); err == nil {
			switch {
			case st.IsDir():
				w.Header().Set("Content-Type", "application/zip")
				w.Header().Set("Content-Disposition", attachment(filepath.Base(path)+".zip"))
				if err := s.Files.Zip(r.Context(), w, path); err != nil {
					log.Printf("zip %s: %v", path, err)
					panic(http.ErrAbortHandler) // make the browser report a failed download
				}
				return
			case st.Mode().IsRegular():
				var f *os.File
				if f, err = os.Open(path); err == nil {
					defer f.Close()
					w.Header().Set("Content-Type", "application/octet-stream")
					w.Header().Set("Content-Disposition", attachment(filepath.Base(path)))
					http.ServeContent(w, r, "", st.ModTime(), f)
					return
				}
			default:
				err = errors.New("this isn't a regular file")
			}
		}
	}
	http.Error(w, err.Error(), http.StatusUnprocessableEntity)
}
