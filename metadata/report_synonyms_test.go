package metadata

import (
	"testing"
	"testing/fstest"
)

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

// O120 (Codex): drill zanjiridagi (A -> B -> C) A hisoboti ham sxema yuklagandagidek tekşiriladi.
func TestParseReportSpec_DrillChain(t *testing.T) {
	rep := func(name, drill string) string {
		return "kind: report\nname: " + name + "\nsource: Register.Stock\n" + drill
	}
	a := rep("A", "drill: [{column: item, open: Report.B, filter: {item: item}}]\n")
	files := fstest.MapFS{"registers/stock.yaml": {Data: []byte(reportBaseSchema)}}
	for name, text := range map[string]string{"a": a, "b": rep("B", "drill: [{column: item, open: Report.C, filter: {item: item}}]\n"), "c": rep("C", "")} {
		files["reports/"+name+".yaml"] = &fstest.MapFile{Data: []byte(text)}
	}
	reg, err := LoadFS(files, ".")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseReportSpec(reg, []byte(a)); err != nil {
		t.Errorf("saqlanadigan hisobot rad etildi: %v", err)
	}
	if reg.Reports["A"] == nil || len(reg.Reports) != 3 {
		t.Errorf("reyestr özgardi: %v", reg.Reports)
	}
}
