// Package run is the single place Stevedore95 starts other programs.
package run

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Runner executes a program. Tests swap it for a recorder.
type Runner interface {
	// Output returns stdout. A failure includes stderr in the error.
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
	// Stream sends stdout and stderr to w as the program runs.
	Stream(ctx context.Context, w io.Writer, stdin string, name string, args ...string) error
}

type Exec struct{}

func command(ctx context.Context, name string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	// LC_ALL keeps tool output parseable whatever the server's language is.
	locale := "C"
	if name == "nmcli" { // it prints a ? for each letter outside ASCII otherwise, also in the names of Wi-Fi networks
		locale = "C.UTF-8"
	}
	cmd.Env = append(os.Environ(), "LC_ALL="+locale, "NO_COLOR=1", "DEBIAN_FRONTEND=noninteractive", "ZYPP_LOCK_TIMEOUT=600") // the last ones are for apt and zypper
	return cmd
}

func (Exec) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := command(ctx, name, args)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(errb.String()); msg != "" {
			return out.Bytes(), fmt.Errorf("%s: %s", name, msg)
		}
		return out.Bytes(), fmt.Errorf("%s: %w", name, err)
	}
	return out.Bytes(), nil
}

func (Exec) Stream(ctx context.Context, w io.Writer, stdin string, name string, args ...string) error {
	fmt.Fprintf(w, "> %s %s\n", name, strings.Join(args, " "))
	cmd := command(ctx, name, args)
	cmd.Stdout, cmd.Stderr = w, w
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Has reports whether a program is on PATH.
func Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
