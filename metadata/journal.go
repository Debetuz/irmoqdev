package metadata

import "fmt"

// Hujjatlar jurnali (2026-12-01; 1C журнал документов, OneBase `journals/`): bir nechta hujjat
// turini bitta ro'yxatda (sana bo'yicha) ko'rsatadi. Faqat interfeys: bazaga ta'siri yo'q,
// ruxsatlar har hujjat turi bo'yicha (ko'rish huquqi yo'q tur jurnalda ko'rinmaydi).
//
//	kind: journal
//	name: WarehouseDocs
//	synonyms: {ru: "Складские документы", ...}
//	documents: [Purchase, Transfer, WriteOff, Inventory]
type JournalDef struct {
	Name      string
	Synonyms  LocalizedString
	Documents []string
	// Columns — umumiy ustunlar: hujjatlarning sarlavha maydonlari (qaysi hujjatda bo'lmasa — bo'sh).
	Columns []string
}

type rawJournal struct {
	Kind      string            `yaml:"kind"`
	Name      string            `yaml:"name"`
	Synonyms  map[string]string `yaml:"synonyms"`
	Documents []string          `yaml:"documents"`
	Columns   []string          `yaml:"columns"`
}

func parseJournal(el errorList, rj rawJournal) *JournalDef {
	if !checkObjectName(el, "name", "Journal", rj.Name) {
		return nil
	}
	if len(rj.Documents) == 0 {
		el.addf("documents", "Journal.%s: kamida bitta hujjat bo'lishi kerak", rj.Name)
	}
	return &JournalDef{Name: rj.Name, Synonyms: parseSynonyms(el, "synonyms", "Journal."+rj.Name, rj.Synonyms), Documents: rj.Documents, Columns: rj.Columns}
}

func linkJournals(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Journals) {
		j := reg.Journals[name]
		seen := map[string]bool{}
		for i, d := range j.Documents {
			fel := el.withFile(fileOf["Journal."+name])
			if _, ok := reg.Documents[d]; !ok {
				fel.addf(fmt.Sprintf("documents[%d]", i), "Journal.%s: Document.%s topilmadi", name, d)
			}
			if seen[d] {
				fel.addf(fmt.Sprintf("documents[%d]", i), "Journal.%s: %s takrorlangan", name, d)
			}
			seen[d] = true
		}
		for i, c := range j.Columns {
			found := false
			for _, d := range j.Documents {
				if doc, ok := reg.Documents[d]; ok {
					if _, ok := doc.Header(c); ok {
						found = true
					}
				}
			}
			if !found {
				el.withFile(fileOf["Journal."+name]).addf(fmt.Sprintf("columns[%d]", i), "Journal.%s: %q hech bir hujjatning sarlavha maydoni emas", name, c)
			}
		}
	}
}
