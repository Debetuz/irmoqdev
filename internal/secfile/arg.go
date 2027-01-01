package secfile

import (
	"fmt"
	"os"
	"strings"
)

// Arg - buyruq satridagi maxfiy qiymat (PostgreSQL DSN paroli bilan): `@fayl` - fayldan, `env:NOM` - muhit özgaruvçisidan, qolgani
// özi. Buyruq satrini şu kompyuterdagi har kim jarayonlar röyxatida köradi (O162).
func Arg(v string) (string, error) {
	if path, ok := strings.CutPrefix(v, "@"); ok {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("ulaniş satri fayli öqilmadi: %w", err)
		}
		if v = strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")); v == "" {
			return "", fmt.Errorf("ulaniş satri fayli böş: %s", path)
		}
		return v, nil
	}
	if name, ok := strings.CutPrefix(v, "env:"); ok {
		if v = os.Getenv(name); v == "" {
			return "", fmt.Errorf("%s muhit özgaruvçisi böş (-db env:%s)", name, name)
		}
	}
	return v, nil
}
