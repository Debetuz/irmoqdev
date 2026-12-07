// Package version — IRMOQ platformasining versiyasi (2026-12-01).
//
// Semver: MAJOR.MINOR.PATCH. Yangi imkoniyat — MINOR (0.3.0), tuzatish — PATCH
// (0.2.1). Har versiya o'zgarishi CHANGELOG.md'ga yoziladi va git teg (vX.Y.Z) bilan
// belgilanadi. Bu PLATFORMA versiyasi; konfiguratsiya (sxema) versiyasi alohida —
// metadata.SchemaRegistry.Version (YAML fayllar xeshi).
package version

import (
	"strconv"
	"strings"
)

// Version — joriy platforma versiyasi.
const Version = "0.26.0"

// Compare - nuqta bilan ajratilgan sonli versiyalarni solishtiradi ("0.7" va "0.7.0" teng): a < b -> -1,
// teng -> 0, a > b -> 1. Son bo'lmagan qism 0 deb olinadi (konfiguratsiya va platforma versiyalari, B50/B51).
func Compare(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(strings.TrimSpace(pa[i]))
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(strings.TrimSpace(pb[i]))
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
