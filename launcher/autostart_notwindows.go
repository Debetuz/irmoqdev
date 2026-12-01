//go:build !windows

package launcher

import "errors"

func EnableAutostart() error {
	return errors.New("autostart hozircha faqat Windows uchun")
}

func DisableAutostart() error {
	return errors.New("autostart hozircha faqat Windows uchun")
}

func IsAutostartEnabled() bool {
	return false
}
