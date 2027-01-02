package businesslogic

import (
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tarkibiy hujjat havolasi ham yagona yozuvda saqlanadi: SQLite uni matn sifatida soliştiradi (O236).
func TestAnyDocRef_UUIDForms(t *testing.T) {
	const id = "01a2d60b-05bd-72ed-9115-c928766b2fa4"
	f := metadata.FieldDef{Name: "document", Type: metadata.TypeRef, RefTarget: "Document.*"}
	for _, form := range []string{id, strings.ToUpper(id), strings.ReplaceAll(id, "-", ""), "{" + id + "}"} {
		for _, v := range []any{"Document.Sale:" + form, map[string]any{"type": "Document.Sale", "id": form}} {
			if got, typ, err := parseAnyDocRefValue(f, v); err != nil || got != id || typ != "Document.Sale" {
				t.Errorf("%v: %q %q %v", v, got, typ, err)
			}
		}
	}
}
