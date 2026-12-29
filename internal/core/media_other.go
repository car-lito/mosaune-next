//go:build !linux

package core

// mountTable: none here.
func mountTable() string { return "" }

// mountReadOnly cannot read mount flags here without writing a test file.
func mountReadOnly(string) string { return "inconnu" }
