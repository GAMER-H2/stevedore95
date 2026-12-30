package files

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/GAMER-H2/stevedore95/internal/run"
)

// What the programs from the packages are for. All they do is turn an archive into tar or back.
const (
	toolXZ   = "xz"
	toolZstd = "zstd"
	toolAll  = "bsdtar" // 7z, rar and more
)

var errPassword = errors.New("this archive has a password; those can't be opened here")

// kind tells what a file is by how it starts, as names can be wrong.
func kind(f io.ReaderAt, name string) string {
	start := make([]byte, 512)
	n, _ := f.ReadAt(start, 0)
	start = start[:n]
	for _, x := range [][2]string{{"PK\x03\x04", "zip"}, {"PK\x05\x06", "zip"}, {"\x1f\x8b", "gz"}, {"BZh", "bz2"}, {"\xfd7zXZ\x00", toolXZ}, {"\x28\xb5\x2f\xfd", toolZstd}, {"7z\xbc\xaf\x27\x1c", toolAll}, {"Rar!\x1a\x07", toolAll}, {"MSCF", toolAll}, {"!<arch>\n", toolAll}, {"\xed\xab\xee\xdb", toolAll}} {
		if bytes.HasPrefix(start, []byte(x[0])) {
			return x[1]
		}
	}
	cd := make([]byte, 5)
	if f.ReadAt(cd, 32769); string(cd) == "CD001" {
		return toolAll
	}
	if isTar(start) || strings.EqualFold(filepath.Ext(name), ".tar") {
		return "tar"
	}
	return ""
}

func isTar(start []byte) bool { return len(start) >= 262 && string(start[257:262]) == "ustar" }

// Needs names the program that has to be installed before an archive can be opened, or "".
func Needs(file string) (string, error) {
	f, st, err := openRegular(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	switch k := kind(f, file); k {
	case "":
		return "", fmt.Errorf("%s isn't an archive, or one that can't be opened here", filepath.Base(file))
	case toolXZ, toolZstd, toolAll:
		return missing(k), nil
	case "zip":
		z, err := zip.NewReader(f, st.Size())
		if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
			return "", damaged(err)
		}
		for _, x := range z.File {
			if x.Flags&1 != 0 {
				return "", errPassword
			}
		}
		if strangeZip(z) {
			return missing(toolAll), nil
		}
	}
	return "", nil
}

func missing(tool string) string {
	if run.Has(tool) {
		return ""
	}
	return tool
}

// strangeZip reports whether something in it was compressed in a way that Go doesn't know.
func strangeZip(z *zip.Reader) bool {
	return slices.ContainsFunc(z.File, func(x *zip.File) bool { return x.Method != zip.Store && x.Method != zip.Deflate })
}

func damaged(err error) error {
	if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrChecksum) || errors.Is(err, tar.ErrHeader) || errors.Is(err, gzip.ErrHeader) || errors.Is(err, gzip.ErrChecksum) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("this archive is damaged or not complete: %w", err)
	}
	return err
}

// Extract unpacks an archive into dir. What it holds appears at once and only when all of it is there: the one file or
// folder in it, or a new folder with everything. Nothing is overwritten.
func (b *Browser) Extract(ctx context.Context, w io.Writer, file, dir string) error {
	dir, err := Clean(dir)
	if err != nil {
		return err
	}
	if tool, err := Needs(file); err != nil {
		return err
	} else if tool != "" {
		return fmt.Errorf("this needs %s, which isn't installed", tool)
	}
	f, st, err := openRegular(file)
	if err != nil {
		return err
	}
	defer f.Close()
	into, err := os.MkdirTemp(dir, ".extract-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(into)
	root, err := os.OpenRoot(into) // nothing in an archive can leave it
	if err != nil {
		return err
	}
	defer root.Close()
	u := &unpacker{ctx: ctx, log: w, root: root, uid: -1, gid: -1}
	if d, err := os.Stat(dir); err == nil && os.Geteuid() == 0 {
		if s, ok := d.Sys().(*syscall.Stat_t); ok {
			u.uid, u.gid = int(s.Uid), int(s.Gid)
		}
	}
	name := filepath.Base(file)
	stem := cmp.Or(strings.TrimSuffix(name, ending(name)), name)
	if err := u.unpack(f, st.Size(), name, into); err != nil {
		return damaged(err)
	}
	u.finish()
	des, err := os.ReadDir(into)
	if err != nil {
		return err
	}
	switch len(des) {
	case 0:
		return errors.New("this archive is empty")
	case 1:
		return os.Rename(filepath.Join(into, des[0].Name()), free(filepath.Join(dir, des[0].Name())))
	}
	os.Chmod(into, 0o775)
	if u.uid >= 0 {
		os.Chown(into, u.uid, u.gid)
	}
	return os.Rename(into, free(filepath.Join(dir, stem)))
}

type unpacker struct {
	ctx      context.Context
	log      io.Writer
	root     *os.Root
	uid, gid int // of what is made; -1 leaves it
	folders  []folderTime
}

type folderTime struct {
	name string
	time time.Time
}

func (u *unpacker) unpack(f *os.File, size int64, name, scratch string) error {
	k := kind(f, name)
	if k == "zip" {
		z, err := zip.NewReader(f, size)
		if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
			return err
		}
		if !strangeZip(z) {
			return u.zip(z, scratch)
		}
		k = toolAll
	}
	from := io.Reader(bufio.NewReaderSize(f, 1<<20))
	switch k {
	case "gz":
		z, err := gzip.NewReader(from)
		if err != nil {
			return err
		}
		from = z
	case "bz2":
		from = bzip2.NewReader(from)
	case toolXZ, toolZstd:
		return u.pipe(from, func(r io.Reader) error { return u.stream(r, name) }, k, "-dc")
	case toolAll:
		return u.pipe(f, u.tar, k, "-cf", "-", "--format=pax", "@-")
	}
	return u.stream(from, name)
}

