// Package packaging holds the files that install Stevedore95, and those it leaves on a server.
package packaging

import (
	_ "embed"
	"strings"
)

// Unit is the systemd service this version comes with.
//
//go:embed stevedore95.service
var Unit []byte

//go:embed server-agents.md
var guide string

// Guide explains Stevedore95 to AI agents that work on a server it runs on.
func Guide(version string) []byte { return []byte(strings.ReplaceAll(guide, "{{version}}", version)) }
