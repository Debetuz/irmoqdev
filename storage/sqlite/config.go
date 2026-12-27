package sqlite

import (
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// totalsConfig - ConfigureTotals natijasi (tekşiruv M11, 2026-12-20). Yangi qiymat töliq quriladi, keyin bitta atomik
// yozuv bilan almaştiriladi: Konfigurator "▶" uni işlayotgan server ustida çaqiradi, avval esa xaritalar boşqa
// gorutinalar öqib turganda bittalab qayta yozilardi (maʼlumot poygasi, yarim sozlangan holat).
type totalsConfig struct {
	totals       map[string]*sqlTotals       // register jadvali nomi -> jamlanma
	ledgerTotals map[string]*sqlLedgerTotals // ledger jadvali nomi -> jamlanma
	totalsOff    []string                    // jamlanmasi YOQILMAGAN registr/leder jamlanma jadvallari (clearDisabledTotals, totals_off.go)
	audited      map[string]bool             // audit_trail yoqilgan maʼlumot registri jadvallari (audit.go)
	history      *storage.HistoryIndex       // `history: true` obyektlar (history.go); nil - hech qayerda yöq

	// dimTypes - registr jadvali -> ölçov -> turi: ustun taʼrifida UUID ham, matn ham TEXT.
	dimTypes map[string]map[string]metadata.DataType
}

var noTotalsConfig = &totalsConfig{}

// cfg - joriy sozlamalar (ConfigureTotals çaqirilmagan bölsa böş).
func (e *Engine) cfg() *totalsConfig {
	if c := e.conf.Load(); c != nil {
		return c
	}
	return noTotalsConfig
}
