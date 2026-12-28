package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// kind: journal (2026-12-01).
func TestLoad_Journal(t *testing.T) {
	doc := "kind: document\nname: D\nheader:\n  - name: note\n    type: string\n"
	ok := fstest.MapFS{
		"documents/d.yaml": &fstest.MapFile{Data: []byte(doc)},
		"journals/j.yaml":  &fstest.MapFile{Data: []byte("kind: journal\nname: J\ndocuments: [D]\ncolumns: [note]\n")},
	}
	reg, err := LoadFS(ok, ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if j := reg.Journals["J"]; j == nil || len(j.Documents) != 1 || j.Columns[0] != "note" {
		t.Errorf("Journal = %+v", reg.Journals["J"])
	}
	for yaml, want := range map[string]string{
		"kind: journal\nname: J\ndocuments: [Yoq]\n":               "Document.Yoq topilmadi",
		"kind: journal\nname: J\ndocuments: [D]\ncolumns: [yoq]\n": "sarlavha maydoni emas",
		"kind: journal\nname: J\n":                                 "kamida bitta hujjat",
	} {
		fs := fstest.MapFS{"documents/d.yaml": ok["documents/d.yaml"], "journals/j.yaml": &fstest.MapFile{Data: []byte(yaml)}}
		if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgandi, olingani %v", want, err)
		}
	}
	// SQL zaxira so'zi maydon nomi sifatida — rad.
	fs := fstest.MapFS{"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - name: order\n    type: string\n")}}
	if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), "SQL zaxira so'zi") {
		t.Errorf("order maydoni rad etilmadi: %v", err)
	}
}

// 1C "Банковские выписки" kabi jurnal (2026-12-06): davr, filtrlar, hujjat turiga qarab ustun, registr qoldig'i.
func TestLoad_JournalStatement(t *testing.T) {
	base := fstest.MapFS{
		"catalogs/a.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: A\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"catalogs/b.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: B\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/i.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: In\nheader:\n  - {name: acc, type: ref, ref: Catalog.A}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n  - {name: note, type: string, length: 10}\n")},
		"documents/o.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Out\nheader:\n  - {name: acc, type: ref, ref: Catalog.A}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n  - {name: other, type: ref, ref: Catalog.B}\n")},
		"registers/r.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: R\ntype: balance\ndimensions:\n  - {name: acc, type: ref, ref: Catalog.A}\n  - {name: other, type: ref, ref: Catalog.B}\nlock_order: [acc, other]\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
	}
	good := "kind: journal\nname: J\ndocuments: [In, Out]\nperiod: day\nfilters: [acc]\n" +
		"columns:\n  - acc\n  - {name: income, synonyms: {ru: \"Поступление\"}, from: {In: amount}}\n  - {name: expense, from: {Out: amount}}\n" +
		"summary:\n  register: R\n  resource: amount\n  dimensions: {acc: acc}\n"
	with := func(j string) fstest.MapFS {
		fs := fstest.MapFS{"journals/j.yaml": &fstest.MapFile{Data: []byte(j)}}
		for k, v := range base {
			fs[k] = v
		}
		return fs
	}
	reg, err := LoadFS(with(good), ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if _, err := LoadFS(with(strings.Replace(good, "period: day", "period: all", 1)), "."); err != nil {
		t.Fatalf("period: all: %v", err)
	}
	j := reg.Journals["J"]
	if j.Period != "day" || len(j.Filters) != 1 || len(j.Cols) != 3 || j.Cols[1].From["In"] != "amount" || j.Cols[1].Synonyms.Get("ru") != "Поступление" {
		t.Errorf("Journal = %+v", j)
	}
	if len(j.Columns) != 1 || j.Columns[0] != "acc" {
		t.Errorf("umumiy ustunlar = %v", j.Columns)
	}
	if j.Summary == nil || j.Summary.Register != "R" || j.Summary.Dimensions["acc"] != "acc" {
		t.Errorf("summary = %+v", j.Summary)
	}
	for bad, want := range map[string]string{
		"kind: journal\nname: J\ndocuments: [In]\nperiod: week\n":                                                                          "period day, month yoki all",
		"kind: journal\nname: J\ndocuments: [In]\ncolumns:\n  - {name: x, from: {Out: amount}}\n":                                          "jurnal hujjatlari ro'yxatida yo'q",
		"kind: journal\nname: J\ndocuments: [In]\ncolumns:\n  - {name: x, from: {In: yoq}}\n":                                              "sarlavha maydoni yo'q",
		"kind: journal\nname: J\ndocuments: [In, Out]\ncolumns:\n  - {name: x, from: {In: amount, Out: acc}}\n":                            "turi har xil",
		"kind: journal\nname: J\ndocuments: [In]\ncolumns:\n  - {name: x, bad: 1}\n":                                                       "noma'lum kalit",
		"kind: journal\nname: J\ndocuments: [In]\ncolumns: [acc, acc]\n":                                                                   "takrorlangan",
		"kind: journal\nname: J\ndocuments: [In]\nfilters: [amount]\n":                                                                     "faqat ref, enum",
		"kind: journal\nname: J\ndocuments: [In]\nfilters: [yoq]\n":                                                                        "sarlavha maydoni emas",
		"kind: journal\nname: J\ndocuments: [In]\nsummary: {register: Yoq, resource: amount}\n":                                            "Register.Yoq topilmadi",
		"kind: journal\nname: J\ndocuments: [In]\nsummary: {register: R, resource: yoq}\n":                                                 "resursi yo'q",
		"kind: journal\nname: J\ndocuments: [In]\nsummary: {register: R, resource: amount, dimensions: {acc: acc}}\n":                      "filtrlari (filters) ro'yxatida yo'q",
		"kind: journal\nname: J\ndocuments: [Out]\nfilters: [other]\nsummary: {register: R, resource: amount, dimensions: {acc: other}}\n": "turi mos emas",
		"kind: journal\nname: J\ndocuments: [In]\nsummary: {register: R}\n":                                                                "register va resource majburiy",
	} {
		if _, err := LoadFS(with(bad), "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgandi, olingani %v", want, err)
		}
	}
}

