// Package catalogfiles embeds the store's compose files into the program.
package catalogfiles

import "embed"

//go:embed *.yaml
var Files embed.FS
