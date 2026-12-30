package sftp

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/pkg/sftp"
)

// session is what one user sees. Paths are those of the server. Shortcuts look like links of the filesystem, without
// the ending of their files.
type session struct {
	*Service
	user string
}

const ending = files.ShortcutEnding

// leads says where a shortcut to a file or folder goes.
func leads(path string) string {
	if !strings.HasSuffix(path, ending) {
		return ""
	}
	if to := files.ReadShortcut(path); filepath.IsAbs(to) {
		return to
	}
	return ""
}

// find turns the path that a computer knows into the real one, through shortcuts. With last, what it ends in is
// followed too; otherwise that is the shortcut itself.
func (s *session) find(path string, last bool) string {
	hops := 0
	var walk func(path string, last bool) string
	walk = func(path string, last bool) string {
		at, parts := "/", strings.Split(strings.Trim(path, "/"), "/")
		for i, name := range parts {
			if name == "" {
				continue
			}
			at = filepath.Join(at, name)
			if _, err := os.Lstat(at); err != nil && leads(at+ending) != "" {
				at += ending
			}
			if i == len(parts)-1 && !last {
				break
			}
			if to := leads(at); to != "" && hops < 16 {
				hops++
				at = walk(to, true)
			}
		}
		return at
	}
	return walk(filepath.Clean("/"+path), last)
}

func (s *session) allow(path string, how How) error {
	if files.InBin(path) {
		return os.ErrNotExist
	}
	if s.Allow(s.user, path, how) != nil {
		return os.ErrPermission
	}
	return nil
}

// way reports whether a folder is above one that a user was given. Its other contents aren't shown.
func (s *session) way(path string) bool {
	list, _ := s.Roots(s.user)
	for _, r := range list {
		if disks.Under(r, path) {
			return true
		}
	}
	return false
}

// info is a shortcut that looks like a link.
type info struct {
	os.FileInfo
	name string
	link bool
}

func (i info) Name() string { return i.name }
func (i info) Mode() fs.FileMode {
	if i.link {
		return fs.ModeSymlink | 0o777
	}
	return i.FileInfo.Mode()
}

type list []os.FileInfo

func (l list) ListAt(out []os.FileInfo, at int64) (int, error) {
	if at >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(out, l[at:])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}

func (s *session) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	path := s.find(r.Filepath, true)
	err := s.allow(path, Read)
	if err != nil && !s.way(path) {
		return nil, err
	}
	if r.Method == "Stat" {
		st, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		return list{info{st, filepath.Base(r.Filepath), false}}, nil
	}
	all, rerr := os.ReadDir(path)
	if rerr != nil {
		return nil, rerr
	}
	names := map[string]bool{}
	for _, e := range all {
		names[e.Name()] = true
	}
	out := list{}
	for _, e := range all {
		name, full := e.Name(), filepath.Join(path, e.Name())
		if name == files.Bin || err != nil && !s.way(full) {
			continue
		}
		st, serr := e.Info()
		if serr != nil {
			continue
		}
		link := e.Type().IsRegular() && leads(full) != ""
		if short := strings.TrimSuffix(name, ending); link && short != "" && !names[short] {
			name = short
		}
		out = append(out, info{st, name, link})
	}
	return out, nil
}

func (s *session) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	path := s.find(r.Filepath, false)
	// The rights are those for what it is in: a link may lead to somewhere else.
	if err := s.allow(filepath.Dir(path), Read); err != nil && s.allow(path, Read) != nil && !s.way(path) {
		return nil, err
	}
	if files.InBin(path) {
		return nil, os.ErrNotExist
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	return list{info{st, filepath.Base(r.Filepath), leads(path) != ""}}, nil
}

func (s *session) Readlink(path string) (string, error) {
	path = s.find(path, false)
	if err := s.allow(filepath.Dir(path), Read); err != nil {
		return "", err
	}
	if to := leads(path); to != "" {
		return to, nil
	}
	return os.Readlink(path)
}

func (s *session) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	return s.open(s.find(r.Filepath, true), os.O_RDONLY, Read)
}

func (s *session) Filewrite(r *sftp.Request) (io.WriterAt, error) { return s.OpenFile(r) }

