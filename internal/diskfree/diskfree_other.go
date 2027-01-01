//go:build !windows && !linux && !darwin

package diskfree

func free(string) (int64, error) { return 0, errUnknown }
