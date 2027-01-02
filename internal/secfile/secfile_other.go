//go:build !windows

package secfile

import "os"

func protect(tmp, model string) {} // 0o600 yetarli

// RestrictToSelf - faylni şu jarayonning hisobidan boşqalarga yopadi.
func RestrictToSelf(path string) error { return os.Chmod(path, 0o600) }
