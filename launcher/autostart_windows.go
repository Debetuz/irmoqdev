package launcher

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const autostartKeyName = "IRMOQ_Launcher"

func EnableAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	// -hidden bayrog'ini ham qo'shamiz, toki avtostart bo'lganda konsol oynasi chiqmasin (agar qo'llab-quvvatlansa)
	val := fmt.Sprintf("\"%s\" -hidden", filepath.Clean(exe))
	return k.SetStringValue(autostartKeyName, val)
}

func DisableAutostart() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.DeleteValue(autostartKeyName)
}

func IsAutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(autostartKeyName)
	return err == nil
}