// stream takes what was compressed: a tar archive, or a single file.
func (u *unpacker) stream(from io.Reader, name string) error {
	r := bufio.NewReaderSize(from, 1<<20)
	start, err := r.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	ext := strings.ToLower(ending(name))
	if isTar(start) || strings.HasPrefix(ext, ".tar") || slices.Contains([]string{".tgz", ".tbz", ".tbz2", ".txz", ".tzst"}, ext) {
		return u.tar(r)
	}
	name = cmp.Or(strings.TrimSuffix(name, filepath.Ext(name)), name)
	return u.file(name, r, 0o664, time.Time{})
}

// pipe runs a program that reads from and writes what each takes.
func (u *unpacker) pipe(from io.Reader, take func(io.Reader) error, name string, args ...string) error {
	ctx, stop := context.WithCancel(u.ctx)
	defer stop()
	cmd := tool(ctx, name, args...)
	var said bytes.Buffer
	cmd.Stdin, cmd.Stderr = from, &said
	if os.Geteuid() == 0 { // an archive from anywhere is nothing to read as root
		cmd.Dir, cmd.SysProcAttr = "/", &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	err = take(out)
	if err == nil {
		_, err = io.Copy(io.Discard, out) // tar ends before its padding does
	}
	if err != nil {
		stop()
	}
	return complain(cmd.Wait(), err, said.String())
}

func tool(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8") // for names outside ASCII
	return cmd
}

// complain finds out why a program and what goes with it failed.
func complain(ended, err error, said string) error {
	said = strings.TrimSpace(said)
	if low := strings.ToLower(said); strings.Contains(low, "encrypt") || strings.Contains(low, "passphrase") || strings.Contains(low, "password") {
		return errPassword
	}
	var exit *exec.ExitError
	if errors.As(ended, &exit) && exit.Exited() && said != "" {
		first, _, _ := strings.Cut(said, "\n")
		return errors.New(first)
	}
	return cmp.Or(err, ended)
}

func (u *unpacker) tar(from io.Reader) error {
	t := tar.NewReader(from)
	for some := false; ; some = true {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			if !some && errors.Is(err, tar.ErrHeader) {
				return errors.New("this isn't an archive")
			}
			return err
		}
		name := inside(h.Name)
		switch h.Typeflag {
		case tar.TypeDir:
			err = u.folder(name, h.FileInfo().Mode(), h.ModTime)
		case tar.TypeReg, tar.TypeGNUSparse:
			err = u.file(name, t, h.FileInfo().Mode(), h.ModTime)
		case tar.TypeSymlink:
			err = u.symlink(name, h.Linkname)
		case tar.TypeLink:
			err = u.same(name, inside(h.Linkname))
		default: // devices and such
			err = nil
		}
		if err != nil {
			return err
		}
	}
}

