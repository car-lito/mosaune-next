//go:build !linux

package core

// mountReadOnly cannot read mount flags here without writing a test file.
func mountReadOnly(string) string { return "inconnu" }
