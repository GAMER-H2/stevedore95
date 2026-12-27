// Package disks shows and manages physical disks and mergerfs pools.
package disks

import (
	"os"
	"path/filepath"
	"strings"
)

// Mount is one line of /proc/self/mountinfo.
type Mount struct {
	Dev    string // major:minor
	Target string
	FSType string
	Source string
}

// Paths are the system files this package reads and writes. Tests and the
// development host point them elsewhere.
type Paths struct {
	Fstab     string
	MountInfo string
	Swaps     string
	MDStat    string
	// Prefix is put in front of mount points when touching the real filesystem.
	Prefix string
}

var SystemPaths = Paths{Fstab: "/etc/fstab", MountInfo: "/proc/self/mountinfo", Swaps: "/proc/swaps", MDStat: "/proc/mdstat"}

var unescaper = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

func ReadMounts(path string) ([]Mount, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Mount
	for _, line := range strings.Split(string(raw), "\n") {
		left, right, ok := strings.Cut(line, " - ")
		l, r := strings.Fields(left), strings.Fields(right)
		if !ok || len(l) < 5 || len(r) < 2 {
			continue
		}
		out = append(out, Mount{Dev: l[2], Target: unescaper.Replace(l[4]), FSType: r[0], Source: unescaper.Replace(r[1])})
	}
	return out, nil
}

// Under reports whether path is dir or something inside it.
func Under(path, dir string) bool {
	path, dir = filepath.Clean(path), filepath.Clean(dir)
	return path == dir || dir == "/" || strings.HasPrefix(path, dir+"/")
}
