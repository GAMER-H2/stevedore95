package viewer

import (
	"net"

	"golang.org/x/sys/unix"
)

// peer tells which account and process are behind a connection.
func peer(c *net.UnixConn) (uid, pid int, err error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return -1, 0, err
	}
	var cred *unix.Ucred
	var failed error
	if err := raw.Control(func(fd uintptr) { cred, failed = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) }); err != nil {
		return -1, 0, err
	}
	if failed != nil {
		return -1, 0, failed
	}
	return int(cred.Uid), int(cred.Pid), nil
}
