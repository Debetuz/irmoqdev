package posting

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// closingReads - davr yopuvçi hujjat skripti `query.run` bilan öqigan davr orada özgarmadimi (O45, 2026-12-29). Sörov natijasini
// yoziştan keyin qayta solişturib bölmaydi: tranzaksiya öz harakatlarini ham köradi. Şuning uçun birinçi sörovdan oldin
// yopilayotgan davrdagi ötkazilgan hujjatlar va hujjatsiz yozilgan sanali qatorlar izi olinadi va Commit oldidan, sozlamalarning yolğiz qulfi ostida qaytadan
// solişturiladi: har bir ötkaziş şu qulfni Commit'gaça uşlaydi, yaʼni undan keyin davrga heç narsa tuşmaydi.
type closingReads struct {
	reg  *metadata.SchemaRegistry
	in   Input
	seen map[string]storage.PostedStamp // nil - skript sörov bermagan
}

// first - birinçi sörovdan oldin (store - skript öqiydigan Engine). c nil - heç narsa yozilmaydi (debug.go).
func (c *closingReads) first(ctx context.Context, store storage.Engine) error {
	if c == nil || !c.in.Document.ClosesPeriod {
		return nil
	}
	ps, ok := store.(storage.PostedStamper)
	if !ok || c.seen != nil {
		return nil
	}
	seen, err := c.stamps(ctx, ps)
	c.seen = seen
	return err
}

