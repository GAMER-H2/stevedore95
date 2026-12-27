//go:build !linux

package backup

import "os"

// Only the demo runs on other systems.
func syncfs(*os.File) error { return nil }
