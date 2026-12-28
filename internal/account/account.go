// Package account runs programs as one of the server's accounts.
package account

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Account is who a program runs as.
type Account struct {
	Name, Home string
	UID, GID   int
	groups     []uint32
	switching  bool // this process is root and has to change to it
}

// Find looks for an account, for running programs as it.
func Find(name string) (*Account, error) {
	if os.Geteuid() != 0 {
		u, err := user.Current()
		if err != nil {
			return nil, err
		}
		return &Account{Name: u.Username, Home: u.HomeDir, UID: os.Geteuid(), GID: os.Getegid()}, nil
	}
	if name == "" {
		name = "root"
	}
	u, err := user.Lookup(name)
	if err != nil {
		return nil, errors.New("there is no account called " + name)
	}
	a := &Account{Name: name, Home: u.HomeDir, switching: true}
	a.UID, _ = strconv.Atoi(u.Uid)
	a.GID, _ = strconv.Atoi(u.Gid)
	ids, _ := u.GroupIds()
	for _, id := range ids {
		if n, err := strconv.ParseUint(id, 10, 32); err == nil {
			a.groups = append(a.groups, uint32(n))
		}
	}
	return a, nil
}

// Command prepares a program that runs as this account, in a process group of its own.
func (a *Account) Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if a.switching {
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(a.UID), Gid: uint32(a.GID), Groups: a.groups}
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = a.Home
	path := "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/games:/run/wrappers/bin:/run/current-system/sw/bin" // the last two are for NixOS
	if !a.switching && os.Getenv("PATH") != "" {
		path = os.Getenv("PATH")
	}
	cmd.Env = []string{"HOME=" + a.Home, "USER=" + a.Name, "LOGNAME=" + a.Name, "SHELL=/bin/sh", "LANG=C.UTF-8", "PATH=" + filepath.Join(a.Home, ".local/bin") + ":" + path}
	return cmd
}

// Own hands a folder to the account.
func (a *Account) Own(dir string) error {
	if !a.switching {
		return nil
	}
	return filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(p, a.UID, a.GID)
	})
}
