package metadata

import "github.com/google/uuid"

// Hujjatdan hosil bölgan qatorlar (2026-12-20, tekşiruv №12): hujjat bekor qilinganda ular ham şu tranzaksiyada
// öçirilişi uçun yadro ularning qayerda yotganini va recorder kalitini biliși kerak.

// CalcRecalcRecorderType - qayta hisoblaş (Перерасчет) tuzatiş yozuvining recorder_type'i.
const CalcRecalcRecorderType = "recalc"

var calcRecalcNS = uuid.MustParse("6f1b6a54-2d5f-4a8e-9a8f-3c1c0e6b7a11")

// RecalcRecorderID - hisob-kitob registridagi asl yozuv (sourceID) tuzatişlarining recorder_id'si (deterministik).
func RecalcRecorderID(register, sourceID string) string {
	return uuid.NewSHA1(calcRecalcNS, []byte(register+"/"+sourceID)).String()
}

// MappingRecorderType - hisoblar rejasi mapping natijasini nishon leder'ga yozgan qatorlarning recorder_type'i.
func MappingRecorderType(mapping string) string { return "mapping:" + mapping }

// DerivedLedger - hujjat provodkalaridan mapping orqali hosil bölişi mumkin bölgan nishon leder.
type DerivedLedger struct {
	Ledger       *AccountingRegisterDef
	RecorderType string
}

// DerivedLedgers - doc yozadigan leder'lar hisoblar rejasidan tarjima qiluvçi har mapping uçun, uning nishon rejasiga
// bog'langan har leder (nom tartibida). Bekor qilişda şu qatorlar recorder_id + recorder_type böyiça öçiriladi.
func (s *SchemaRegistry) DerivedLedgers(doc *DocumentDef) []DerivedLedger {
	if s == nil || doc == nil {
		return nil
	}
	charts := map[*ChartOfAccountsDef]bool{}
	for _, ar := range doc.PostLedgerDefs() {
		if ar.Chart() != nil {
			charts[ar.Chart()] = true
		}
	}
	if len(charts) == 0 {
		return nil
	}
	return s.mappedLedgers(func(c *ChartOfAccountsDef) bool { return charts[c] })
}

// MappedLedgers - mapping natijasi yozilişi mumkin bölgan hamma leder, har mapping uçun alohida.
func (s *SchemaRegistry) MappedLedgers() []DerivedLedger {
	return s.mappedLedgers(func(*ChartOfAccountsDef) bool { return true })
}

func (s *SchemaRegistry) mappedLedgers(source func(*ChartOfAccountsDef) bool) []DerivedLedger {
	var out []DerivedLedger
	for _, mn := range sortedKeys(s.ChartsOfAccountsMappings) {
		m := s.ChartsOfAccountsMappings[mn]
		if !source(m.SourceChart()) {
			continue
		}
		for _, ln := range sortedKeys(s.AccountingRegisters) {
			ar := s.AccountingRegisters[ln]
			if ar.Chart() == m.TargetChart() {
				out = append(out, DerivedLedger{Ledger: ar, RecorderType: MappingRecorderType(m.Name)})
			}
		}
	}
	return out
}
