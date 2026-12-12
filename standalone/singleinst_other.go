//go:build !windows

package standalone

// acquireInstance - Windows'dan taşqarida qulf yöq (native oyna faqat Windows'da).
func acquireInstance(dbPath string) (release func(), ok bool) { return func() {}, true }
