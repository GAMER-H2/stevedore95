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
)

func (s *Server) fileOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Path, Name, Dest string
		Paths            []string
		Keep             bool // mkdir: the folder may exist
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
	case "copy":
		err = errors.Join(allowAll(who(r), in.Paths, read), allow(who(r), in.Dest, write))
	case "move":
		err = errors.Join(allowAll(who(r), in.Paths, remove), allow(who(r), in.Dest, write))
	}
	if err != nil {
		return nil, errNoAccess
	}
	switch op {
	case "mkdir":
		return nil, s.Files.Mkdir(in.Path, in.Name, in.Keep)
	case "rename":
		return nil, s.Files.Rename(in.Path, in.Name)
	case "delete":
		return s.Jobs.Start("Deleting "+count, "files", func(_ context.Context, w io.Writer) error { return s.Files.Delete(w, in.Paths) })
	case "copy", "move":
		verb := map[string]string{"copy": "Copying ", "move": "Moving "}[op]
		return s.Jobs.Start(verb+count, "files", func(ctx context.Context, w io.Writer) error {
			return s.Files.Transfer(ctx, w, in.Paths, in.Dest, op == "move")
		})
	}
	return nil, bad("unknown operation")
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
				if err := s.Files.Zip(w, path); err != nil {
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
