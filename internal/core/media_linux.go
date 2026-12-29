package core

import (
	"os"
	"path/filepath"
	"syscall"
)

// stRdonly is ST_RDONLY from statvfs(3): the mount is read-only.
const stRdonly = 0x1

// mountTable is /proc/self/mountinfo, empty when it cannot be read.
func mountTable() string {
	raw, _ := os.ReadFile("/proc/self/mountinfo")
	return string(raw)
}

// mountReadOnly reads the mount options; nothing is written to the folder.
// The mount table comes first: statfs flags are not passed through by every
// environment (QEMU user emulation, used by the arm64 CI, reports none).
func mountReadOnly(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = real
		}
		if raw, err := os.ReadFile("/proc/self/mountinfo"); err == nil {
			if ro, ok := readOnlyFromMountinfo(string(raw), abs); ok {
				if ro {
					return "oui"
				}
				return "non"
			}
		}
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return "inconnu"
	}
	if st.Flags&stRdonly != 0 {
		return "oui"
	}
	return "non"
}
