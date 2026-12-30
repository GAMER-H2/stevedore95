package files

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Formats are the archives that can be made, with the program each needs.
var formats = map[string]string{"zip": "", "tar.gz": "", "tar.xz": toolXZ, "tar.zst": toolZstd, "7z": toolAll}

// FormatNeeds names the program that has to be installed before an archive can be made, or "".
func FormatNeeds(format string) (string, error) {
	name, ok := formats[format]
	if !ok {
		return "", errors.New("unknown kind of archive")
	}
	if name == "" {
		return "", nil
	}
	return missing(name), nil
}

// Compress puts files and folders into a new archive in dir. A name that is taken gets a number.
func (b *Browser) Compress(ctx context.Context, w io.Writer, paths []string, dir, name, format string) error {
	dir, err := Clean(dir)
	if err != nil {
		return err
	}
	if tool, err := FormatNeeds(format); err != nil {
		return err
	} else if tool != "" {
		return fmt.Errorf("this needs %s, which isn't installed", tool)
	}
	name = strings.TrimSuffix(name, "."+format) + "." + format
	if err := checkName(name); err != nil {
		return err
	}
	if len(paths) == 0 {
		return errors.New("nothing was chosen")
	}
	names := map[string]bool{}
	for i, p := range paths {
		if paths[i], err = Clean(p); err != nil {
			return err
		}
		if n := filepath.Base(paths[i]); n == "/" || names[n] {
			return fmt.Errorf("%s can't be put into an archive with the others", p)
		} else {
			names[n] = true
		}
	}
	f, err := os.CreateTemp(dir, ".compress-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	out := bufio.NewWriterSize(f, 1<<20)
	if err := pack(ctx, w, out, paths, format, f.Name()); err != nil {
		f.Close()
		return err
	}
	if err := errors.Join(out.Flush(), f.Chmod(0o664), f.Close()); err != nil {
		return err
	}
	adopt(f.Name())
	return os.Rename(f.Name(), free(filepath.Join(dir, name)))
}

func pack(ctx context.Context, log io.Writer, out io.Writer, paths []string, format, self string) error {
	if format == "zip" {
		return packZip(ctx, log, out, paths, self, true)
	}
	if format == "tar.gz" {
		z := gzip.NewWriter(out)
		return errors.Join(packTar(ctx, log, z, paths, self), z.Close())
	}
	name, args := formats[format], []string{"-c", "-T0"}
	if format == "7z" {
		args = []string{"-c", "-f", "-", "--format=7zip", "@-"}
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := tool(ctx, name, args...)
	cmd.Env = append(cmd.Env, "TMPDIR="+filepath.Dir(self)) // /tmp can be small
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &said
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err = errors.Join(packTar(ctx, log, in, paths, self), in.Close()); err != nil {
		stop()
	}
	return complain(cmd.Wait(), err, said.String())
}

// each walks through files and folders, with their names in the archive. Links are not followed, and self is the
// archive itself.
func each(ctx context.Context, log io.Writer, paths []string, self string, see func(path, name string, info fs.FileInfo) error) error {
	for _, top := range paths {
		root := filepath.Dir(top)
		err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if p != top && errors.Is(err, fs.ErrNotExist) {
					return nil // deleted meanwhile
				}
				return err
			}
			if ctx.Err() != nil {
				return errors.New("stopped")
			}
			if d.IsDir() && d.Name() == Bin {
				return filepath.SkipDir
			}
			info, err := d.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if p == self || !d.IsDir() && !info.Mode().IsRegular() && info.Mode()&fs.ModeSymlink == 0 {
				return nil // also sockets and devices
			}
			name, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			fmt.Fprintln(log, name)
			return see(p, name, info)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func packTar(ctx context.Context, log io.Writer, out io.Writer, paths []string, self string) error {
	t := tar.NewWriter(out)
	err := each(ctx, log, paths, self, func(p, name string, info fs.FileInfo) error {
		to := ""
		if info.Mode()&fs.ModeSymlink != 0 {
			var err error
			if to, err = os.Readlink(p); err != nil {
				return err
			}
		}
		h, err := tar.FileInfoHeader(info, to)
		if err != nil {
			return err
		}
		h.Name = name
		if info.IsDir() {
			h.Name += "/"
		}
		if !info.Mode().IsRegular() {
			return t.WriteHeader(h)
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := t.WriteHeader(h); err != nil {
			return err
		}
		if n, err := io.Copy(t, reader{ctx, io.LimitReader(f, h.Size)}); err != nil {
			return err
		} else if n < h.Size {
			return fmt.Errorf("%s became shorter while it was read; try again", name)
		}
		return nil
	})
	if err != nil {
		return err // without the end, so that it isn't taken for complete
	}
	return t.Close()
}

// packed are files that don't get smaller.
var packed = strings.Fields(".jpg .jpeg .png .gif .webp .avif .heic .mp4 .m4v .mkv .webm .mov .avi .mp3 .m4a .m4b .flac .ogg .opus .aac .zip .gz .tgz .bz2 .xz .zst .7z .rar .jar .docx .xlsx .pptx .epub .woff2")

func packZip(ctx context.Context, log io.Writer, out io.Writer, paths []string, self string, links bool) error {
	z := zip.NewWriter(out)
	err := each(ctx, log, paths, self, func(p, name string, info fs.FileInfo) error {
		link := info.Mode()&fs.ModeSymlink != 0
		if link && !links {
			return nil
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name = name
		if info.IsDir() {
			h.Name += "/"
			_, err := z.CreateHeader(h)
			return err
		}
		if !link && !slices.Contains(packed, strings.ToLower(filepath.Ext(name))) {
			h.Method = zip.Deflate
		}
		if link {
			to, err := os.Readlink(p)
			if err != nil {
				return err
			}
			x, err := z.CreateHeader(h)
			if err == nil {
				_, err = io.WriteString(x, to)
			}
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		x, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.Copy(x, reader{ctx, f})
		return err
	})
	if err != nil {
		return err
	}
	return z.Close()
}

// Zip streams a folder as a zip file for the computer of the user, where links wouldn't lead anywhere.
func (b *Browser) Zip(ctx context.Context, w io.Writer, dir string) error {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real // of a shortcut to a folder
	}
	return packZip(ctx, io.Discard, w, []string{dir}, "", false)
}
