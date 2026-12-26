// Package web embeds the built desktop.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