// Jurnal formasi (2026-12-08): date_only va commands (ishlov yoki hisobot tugmalari).
func TestLoad_JournalCommands(t *testing.T) {
	base := func(j string) fstest.MapFS {
		return fstest.MapFS{
			"documents/d.yaml":  &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - name: note\n    type: string\n")},
			"processors/p.yaml": &fstest.MapFile{Data: []byte("kind: processor\nname: Load\nscript_inline: \"log(1)\"\n")},
			"journals/j.yaml":   &fstest.MapFile{Data: []byte(j)},
		}
	}
	reg, err := LoadFS(base("kind: journal\nname: J\ndocuments: [D]\ndate_only: true\ncommands: [Processor.Load]\n"), ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if j := reg.Journals["J"]; !j.DateOnly || len(j.Commands) != 1 || j.Commands[0] != "Processor.Load" {
		t.Errorf("Journal = %+v", j)
	}
	for cmds, want := range map[string]string{
		"[Processor.Yoq]":                  "topilmadi",
		"[Report.Yoq]":                     "topilmadi",
		"[Catalog.D]":                      "Processor.<nom> yoki Report.<nom>",
		"[Load]":                           "Processor.<nom> yoki Report.<nom>",
		"[Processor.Load, Processor.Load]": "takrorlangan",
	} {
		if _, err := LoadFS(base("kind: journal\nname: J\ndocuments: [D]\ncommands: "+cmds+"\n"), "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q kutilgandi, olingani %v", cmds, want, err)
		}
	}
}

// Jurnal qat'iy sharti (2026-12-20, `where:`): 1C "Документы по банку" / "Документы по кассе".
func TestLoad_JournalWhere(t *testing.T) {
	cat := "kind: catalog\nname: Acc\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: kind, type: enum, values: [cash, bank]}\n  - {name: rate, type: decimal, precision: 18, scale: 2}\n"
	base := func(j string) fstest.MapFS {
		return fstest.MapFS{
			"catalogs/a.yaml":  &fstest.MapFile{Data: []byte(cat)},
			"documents/i.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: In\nheader:\n  - {name: acc, type: ref, ref: Catalog.Acc}\n  - {name: note, type: string, length: 10}\n")},
			"documents/o.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Out\nheader:\n  - {name: note, type: string, length: 10}\n")},
			"journals/j.yaml":  &fstest.MapFile{Data: []byte(j)},
		}
	}
	reg, err := LoadFS(base("kind: journal\nname: J\ndocuments: [In]\nwhere:\n  acc: {kind: bank}\n"), ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if w := reg.Journals["J"].Where; w["acc"]["kind"] != "bank" {
		t.Errorf("Where = %v", w)
	}
	for j, want := range map[string]string{
		"kind: journal\nname: J\ndocuments: [In]\nwhere:\n  acc: {kind: kassa}\n":     "ro'yxatda yo'q",
		"kind: journal\nname: J\ndocuments: [In]\nwhere:\n  acc: {yoq: bank}\n":       "rekviziti yo'q",
		"kind: journal\nname: J\ndocuments: [In]\nwhere:\n  acc: {rate: \"1\"}\n":     "faqat enum, string yoki bool",
		"kind: journal\nname: J\ndocuments: [In, Out]\nwhere:\n  acc: {kind: bank}\n": "Document.Out'da bu maydon",
		"kind: journal\nname: J\ndocuments: [In]\nwhere:\n  note: {kind: bank}\n":     "ma'lumotnomaga havola",
		"kind: journal\nname: J\ndocuments: [In]\nwhere:\n  acc: {}\n":                "kamida bitta rekvizit",
	} {
		if _, err := LoadFS(base(j), "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgandi, olingani %v", want, err)
		}
	}
}
