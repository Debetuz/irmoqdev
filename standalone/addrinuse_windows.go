//go:build windows

package standalone

import (
	"errors"
	"net"
	"os"
	"syscall"
)

// wsaEADDRINUSE — WSAEADDRINUSE (Windows Sockets xato kodi, 10048).
// 2026-09-27'da HAQIQIY TOPILGAN Go quirk: `net.Listen`ning windows'dagi
// xato zanjiri (`*net.OpError -> *os.SyscallError -> syscall.Errno(10048)`)
// `errors.Is(err, syscall.EADDRINUSE)` ORQALI ANIQLANMAYDI — chunki Go'ning
// `syscall.EADDRINUSE` doimiysi windows'da xom WinSock kodiga (10048) EMAS,
// POSIX-emulyatsiya uchun ALOHIDA, katta qiymatga (536870914) teng. Sinab
// tasdiqlangan (scratchpad'dagi bir martalik dastur orqali): xom errno
// har doim 10048, `syscall.EADDRINUSE` esa 536870914 — hech qachon teng
// bo'lmaydi. Shuning uchun bu yerda XOM WinSock kodi bilan solishtiramiz.
const wsaEADDRINUSE = 10048

// isAddrInUseErr — standalone.go'dagi `runAndWaitReady` fallback mantig'i
// uchun: `net.Listen` xatosi aynan "port band" ekanini aniqlaydi.
func isAddrInUseErr(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		return false
	}
	var sysErr *os.SyscallError
	if !errors.As(opErr.Err, &sysErr) {
		return false
	}
	errno, ok := sysErr.Err.(syscall.Errno)
	return ok && errno == wsaEADDRINUSE
}
