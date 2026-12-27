// Package stevedore95 embeds the installer, so that the Setup Wizard can install Docker the same way.
package stevedore95

import _ "embed"

//go:embed get.sh
var Installer []byte
