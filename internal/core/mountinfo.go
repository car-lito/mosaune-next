package core

import "strings"

// mountFields splits a line of mountinfo, nil if it is not one. The kernel
// separates the fields with one space and escapes the ASCII spaces of the
// paths; any other space (U+00A0…) belongs to a path.
func mountFields(line string) []string {
	fields := strings.Split(line, " ")
	if len(fields) < 6 || !strings.HasPrefix(fields[4], "/") {
		return nil
	}
	return fields
}

// mountsReadable reports whether the table is complete enough to say that
// nothing is mounted somewhere: not empty, and every line understood.
func mountsReadable(table string) bool {
	lines := strings.Split(strings.TrimSuffix(table, "\n"), "\n")
	for _, line := range lines {
		if mountFields(line) == nil {
			return false
		}
	}
	return true
}

// readOnlyFromMountinfo finds the mount holding path (the longest mount
// point that contains it, the last one listed when stacked) and tells
// whether its per-mount options include "ro". See proc(5).
func readOnlyFromMountinfo(table, path string) (readOnly, found bool) {
	best := -1
	for _, line := range strings.Split(table, "\n") {
		fields := mountFields(line)
		if fields == nil {
			continue
		}
		point := unescapeMount(fields[4])
		if !within(path, point) || len(point) < best {
			continue
		}
		best = len(point)
		readOnly, found = false, true
		for _, opt := range strings.Split(fields[5], ",") {
			if opt == "ro" {
				readOnly = true
			}
		}
	}
	return readOnly, found
}

func within(path, point string) bool {
	if point == "/" {
		return strings.HasPrefix(path, "/")
	}
	return path == point || strings.HasPrefix(path, point+"/")
}

// unescapeMount decodes the octal escapes of mountinfo (\040 for a space).
func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if v, ok := octal(s[i+1 : i+4]); ok {
				b.WriteByte(v)
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func octal(s string) (byte, bool) {
	if len(s) != 3 {
		return 0, false
	}
	v := 0
	for _, c := range s {
		if c < '0' || c > '7' {
			return 0, false
		}
		v = v*8 + int(c-'0')
	}
	if v > 255 {
		return 0, false
	}
	return byte(v), true
}
