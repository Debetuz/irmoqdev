package metadata

import "testing"

// O121: column_synonyms va param_synonyms maydonning öz nomi ustiga qöyiladi - berilmagan til yöqolmaydi.
func TestLoadFS_Report_SynonymsOverOwn(t *testing.T) {
	src := `kind: report
name: R
source: Register.Stock
calculated:
  - {name: dbl, synonyms: {ru: Двойное, en: Double}, expr: quantity * 2}
column_synonyms:
  dbl: {ru: Итого}
  movement_kind: {ru: Вид}
`
	for range 2 { // ikkinçi yuklaş: birinçisi platforma nomlarini özgartirmagan bölsin
		reg, err := reportSchema(t, src)
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]map[string]string{
			"dbl":           {"ru": "Итого", "en": "Double"},
			"movement_kind": {"ru": "Вид", "uz-Cyrl": "Ҳаракат тури"},
		} {
			f, _ := reg.Reports["R"].Field(name)
			for lang, v := range want {
				if f.Synonyms[lang] != v {
					t.Errorf("%s.%s = %q, %q kutilgan", name, lang, f.Synonyms[lang], v)
				}
			}
		}
		if c := reg.Reports["R"].Calculated[0].Synonyms; c["ru"] != "Двойное" {
			t.Errorf("ifodaning öz nomi özgardi: %v", c)
		}
	}
}