func (u *unpacker) zip(z *zip.Reader, scratch string) error {
	need := uint64(0)
	for _, x := range z.File {
		need += x.UncompressedSize64
	}
	var s syscall.Statfs_t
	if syscall.Statfs(scratch, &s) == nil && need > uint64(s.Bavail)*uint64(s.Bsize) {
		return errors.New("there isn't enough space on this disk")
	}
	for _, x := range z.File {
		name := x.Name
		if x.NonUTF8 && !utf8.ValidString(name) {
			name = fromDOS(name)
		}
		if !strings.Contains(name, "/") {
			name = strings.ReplaceAll(name, `\`, "/") // some programs for Windows
		}
		folder, mode := strings.HasSuffix(name, "/"), x.Mode()
		if x.CreatorVersion>>8 != 3 && x.CreatorVersion>>8 != 19 { // not made on Unix or a Mac
			mode = 0o664 | mode&fs.ModeDir
		}
		name = inside(name)
		if folder || mode.IsDir() {
			if err := u.folder(name, 0o775, x.Modified); err != nil {
				return err
			}
			continue
		}
		if mode&(fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket) != 0 {
			continue
		}
		r, err := x.Open()
		if err != nil {
			return err
		}
		if mode&fs.ModeSymlink != 0 {
			var to []byte
			if to, err = io.ReadAll(io.LimitReader(r, 4096)); err == nil {
				err = u.symlink(name, string(to))
			}
		} else {
			err = u.file(name, r, mode, x.Modified)
		}
		if err = errors.Join(err, r.Close()); err != nil {
			return err
		}
	}
	return nil
}

// inside makes a name from an archive one below the folder it goes to.
func inside(name string) string { return strings.TrimPrefix(path.Clean("/"+name), "/") }

// skip leaves out the folder itself, and what Macs put beside each file.
func (u *unpacker) skip(name string) bool {
	return name == "" || name == "__MACOSX" || strings.HasPrefix(name, "__MACOSX/")
}

// room makes the folder something goes into, and takes away what had its name: the last one in an archive counts.
func (u *unpacker) room(name string) error {
	if err := u.ctx.Err(); err != nil {
		return errors.New("stopped")
	}
	fmt.Fprintln(u.log, name)
	if dir := path.Dir(name); dir != "." {
		if _, err := u.root.Stat(dir); err != nil {
			if err := u.folder(dir, 0o775, time.Time{}); err != nil {
				return err
			}
		}
	}
	if st, err := u.root.Lstat(name); err == nil {
		if st.IsDir() {
			return fmt.Errorf("this archive has both a file and a folder called %s", name)
		}
		return u.root.Remove(name)
	}
	return nil
}

func (u *unpacker) own(name string) {
	if u.uid >= 0 {
		u.root.Lchown(name, u.uid, u.gid) // some disks have no owners
	}
}

func (u *unpacker) folder(name string, mode fs.FileMode, t time.Time) error {
	if u.skip(name) {
		return nil
	}
	if dir := path.Dir(name); dir != "." {
		if _, err := u.root.Stat(dir); err != nil {
			if err := u.folder(dir, 0o775, time.Time{}); err != nil {
				return err
			}
		}
	}
	if err := u.root.Mkdir(name, 0o775); err != nil {
		if st, serr := u.root.Lstat(name); serr == nil && st.Mode()&fs.ModeSymlink != 0 {
			if _, serr = u.root.Stat(name); serr != nil {
				return errors.New("this archive has something for a place outside of its folder")
			}
		}
		if st, serr := u.root.Stat(name); serr != nil || !st.IsDir() {
			return err
		}
	} else {
		u.own(name)
	}
	u.root.Chmod(name, mode.Perm()|0o700)
	if !t.IsZero() {
		u.folders = append(u.folders, folderTime{name, t})
	}
	return nil
}

func (u *unpacker) file(name string, from io.Reader, mode fs.FileMode, t time.Time) error {
	if u.skip(name) {
		return nil
	}
	if err := u.room(name); err != nil {
		return err
	}
	f, err := u.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, reader{u.ctx, from})
	f.Chmod(mode.Perm() | 0o600)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	u.own(name)
	if !t.IsZero() {
		u.root.Chtimes(name, t, t)
	}
	return nil
}

func (u *unpacker) symlink(name, to string) error {
	if u.skip(name) {
		return nil
	}
	if err := u.room(name); err != nil {
		return err
	}
	if err := u.root.Symlink(to, name); err != nil {
		fmt.Fprintf(u.log, "  left out, a link to %s: %v\n", to, err) // disks that can't have any
		return nil
	}
	u.own(name)
	return nil
}

// same makes a second name for a file, or a copy on disks where that isn't possible.
func (u *unpacker) same(name, as string) error {
	if u.skip(name) || name == as {
		return nil
	}
	if err := u.room(name); err != nil {
		return err
	}
	if u.root.Link(as, name) == nil {
		return nil
	}
	f, err := u.root.Open(as)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	return u.file(name, f, st.Mode(), st.ModTime())
}

// finish sets the times of folders, which putting something in them changes.
func (u *unpacker) finish() {
	for _, f := range slices.Backward(u.folders) {
		u.root.Chtimes(f.name, f.time, f.time)
	}
}

// reader stops when the job does.
type reader struct {
	ctx context.Context
	io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if r.ctx.Err() != nil {
		return 0, errors.New("stopped")
	}
	return r.Reader.Read(p)
}

// What bytes from 0x80 are in DOS, which zip files without a sign for the encoding have names in.
var dos = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■\u00a0")

func fromDOS(s string) string {
	var out strings.Builder
	for _, c := range []byte(s) {
		if c < 0x80 {
			out.WriteByte(c)
		} else {
			out.WriteRune(dos[c-0x80])
		}
	}
	return out.String()
}
