package api

import (
	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
)

// Ötkaziş javobidagi hosila maʼlumot va huquqlar (2026-12-27). `/post` javobi skript yozgan harakat, provodka va
// maʼlumot registri yozuvlarini qaytaradi. Ular hujjatdan hosil böladi, şuning uçun huquq tekşiruvisiz qaytarilsa
// çeklovni aylanib ötadi: registrni öqiy olmaydigan foydalanuvçi qoldiq harakatini, maydoni yaşirin foydalanuvçi
// şu maydon qiymatini (masalan provodka subkontosida) körar edi. Qoida (fail-closed, sörov konsoli bilan bir xil):
//   - administrator va oçiq rejim - hammasi;
//   - hujjatda yaşirin maydoni bor yoki biror rolida qator çeklovi bor foydalanuvçi - heç biri;
//   - qolganlar - faqat öqiş huquqi bor registrlar (maʼlumot registrida yaşirin maydon bölsa - u ham yöq).
func postResultFor(p *principal, doc *metadata.DocumentDef, res *posting.Result) ([]businesslogic.Movement, []businesslogic.Entry, []businesslogic.InfoRecord) {
	if p == nil || p.Admin {
		return res.Movements, res.Entries, res.Records
	}
	if p.restricted() || len(p.hiddenSet(metadata.PermDocuments, doc.Name)) > 0 {
		return nil, nil, nil
	}
	var movements []businesslogic.Movement
	for _, m := range res.Movements {
		if p.can(metadata.PermRegisters, m.Register, metadata.ActionRead) {
			movements = append(movements, m)
		}
	}
	var entries []businesslogic.Entry
	for _, e := range res.Entries {
		if p.can(metadata.PermAccountingRegisters, e.Ledger, metadata.ActionRead) {
			entries = append(entries, e)
		}
	}
	var records []businesslogic.InfoRecord
	for _, r := range res.Records {
		if p.can(metadata.PermInfoRegisters, r.Register, metadata.ActionRead) && len(p.hiddenSet(metadata.PermInfoRegisters, r.Register)) == 0 {
			records = append(records, r)
		}
	}
	return movements, entries, records
}
