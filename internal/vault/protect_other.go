//go:build !windows

package vault

// Boşqa tizimlarda himoya - faylning 0600 huquqi.
func protect(b []byte, machine bool) ([]byte, error) { return b, nil }

func unprotect(b []byte) ([]byte, error) { return b, nil }
