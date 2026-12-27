//go:build !linux

package server

import (
	"net"
	"os"
)

// Only the demo runs on other systems.
func peer(*net.UnixConn) (int, error) { return os.Geteuid(), nil }
