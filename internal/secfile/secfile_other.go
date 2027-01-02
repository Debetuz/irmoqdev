//go:build !windows

package secfile

func protect(tmp, model string) {} // 0o600 yetarli
