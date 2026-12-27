package businesslogic

import (
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tabel qismi ötkaziş skriptida öz nomi bilan global böladi. Yangi global qöşilib metadata röyxatiga yozilmasa, şu
// nomli bölim uni jim bekitadi (C-F42: notify, link, outbox, allocate). Hujjat skriptlari: ötkaziş, asosida kiritiş,
// on_change.
func TestScriptGlobalNamesReserved(t *testing.T) {
	doc := map[string]bool{CtxPosting: true, CtxFill: true, CtxOnChange: true}
	n := 0
	for _, e := range LangRef {
		if e.Kind != "global" {
			continue
		}
		for _, c := range e.Contexts {
			if doc[c] {
				n++
				if !metadata.ScriptGlobalReserved(e.Name) {
					t.Errorf("%q (%s) metadata.scriptGlobalNames röyxatida yöq", e.Name, c)
				}
				break
			}
		}
	}
	if n < 15 {
		t.Fatalf("faqat %d global topildi - LangRef ozgarganmi?", n)
	}
}