func (c *closingReads) stamps(ctx context.Context, ps storage.PostedStamper) (map[string]storage.PostedStamp, error) {
	out := make(map[string]storage.PostedStamp, len(c.reg.Documents))
	through := storage.ClosedThrough(c.in.Period)
	add := func(what string, q storage.Query, key ...string) error {
		st, err := ps.PostedStamp(ctx, q, key...)
		if err != nil {
			return fmt.Errorf("davr maʼlumotini tekşirişda xato (%s): %w", what, err)
		}
		out[what] = st
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(c.reg.Documents)) {
		where := []storage.Condition{{Column: "posted", Op: storage.OpEq, Value: true}, {Column: "id", Op: storage.OpNeq, Value: c.in.DocumentID}}
		// Keyingi davr hujjatlari hisobga olinmaydi: aks holda band bazada yopiliş tugamasdi. Hisob-kitob yozuvi esa hujjat
		// sanasidan boşqa kunga yozilişi mumkin (registration_period).
		if len(c.reg.Documents[name].PostCalcRegisterDefs()) == 0 {
			where = append(where, storage.Condition{Column: metadata.DocumentDateColumn, Op: storage.OpLte, Value: through})
		}
		if err := add("Document."+name, storage.Query{Table: postgres.DocumentTable(name), Where: where}); err != nil {
			return nil, err
		}
	}
	// Hujjatsiz yoziladigan sanali qatorlar (O49): ular hujjat versiyasini özgartirmaydi. Sanasiz maʼlumot (maʼlumotnoma, davrsiz
	// registr, konstanta) kirmaydi: taqiqlaş sanasi uni yopilgandan keyin ham himoya qilmaydi.
	period := storage.Condition{Column: "period", Op: storage.OpLte, Value: through}
	for _, name := range slices.Sorted(maps.Keys(c.reg.InformationRegisters)) {
		ir := c.reg.InformationRegisters[name]
		if ir.Recorder || !ir.Periodic {
			continue
		}
		key := []string{"period"} // davriy registr qatori faqat qöşiladi: kaliti yetadi
		for _, d := range ir.Dimensions {
			key = append(key, d.Name)
		}
		if err := add("InfoRegister."+name, storage.Query{Table: postgres.InfoRegisterTable(name), Where: []storage.Condition{period}}, key...); err != nil {
			return nil, err
		}
	}
	for _, l := range c.reg.MappedLedgers() {
		if err := add("Ledger."+l.Ledger.Name+" ("+l.RecorderType+")", storage.Query{Table: postgres.LedgerTable(l.Ledger.Name),
			Where: []storage.Condition{{Column: "recorder_type", Op: storage.OpEq, Value: l.RecorderType}, period}}, "id"); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// underLock - sozlamalarning yolğiz qulfi ostidagi tekşiruvlar. Tahrirda (storage.TxEngine) qulf faqat Commit oldidan olinadi,
// ular ham şu paytda bajariladi.
func (c *closingReads) underLock(ctx context.Context, tx storage.Tx) error {
	if !c.in.Document.ClosesPeriod {
		return nil
	}
	if err := c.recheck(ctx, tx); err != nil {
		return err
	}
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return err
	}
	return checkUnposted(ctx, c.reg, rd, c.in)
}

// recheck - özgargan bölsa ErrTxRestart.
func (c *closingReads) recheck(ctx context.Context, tx storage.Tx) error {
	ps, ok := tx.(storage.PostedStamper)
	if !ok || c.seen == nil {
		return nil
	}
	now, err := c.stamps(ctx, ps)
	if err != nil {
		return err
	}
	for name, st := range now {
		if st != c.seen[name] {
			return fmt.Errorf("%w: yopilayotgan davrda %s özgardi", storage.ErrTxRestart, name)
		}
	}
	return nil
}

// checkUnposted - yopilayotgan davrda qayta ötkazilişi kerak, lekin ötkazilmay qolgan hujjat bormi (O58, 2026-12-31). Bor bölsa
// davr usiz hisoblanar, keyin uni ötkazişga yopiq davr töskinlik qilardi. Ketma-ketlik belgisi (storage.CheckSequence) buni
// körmaydi: tiklaş hujjatni navbatga belgisiz qoldiradi. Skriptdan oldin va qulf ostida (underLock) çaqiriladi.
func checkUnposted(ctx context.Context, reg *metadata.SchemaRegistry, store interface {
	Find(ctx context.Context, q storage.Query) ([]storage.Record, error)
}, in Input) error {
	docs, err := storage.AwaitingPost(ctx, store)
	if err != nil || len(docs) == 0 {
		return err
	}
	wait := map[string]map[string]bool{}
	for _, d := range docs {
		if d.ID == in.DocumentID || reg.Documents[d.Doc] == nil { // sxemada yöq tur ötkazilmaydi ham
			continue
		}
		if wait[d.Doc] == nil {
			wait[d.Doc] = map[string]bool{}
		}
		wait[d.Doc][d.ID] = true
	}
	var first *storage.Record
	var at time.Time
	for _, name := range slices.Sorted(maps.Keys(wait)) {
		recs, err := store.Find(ctx, storage.Query{Table: postgres.DocumentTable(name), Where: []storage.Condition{
			{Column: "posted", Op: storage.OpEq, Value: false},
			{Column: "deleted", Op: storage.OpEq, Value: false},
			{Column: metadata.DocumentDateColumn, Op: storage.OpLte, Value: storage.ClosedThrough(in.Period)},
		}})
		if err != nil {
			return fmt.Errorf("navbatdagi hujjatlarni tekşirişda xato (%s): %w", name, err)
		}
		for _, rec := range recs {
			if d, _ := rec.Fields[metadata.DocumentDateColumn].(time.Time); wait[name][rec.ID] && (first == nil || d.Before(at)) {
				rec.Table = name
				first, at = &rec, d
			}
		}
	}
	if first == nil {
		return nil
	}
	number, _ := first.Fields["number"].(string)
	return &storage.UnpostedError{Doc: first.Table, ID: first.ID, Err: fmt.Errorf("%w: %s %s, %s - avval uni ötkazing yoki öçirişga belgilang, keyin davrni yoping",
		storage.ErrUnpostedInPeriod, first.Table, cmp.Or(number, first.ID), at.Format("02.01.2006 15:04"))}
}
