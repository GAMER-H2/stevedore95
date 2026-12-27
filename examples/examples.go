// Package examples holds example programs. "stevedore95 programs new" copies one of them.
package examples

import "embed"

//go:embed programs/notes
var Files embed.FS
