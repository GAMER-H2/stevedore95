// Package packaging holds the files that install Stevedore95.
package packaging

import _ "embed"

// Unit is the systemd service this version comes with.
//
//go:embed stevedore95.service
var Unit []byte
