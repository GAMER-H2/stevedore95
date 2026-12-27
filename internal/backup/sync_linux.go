package backup

import (
	"os"

	"golang.org/x/sys/unix"
)

// syncfs waits until everything on the disk of a folder is written.
func syncfs(d *os.File) error { return unix.Syncfs(int(d.Fd())) }
