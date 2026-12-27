//go:build !linux

package viewer

import (
	"net"
	"os"
)

// Only the demo runs on other systems.
func peer(*net.UnixConn) (uid, pid int, err error) { return os.Geteuid(), 0, nil }
