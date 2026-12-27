package metadata

import (
	"fmt"
	"testing"
)

// Çegara tekşiruvi (^ va $) yonidagi nol uzunlikdagi belgilar ifodani anchorsiz qilmaydi (2026-12-28, Codex topilmasi):
// "^a$|\b^b$" rad etilardi. "^a|b$" kabi haqiqatan oçiq ifoda avvalgidek rad etiladi.
func TestFieldPattern_ZeroWidthEdges(t *testing.T) {
	for pattern, ok := range map[string]bool{
		`^a$|\b^b$`:       true,
		`^a$|^b$\b`:       true,
		`\b^a\b$`:         true,
		`^\ba\b$`:         true,
		`(\b)(^)a($)(\b)`: true,
		`()^a$()`:         true,
		`(\b|)^a$`:        true,
		`(^|\b^)a$`:       true,
		`(?m:^)^a$(?m:$)`: true,
		`\B^$\B`:          true,
		`^(\b)*a$`:        true,
		`^a|b$`:           false,
		`\ba$`:            false,
		`^a\b`:            false,
		`\ba\b`:           false,
		`x*^a$`:           false,
		`(^|\b)a$`:        false,
		`^a$|\bb$`:        false,
		`(?m:^)a(?m:$)`:   false,
		`(?m:^a$)`:        false,
		`^a$|\b^b`:        false,
		`(?:^)?a$`:        false,
		`(?:^)*a$`:        false,
		`(?:^a)+$`:        true,
		`^(?:a$)+`:        true,
		`(?:^){2}a$`:      true,
		`(?:^){0,2}a$`:    false,
	} {
		_, err := loadCatalogYAML(t, fmt.Sprintf("  - {name: a, type: string, length: 9, pattern: '%s'}\n", pattern))
		if (err == nil) != ok {
			t.Errorf("%s: ruxsat %v kutilgan, xato: %v", pattern, ok, err)
		}
	}
}
