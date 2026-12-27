package metadata

import "testing"

func TestDecimalTextOK(t *testing.T) {
	for _, s := range []string{"0", "-12.50", "123456789012345678901234567890.12345678", "1e6", "1E-6", "1.5e+10", "abc", "1e", ""} {
		if err := DecimalTextOK(s); err != nil {
			t.Errorf("%q qabul qilinişi kerak: %v", s, err)
		}
	}
	long := ""
	for i := 0; i < 100; i++ {
		long += "9"
	}
	for _, s := range []string{"1e30000000", "1E-30000000", "5e41", "1e+99", long} {
		if DecimalTextOK(s) == nil {
			t.Errorf("%q rad etilişi kerak", s)
		}
	}
}
