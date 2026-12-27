package businesslogic

import (
	"fmt"

	"github.com/Debetuz/irmoqdev/metadata"
)

// "Asosida kiritish" (1C: Ввод на основании, §6.5 — `based_on:`) skripti
// (2026-09-26). Metadata darajasida `DocumentDef.BasedOn[i].FillScript` 2026-08
// dan beri bor edi, lekin HECH QACHON bajarilmagan — shu yerda bajariladi.
//
// Skript MANBA hujjatni o'qiydi va YANGI (hali saqlanmagan) hujjatning
// maydonlarini to'ldiradi:
//
//	fill.header.set({customer: source.supplier})
//	for r in rows {
//	    fill.rows.add({item: r.item, quantity: r.quantity, price: r.price})
//	}
//
// Global'lar: `source` — manba hujjat sarlavhasi (`id`, `number`, `posted`,
// `deleted` bilan birga), manba tabel qismlari o'z nomi bilan (masalan `rows`),
// `fill` — nishon hujjat uchun to'ldirish adapteri, hamda `decimal`/`reject`/
// `query` (Run bilan bir xil). BAZAGA HECH NARSA YOZILMAYDI: natija — oddiy
// ma'lumot, uni foydalanuvchi formada ko'rib, o'zi saqlaydi (1C'dagi kabi).

// FillResult — to'ldirilgan (hali saqlanmagan) hujjat.
type FillResult struct {
	Header   map[string]interface{}
	Sections map[string][]map[string]interface{}
}

// FillContext — "asosida kiritish" ijrosi uchun kirish ma'lumotlari.
type FillContext struct {
	// Target — YANGI hujjat turi (maydonlar shunga qarab tekshiriladi).
	Target *metadata.DocumentDef
	// Source — manba hujjat sarlavhasi (xom qiymatlar: decimal — MATN),
	// Sections — manba tabel qismlari (nomi -> qatorlar).
	Source   map[string]interface{}
	Sections map[string][]map[string]interface{}
	// Query — ixtiyoriy: skript `query.run(...)` bilan bazadan o'qiy olishi uchun
	// (qarang query.go). nil bo'lsa `query.run` aniq xato beradi.
	Query QueryRunner
	// Constants — konstantalar (2026-12-01; qarang ScriptContext.Constants).
	Constants map[string]interface{}
	// OneC — `onec.<ulanish>.list/get` (2026-12-06, onec.go); nil - skript chaqirsa aniq xato.
	OneC OneCReader
	// OneCSource — manba 1C hujjati bo'lganda (2026-12-07, 4-bosqich): Source o'rniga `source` global'i
	// (sonlar decimal.Decimal, tabel qismlari []any). OneCRef — `onec_ref(ma'lumotnoma, guid)`:
	// IRMOQ id yoki "" (topilmadi - skriptda undefined).
	OneCSource map[string]interface{}
	OneCRef    func(catalog, guid string) (string, error)

	// QueryPrivileged - query.privileged: foydalanuvçining qator çeklovisiz (2026-12-27). nil - skriptda aniq xato.
	QueryPrivileged QueryRunner
}

// fillHeaderSectionName — `fill.header.set(...)` uchun band nom: nishon hujjatda
// SHU NOMLI tabel qism bo'lsa, `fill.header` ikki ma'noli bo'lib qolardi.
const fillHeaderSectionName = "header"

// validateFillHeader — `fill.header.set(fields)` argumenti: faqat nishon
// hujjatning sarlavha maydonlari (tizim ustunlari emas), qiymatlar kanonik
// shaklga keltiriladi (decimal — MATN, AGENTS.md qoida 1).
func validateFillHeader(doc *metadata.DocumentDef, raw map[string]interface{}) (map[string]interface{}, error) {
	out := make(map[string]interface{}, len(raw))
	for name, v := range raw {
		if _, known := doc.Header(name); v == nil && (known || name == metadata.DocumentDateColumn) {
			continue // undefined (masalan topilmagan 1C havolasi) - maydon bo'sh qoladi, foydalanuvchi to'ldiradi
		}
		if name == metadata.DocumentDateColumn { // hujjat sanasi (tizim ustuni, 2026-12-07: 1C sanasi)
			cv, err := convertFieldValue(metadata.FieldDef{Name: name, Type: metadata.TypeTimestamp}, v)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: fill.header.set: Document.%s.%s: %w", doc.Name, name, err)
			}
			out[name] = cv
			continue
		}
		f, ok := doc.Header(name)
		if !ok {
			return nil, fmt.Errorf("businesslogic: fill.header.set: Document.%s'da %q sarlavha maydoni yo'q", doc.Name, name)
		}
		cv, err := convertFieldValue(f, v)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: fill.header.set: Document.%s.%s: %w", doc.Name, name, err)
		}
		out[name] = cv
	}
	return out, nil
}

// validateFillRow — `fill.<Qism>.add(fields)` argumenti: faqat shu tabel
// qismning ustunlari; yetishmagan ustun XATO EMAS (foydalanuvchi formada
// to'ldiradi — natija hali saqlanmagan hujjat).
func validateFillRow(doc *metadata.DocumentDef, section string, raw map[string]interface{}) (map[string]interface{}, error) {
	if _, ok := doc.TabularSections[section]; !ok {
		return nil, fmt.Errorf("businesslogic: fill.%s: Document.%s'da bunday tabel qism yo'q", section, doc.Name)
	}
	out := make(map[string]interface{}, len(raw))
	for name, v := range raw {
		f, ok := doc.TableField(section, name)
		if ok && v == nil {
			continue
		}
		// Böş matn - formadagi hali töldirilmagan katak: böşligiça qoladi (2026-12-27 sinovi). Skript qatorlarni
		// boricha qaytarganda (set_rows(section_rows(...)), narxlarni qayta hisoblaş) bitta böş katak butun amalni
		// "decimal qiymatini öqib bölmadi" bilan toxtatar edi.
		if s, isStr := v.(string); ok && isStr && s == "" {
			continue
		}
		if !ok {
			return nil, fmt.Errorf("businesslogic: fill.%s.add: Document.%s.%s'da %q ustuni yo'q", section, doc.Name, section, name)
		}
		cv, err := convertFieldValue(f, v)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: fill.%s.add: Document.%s.%s.%s: %w", section, doc.Name, section, name, err)
		}
		out[name] = cv
	}
	return out, nil
}
