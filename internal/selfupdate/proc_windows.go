//go:build windows

package selfupdate

import (
	"os/exec"
	"syscall"
	"time"
)

const (
	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
	createNoWindow        = 0x08000000
	synchronize           = 0x00100000
)

// detach - jarayon chaqiruvchidan mustaqil yashaydi; hidden - konsol oynasi chiqmaydi (nazoratchi).
func detach(cmd *exec.Cmd, hidden bool) {
	flags := uint32(createNewProcessGroup)
	if hidden {
		flags |= createNoWindow | detachedProcess
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags, HideWindow: hidden}
}

// waitExit - pid jarayon tugashini kutadi (ko'pi bilan d).
func waitExit(pid int, d time.Duration) {
	h, err := syscall.OpenProcess(synchronize, false, uint32(pid))
	if err != nil {
		return // allaqachon yo'q
	}
	defer syscall.CloseHandle(h)
	_, _ = syscall.WaitForSingleObject(h, uint32(d/time.Millisecond))
}
