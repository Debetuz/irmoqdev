package metadata

import "testing"

// PostgreSQL qabul qiladigan yozuvlar standart körinişga keladi, boşqasi özgarişsiz qoladi: notöğri id haqiqiysiga aylanib
// boşqa obyektni körsatmasin (O236).
func TestCanonicalUUID(t *testing.T) {
	const id = "01a2d60b-05bd-72ed-9115-c928766b2fa4"
	for _, s := range []string{id, "01A2D60B-05BD-72ED-9115-C928766B2FA4", "01a2d60b05bd72ed9115c928766b2fa4", "{" + id + "}", "{01a2d60b05bd72ed9115c928766b2fa4}",
		"01a2-d60b-05bd-72ed-9115-c928-766b-2fa4", "01a2d60b-05bd72ed-9115c928-766b2fa4"} {
		if got := CanonicalUUID(s); got != id {
			t.Errorf("%q -> %q", s, got)
		}
	}
	for _, s := range []string{"", "-", "{}", "0-1a2d60b05bd72ed9115c928766b2fa4", "01a2d60b--05bd72ed9115c928766b2fa4", "-01a2d60b05bd72ed9115c928766b2fa4",
		"01a2d60b05bd72ed9115c928766b2fa4-", "{" + id, id + "}", "01a2d60b05bd72ed9115c928766b2fa", "01a2d60b05bd72ed9115c928766b2fag", "01a2d60b05bd72ed9115c928766b2fa44"} {
		if got := CanonicalUUID(s); got != s {
			t.Errorf("%q özgardi: %q", s, got)
		}
	}
}
