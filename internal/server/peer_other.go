//go:build !linux

package server

import (
	"net"
	"os"
)

// Only the demo runs on other systems.
// Peer is the account on the other end of a socket.
func Peer(*net.UnixConn) (int, error) { return os.Geteuid(), nil }
