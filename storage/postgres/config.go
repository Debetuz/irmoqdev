package postgres

import (
	"maps"

	"github.com/Debetuz/irmoqdev/storage"
)

// totalsConfig - ConfigureTotals natijasi (tekşiruv M11, 2026-12-20). Yangi qiymat töliq quriladi, keyin bitta atomik
// yozuv bilan almaştiriladi: Konfigurator "▶" uni işlayotgan server ustida çaqiradi, avval esa xaritalar boşqa
// gorutinalar öqib turganda bittalab qayta yozilardi (maʼlumot poygasi, yarim sozlangan holat).
type totalsConfig struct {
	totals       map[string]*pgTotals       // register jadvali nomi -> jamlanma
	ledgerTotals map[string]*pgLedgerTotals // ledger jadvali nomi -> jamlanma
	totalsOff    []totalsOff                // jamlanmasi YOQILMAGAN registr/lederlar (clearDisabledTotals, totals_off.go)
	audited      map[string]bool            // audit_trail yoqilgan maʼlumot registri jadvallari (audit.go)
	history      *storage.HistoryIndex      // `history: true` obyektlar (history.go); nil - hech qayerda yöq
}

var noTotalsConfig = &totalsConfig{}

// readTotals, readLedger - qoldiqni öqiş uçun jamlanma; nil - yoqilmagan yoki hali qurilmagan (harakatlardan hisoblanadi).
func (c *totalsConfig) readTotals(table string) *pgTotals {
	if tt := c.totals[table]; tt != nil && tt.state.Readable() {
		return tt
	}
	return nil
}

func (c *totalsConfig) readLedger(table string) *pgLedgerTotals {
	if lt := c.ledgerTotals[table]; lt != nil && lt.state.Readable() {
		return lt
	}
	return nil
}

// steady - jamlanmaga tayanadigan öqiş. Sozlama şu orada almaşgan bölsa (Konfigurator "▶"), öqiş yangisi bilan takrorlanadi:
// eski sozlama tanlagan jadval sörov yetib borguniça böşatilgan bölişi mumkin (qoldiq böş çiqardi). Jadval faqat sozlama
// almaşgandan KEYIN böşatiladi, demak öqişdan keyin ham özgarmagan sozlama jadvalning butunligini bildiradi.
func steady[T any](e *Engine, read func(c *totalsConfig) (T, error)) (T, error) {
	for {
		c := e.cfg()
		out, err := read(c)
		if err != nil || e.cfg() == c {
			return out, err
		}
	}
}

// writer - table harakatlari bilan birga yangilanadigan jamlanma; nil - yöq. behind - jamlanma yoqilgan, lekin hali qurilmagan:
// yozuvçi şu jadvalga "eskirgan" belgisini qöyadi (markBehind). Harakat jadvalining qulfi olingandan KEYIN çaqiriladi: jamlanmani
// quriş şu qulfni kutadi, yaʼni yozuvçi yo undan oldin (harakatini quriş hisoblaydi), yo keyin.
func (c *totalsConfig) writer(table string) (w recordsApplier, behind string) {
	if tt := c.totals[table]; tt != nil {
		if !tt.state.Writable() {
			return nil, tt.totalsTable
		}
		return tt, ""
	}
	if lt := c.ledgerTotals[table]; lt != nil {
		if !lt.state.Writable() {
			return nil, lt.totalsTable
		}
		return lt, ""
	}
	return nil, ""
}

// suspendTotals - tables harakatlarining jamlanmasi qayta qurilguniça işlatilmaydi: qoldiq harakatlardan hisoblanadi. Migratsiya
// Commit'idan oldin, tables yolğiz qulflanganda çaqiriladi: yangi aniqlikda saqlangan harakatga eski aniqlikdagi delta tuşmaydi.
func (e *Engine) suspendTotals(tables map[string]bool) {
	old := e.cfg()
	c := *old
	c.totals, c.ledgerTotals = maps.Clone(old.totals), maps.Clone(old.ledgerTotals)
	for t := range tables {
		if tt := c.totals[t]; tt != nil {
			next := *tt
			next.state = storage.NewTotalsState(true)
			c.totals[t] = &next
		}
		if lt := c.ledgerTotals[t]; lt != nil {
			next := *lt
			next.state = storage.NewTotalsState(true)
			c.ledgerTotals[t] = &next
		}
	}
	e.conf.Store(&c)
}

// totalsState - yangi sozlamadagi jamlanmaning holati. Işga tuşişda (prev yöq) SyncTotals jadvalning öziga qarab hal
// qiladi; işlab turganda esa oldingi sozlamada yöq bölgan jamlanma qurilmagan hisoblanadi.
func (c *totalsConfig) totalsState(table string) *storage.TotalsState {
	switch {
	case c == nil:
		return storage.NewTotalsState(false)
	case c.totals[table] != nil:
		return c.totals[table].state
	case c.ledgerTotals[table] != nil:
		return c.ledgerTotals[table].state
	}
	return storage.NewTotalsState(true)
}

// cfg - joriy sozlamalar (ConfigureTotals çaqirilmagan bölsa böş).
func (e *Engine) cfg() *totalsConfig {
	if c := e.conf.Load(); c != nil {
		return c
	}
	return noTotalsConfig
}
