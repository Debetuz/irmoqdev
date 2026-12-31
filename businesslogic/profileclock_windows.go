package businesslogic

import (
	"syscall"
	"time"
	"unsafe"
)

// Windows'da Go soati qadami 0,5 ms va undan yirik - bir necha mikrosekundlik qator 0 bölib çiqardi (2026-12-31, ölçab
// körilgan). QueryPerformanceCounter - mikrosekunddan aniq; CGO kerak emas.
var (
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	procCounter  = kernel32.NewProc("QueryPerformanceCounter")
	procFreq     = kernel32.NewProc("QueryPerformanceFrequency")
	counterTicks = func() int64 {
		var f int64
		procFreq.Call(uintptr(unsafe.Pointer(&f))) //nolint:errcheck // Windows XP'dan beri xato qaytarmaydi
		return max(f, 1)
	}()
)

// profileClock - ölçov soati: faqat ikki qiymat farqi maʼnoli.
func profileClock() time.Duration {
	var n int64
	procCounter.Call(uintptr(unsafe.Pointer(&n))) //nolint:errcheck
	return time.Duration(n/counterTicks)*time.Second + time.Duration(n%counterTicks)*time.Second/time.Duration(counterTicks)
}
