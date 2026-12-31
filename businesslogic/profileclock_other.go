//go:build !windows

package businesslogic

import "time"

var profileStart = time.Now()

// profileClock - ölçov soati: faqat ikki qiymat farqi maʼnoli.
func profileClock() time.Duration { return time.Since(profileStart) }
