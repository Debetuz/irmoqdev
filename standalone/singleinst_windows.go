//go:build windows

package standalone

import (
	"errors"

	"golang.org/x/sys/windows"
)

// acquireInstance - shu baza uçun yagona nusxa qulfini oladi. ok=false - boşqa nusxa işlayapti. release - qulfni
// böşatadi (jarayon tugaganda OT ham böşatadi).
func acquireInstance(dbPath string) (release func(), ok bool) {
	name, err := windows.UTF16PtrFromString(`Local\IRMOQ-` + instanceKey(dbPath))
	if err != nil {
		return func() {}, true
	}
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return nil, false
	}
	if err != nil || h == 0 {
		return func() {}, true // qulf olinmasa ham dastur işlayveradi (avvalgi xulq)
	}
	return func() { _ = windows.CloseHandle(h) }, true
}
