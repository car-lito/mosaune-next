package core

import "syscall"

// stRdonly is ST_RDONLY from statvfs(3): the mount is read-only.
const stRdonly = 0x1

// mountReadOnly reads the mount flags; nothing is written to the folder.
func mountReadOnly(dir string) string {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return "inconnu"
	}
	if st.Flags&stRdonly != 0 {
		return "oui"
	}
	return "non"
}
