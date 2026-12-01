//go:build !windows

package standalone

import (
	"errors"
	"syscall"
)

// isAddrInUseErr — windows'dan tashqarida oddiy POSIX errno solishtiruvi
// yetarli (qarang addrinuse_windows.go'dagi Windows'ga xos izoh).
func isAddrInUseErr(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE)
}
