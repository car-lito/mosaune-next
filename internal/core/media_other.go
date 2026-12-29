//go:build !linux

package core

func readMountTable() (string, error) { return "", errNoMountTable }

// mountReadOnly cannot read mount flags here without writing a test file.
func mountReadOnly(string) string { return "inconnu" }
