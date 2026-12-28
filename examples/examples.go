// Package examples holds example programs and themes. "stevedore95 programs new" and "themes new" copy one of each.
package examples

import "embed"

//go:embed programs/notes themes/hotdog
var Files embed.FS
