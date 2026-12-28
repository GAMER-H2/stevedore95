// Command stevedore95 is both the service and the command line tool that talks to it.
package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/creack/pty"

	"github.com/GAMER-H2/stevedore95/internal/agents"
	"github.com/GAMER-H2/stevedore95/internal/cli"
	"github.com/GAMER-H2/stevedore95/internal/server"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/packaging"
)

var version = "dev"

const (
	dataDir       = "/var/lib/stevedore95"
	optDir        = "/opt/stevedore95"
	controlSocket = "/run/stevedore95.sock"
)

func main() {
	args := os.Args[1:]
	if filepath.Base(os.Args[0]) == "sudo" {
		os.Exit(agents.Sudo(args))
	}
	if len(args) > 0 && args[0] == "agent-relay" {
		os.Exit(agents.Relay(args[1:]))
	}
	// Without anything, a person gets the help and systemd gets the service.
	if _, _, err := pty.Getsize(os.Stdout); len(args) == 0 && err == nil {
		args = []string{"help"}
	}
	if len(args) > 0 && (cli.Known(args[0]) || args[0] == "--help" || !strings.HasPrefix(args[0], "-")) {
		os.Exit(tool().Main(args))
	}
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, "stevedore95:", err)
		os.Exit(1)
	}
}

// tool is the command line. Passwords and sounds also work while the service is stopped.
func tool() *cli.Tool {
	return &cli.Tool{
		Socket: cmp.Or(os.Getenv("STEVEDORE95_SOCKET"), controlSocket), Version: version, Data: dataDir, Guide: packaging.Guide(version),
		Out: os.Stdout, Err: os.Stderr, In: os.Stdin,
		Password: func(name, password string) (string, error) {
			st, err := store.Open(dataDir, store.Settings{})
			if err != nil {
				return "", err
			}
			return server.ResetPassword(st, name, password)
		},
		Sounds: func(from string) ([]string, error) {
			st, err := store.Open(dataDir, store.Settings{})
			if err != nil {
				return nil, err
			}
			return server.AddSounds(st, filepath.Join(dataDir, "sounds"), from)
		},
	}
}