func (s *session) OpenFile(r *sftp.Request) (sftp.WriterAtReaderAt, error) {
	f, how := r.Pflags(), os.O_RDWR
	for flag, on := range map[int]bool{os.O_CREATE: f.Creat, os.O_TRUNC: f.Trunc, os.O_EXCL: f.Excl} {
		if on {
			how |= flag
		}
	}
	return s.open(s.find(r.Filepath, true), how, Write)
}

func (s *session) open(path string, flags int, how How) (*os.File, error) {
	if err := s.allow(path, how); err != nil {
		return nil, err
	}
	st, err := os.Stat(path)
	if err == nil && !st.Mode().IsRegular() {
		return nil, os.ErrInvalid // a device or pipe could wait for ever
	}
	f, oerr := os.OpenFile(path, flags|syscall.O_NONBLOCK, 0o664)
	if oerr == nil && err != nil {
		f.Chmod(0o664)
		files.Adopt(path)
	}
	return f, oerr
}

func (s *session) Filecmd(r *sftp.Request) error {
	path := s.find(r.Filepath, false)
	switch r.Method {
	case "Setstat":
		return s.set(s.find(r.Filepath, true), r)
	case "Remove", "Rmdir":
		if err := s.gone(path); err != nil {
			return err
		}
		if r.Method == "Rmdir" {
			return syscall.Rmdir(path)
		}
		return syscall.Unlink(path)
	case "Mkdir":
		if err := s.allow(path, Write); err != nil {
			return err
		}
		if err := os.Mkdir(path, 0o775); err != nil {
			return err
		}
		files.Adopt(path)
		return nil
	case "Rename":
		return s.rename(path, r, false)
	case "Symlink":
		at := s.find(r.Target, false)
		to := r.Filepath
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(at), to)
		}
		if err := s.allow(at, Write); err != nil {
			return err
		}
		if _, err := os.Lstat(at); err == nil {
			return os.ErrExist
		}
		if to = s.find(to, true); s.allow(to, Read) != nil {
			return os.ErrPermission
		}
		return s.Files.Link(filepath.Dir(at), []files.Shortcut{{To: to, Name: filepath.Base(at), Mac: s.Mac(s.user, to)}})
	}
	return sftp.ErrSSHFxOpUnsupported
}

// gone checks that something may be deleted or moved away.
func (s *session) gone(path string) error {
	if err := s.allow(path, Remove); err != nil {
		return err
	}
	if s.Files.Removable(path) != nil {
		return os.ErrPermission
	}
	return nil
}

func (s *session) PosixRename(r *sftp.Request) error {
	return s.rename(s.find(r.Filepath, false), r, true)
}

func (s *session) rename(from string, r *sftp.Request, over bool) error {
	to := filepath.Join(s.find(filepath.Dir(r.Target), true), filepath.Base(r.Target))
	if leads(from) != "" && !strings.HasSuffix(to, ending) {
		to += ending
	}
	if err := s.gone(from); err != nil {
		return err
	}
	if err := s.allow(filepath.Dir(to), Write); err != nil {
		return err
	}
	if st, err := os.Lstat(to); err == nil {
		if !over || !st.Mode().IsRegular() || s.gone(to) != nil {
			return os.ErrExist
		}
	}
	return syscall.Rename(from, to)
}

// set changes the size, dates and rights of a file. The owner stays that of the folder.
func (s *session) set(path string, r *sftp.Request) error {
	if err := s.allow(path, Write); err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	has, to := r.AttrFlags(), r.Attributes()
	if has.Size && st.Mode().IsRegular() {
		err = os.Truncate(path, int64(to.Size))
	}
	if has.Permissions && err == nil {
		err = os.Chmod(path, to.FileMode().Perm())
	}
	if has.Acmodtime && err == nil {
		err = os.Chtimes(path, to.AccessTime(), to.ModTime())
	}
	return err
}

func (s *session) StatVFS(r *sftp.Request) (*sftp.StatVFS, error) {
	path := s.find(r.Filepath, true)
	if err := s.allow(path, Read); err != nil && !s.way(path) {
		return nil, err
	}
	var v syscall.Statfs_t
	if err := syscall.Statfs(path, &v); err != nil {
		return nil, err
	}
	return &sftp.StatVFS{Bsize: uint64(v.Bsize), Frsize: uint64(v.Bsize), Blocks: v.Blocks, Bfree: v.Bfree, Bavail: uint64(v.Bavail), Files: v.Files, Ffree: uint64(v.Ffree), Favail: uint64(v.Ffree), Namemax: 255}, nil
}
