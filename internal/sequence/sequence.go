// Package sequence - hujjatlar ketma-ketligi belgisi (storage.SettingSequenceFrom) qaysi guruhlarga qöyilişini topadi: keyingi
// hujjatlarning natijasi (FIFO tannarx) eskirgan eng erta sana. Belgini ötkaziş (posting) va bekor qiliş (document) öz
// tranzaksiyasida yozadi (storage.LockSettings), şuning uçun bu paket ikkalasidan alohida.
//
// Faqat natijasi tartibga bog'liq registrlar tekşiriladi (metadata.RegisterDef.SequenceRule, 0.58): kassa, qarz va provodka
// qoldig'i yig'indi, unga orqa sanali hujjat taʼsir qilmaydi.
package sequence

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Finder - storage.Engine yoki oçiq tranzaksiya (storage.ReaderOf). Öqiş xatosi yutilmaydi: aytilmagan guruh eskirgan tannarx
// bilan jimgina qolardi.
type Finder interface {
	Find(ctx context.Context, q storage.Query) ([]storage.Record, error)
}

// seqCheck - bitta savol: shu kalitda from'dan keyin boşqa hujjat harakati bormi.
type seqCheck struct {
	table       string
	dims        map[string]any
	expenseOnly bool
	from        time.Time
}

// Needed - hujjat tartibga boğliq registrga yozadimi.
func Needed(doc *metadata.DocumentDef) bool {
	return !doc.ClosesPeriod && slices.ContainsFunc(doc.PostRegisterDefs(), func(r *metadata.RegisterDef) bool {
		on, _ := r.SequenceRule()
		return on
	})
}

// Posted - ötkazilgan hujjatdan keyin eskirgan guruhlar. skip (nil bölişi mumkin) aytganlari kirmaydi: qayta ötkaziş
// navbatidagi guruhni navbatning özi davom ettiradi (api/repostscope.go).
func Posted(ctx context.Context, rd Finder, doc *metadata.DocumentDef, id string, skip func(storage.SequenceKey) bool) ([]storage.SequenceKey, error) {
	rows := map[string][]map[string]any{}
	for _, r := range doc.PostRegisterDefs() {
		if on, _ := r.SequenceRule(); !on {
			continue
		}
		table := postgres.RegisterTable(r.Name)
		recs, err := byRecorder(ctx, rd, table, id)
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			rows[table] = append(rows[table], rec.Fields)
		}
	}
	return broken(ctx, rd, doc, id, rows, nil, skip)
}

// Unposted - hujjat bekor qilingandan keyin eskirgan guruhlar. rows - uning öçirilgan harakatlari (jadval -> qatorlar), place -
// örni (eng kiçik harakat raqami, FirstID): bazadan endi öqib bölmaydi.
func Unposted(ctx context.Context, rd Finder, doc *metadata.DocumentDef, id string, rows map[string][]map[string]any, place string) ([]storage.SequenceKey, error) {
	return broken(ctx, rd, doc, id, rows, &place, nil)
}

func byRecorder(ctx context.Context, rd Finder, table, id string) ([]storage.Record, error) {
	return rd.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
}

// broken - natijasi eskirgan guruhlar (metadata.RegisterDef.SequenceBy), har biri eng erta sanasi bilan. Hammasi aytiladi, faqat
// birinçisi emas: aytilmagan guruh qayta ötkazilmay qolardi. removed - harakatlar öçirilgan, qiymati - hujjat örni.
func broken(ctx context.Context, rd Finder, doc *metadata.DocumentDef, id string, rows map[string][]map[string]any, removed *string, skip func(storage.SequenceKey) bool) ([]storage.SequenceKey, error) {
	if doc.ClosesPeriod { // davr yopilişi tannarx ketma-ketligiga taʼsir qilmaydi (B57)
		return nil, nil
	}
	s := search{ctx: ctx, rd: rd, id: id, others: map[string]string{}}
	s.own = sync.OnceValues(func() (string, error) {
		if removed != nil {
			return *removed, nil
		}
		return placeOf(ctx, rd, doc, id)
	})
	var out []storage.SequenceKey
	for _, r := range doc.PostRegisterDefs() {
		checks := seqChecks(r, rows[postgres.RegisterTable(r.Name)], removed != nil)
		if skip != nil {
			checks = slices.DeleteFunc(checks, func(c seqCheck) bool { return skip(checkKey(r, c)) })
		}
		if len(checks) == 0 {
			continue
		}
		if later, err := s.anyLater(checks[0]); err != nil {
			return nil, err
		} else if !later {
			continue
		}
		found := map[string]bool{}
		for _, c := range checks { // sana böyiça saralangan: guruhning birinçi topilgani - eng ertasi
			k := checkKey(r, c)
			key := k.ID()
			if found[key] {
				continue
			}
			later, err := s.hasLater(r, c)
			if err != nil {
				return nil, err
			}
			if later {
				found[key] = true
				out = append(out, k)
			}
		}
	}
	return out, nil
}

// placeOf - hujjatning bir xil sanadagi örni: birinçi harakat raqami, qayta ötkaziş navbatidagi kabi hamma registrlari böyiça
// (api/repost.go, collectRows). Böş - harakati yöq: şu sanadagi hamma hujjat "keyingi" deb olinadi.
func placeOf(ctx context.Context, rd Finder, doc *metadata.DocumentDef, id string) (string, error) {
	first := ""
	var tables []string
	for _, r := range doc.PostRegisterDefs() {
		tables = append(tables, postgres.RegisterTable(r.Name))
	}
	for _, ld := range doc.PostLedgerDefs() {
		tables = append(tables, postgres.LedgerTable(ld.Name))
	}
	for _, ir := range doc.PostInfoRegisterDefs() {
		if ir.Periodic {
			tables = append(tables, postgres.InfoRegisterTable(ir.Name))
		}
	}
	for _, table := range tables {
		recs, err := byRecorder(ctx, rd, table, id)
		if err != nil {
			return "", err
		}
		for _, r := range recs {
			first = FirstID(first, MovementID(r))
		}
	}
	return first, nil
}

// MovementID - harakat (provodka) qatorining id'si kichik harfda: o'tkazish paytida UUIDv7 bilan yaratiladi, shuning
// uchun bir xil davrdagi harakatlar orasida o'tkazish tartibini beradi (bekor qilish sharti, 2026-12-19).
func MovementID(r storage.Record) string {
	id := r.ID
	if id == "" {
		if v, ok := r.Fields["id"]; ok && v != nil {
			id = fmt.Sprint(v)
		}
	}
	return strings.ToLower(id)
}

// FirstID - ikki raqamning kiçigi; böşi hisobga olinmaydi.
func FirstID(a, b string) string {
	if a == "" || b != "" && b < a {
		return b
	}
	return a
}

func checkKey(rd *metadata.RegisterDef, c seqCheck) storage.SequenceKey {
	return storage.SequenceKey{Register: rd.Name, Dims: rd.SequenceDims(c.dims), From: c.from}
}

// seqChecks - harakatlardan takrorsiz tekşiruvlar, eng erta sana birinçi. Kalit - `lock_by` guruhi: orqa sanali kirim
// yangi partiya oçadi, keyingi sotuv esa boşqa partiyadan olgan bölişi mumkin. Istisno - bekor qilingan kirim: keyingi
// sotuv şu partiyaning özidan olmagan bölsa, natijasi özgarmaydi. Orqa sanali çiqim uçun qöşimça savol: olgan partiyasiga
// keyin kirim bölganmi, yaʼni öşa sanada hali yöq tovar (yoki keyingi narx) olinganmi - oy yopişdan oldin bilinsin.
func seqChecks(rd *metadata.RegisterDef, rows []map[string]any, removed bool) []seqCheck {
	on, expenseOnly := rd.SequenceRule()
	if !on {
		return nil
	}
	byKey := map[string]seqCheck{}
	add := func(c seqCheck) {
		key := storage.BalanceKey{Dims: c.dims}.Hash()
		if c.expenseOnly {
			key += "|expense"
		}
		if old, ok := byKey[key]; ok && !c.from.Before(old.from) {
			return
		}
		byKey[key] = c
	}
	for _, f := range rows {
		at, ok := f["period"].(time.Time)
		if !ok {
			continue
		}
		all := make(map[string]any, len(rd.Dimensions))
		for _, d := range rd.Dimensions {
			all[d.Name] = f[d.Name]
		}
		c := seqCheck{table: postgres.RegisterTable(rd.Name), dims: rd.LockKeyDims(all), expenseOnly: expenseOnly, from: at}
		kind, _ := f["movement_kind"].(string)
		if removed && expenseOnly && kind != "expense" {
			c.dims = all
		}
		add(c)
		if !removed && expenseOnly && kind == "expense" {
			c.dims, c.expenseOnly = all, false
			add(c)
		}
	}
	out := make([]seqCheck, 0, len(byKey))
	for _, c := range byKey {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b seqCheck) int { return a.from.Compare(b.from) })
	return out
}

// search - bitta hujjat uçun keyingi harakatlarni qidiriş.
type search struct {
	ctx    context.Context
	rd     Finder
	id     string
	own    func() (string, error) // hujjatning örni
	others map[string]string      // boşqa hujjat -> uning örni: bir neçta guruhda uçrasa bir marta öqiladi
}

// other - harakat egasining örni; böş - uning turi sxemada yöq.
func (s *search) other(rd *metadata.RegisterDef, movement storage.Record) (string, error) {
	id, _ := movement.Fields["recorder_id"].(string)
	place, known := s.others[id]
	if !known {
		name, _ := movement.Fields["recorder_type"].(string)
		if d := rd.Recorder(name); d != nil {
			var err error
			if place, err = placeOf(s.ctx, s.rd, d, id); err != nil {
				return "", err
			}
		}
		s.others[id] = place
	}
	return place, nil
}

// anyLater - registrda umuman keyingi harakat bormi: odatdagi (oxirgi sanali) hujjat uçun har qatorga sörov ketmaydi.
func (s *search) anyLater(first seqCheck) (bool, error) {
	where := []storage.Condition{{Column: "recorder_id", Op: storage.OpNeq, Value: s.id}, {Column: "period", Op: storage.OpGte, Value: first.from}}
	recs, err := s.rd.Find(s.ctx, storage.Query{Table: first.table, Where: where, Limit: 1})
	return len(recs) > 0, err
}

// hasLater - c kalitida keyingi hujjat harakati: sanasi keyin yoki sanasi bir xil, lekin örni şu hujjatnikidan keyin. Bir xil
// sanada ham soliştiriladi: raqam harakat yozilişidan OLDIN beriladi, orada boşqa hujjat ötib ulguradi. Harakatning öz raqami
// yetarli emas, egasining örni (other) kerak: bir paytda ötgan ikki hujjatning raqamlari aralaşadi va navbatda oldin turgan
// hujjat ham "keyingi" bölib körinardi (O38).
func (s *search) hasLater(rd *metadata.RegisterDef, c seqCheck) (bool, error) {
	where := []storage.Condition{{Column: "recorder_id", Op: storage.OpNeq, Value: s.id}}
	if c.expenseOnly {
		where = append(where, storage.Condition{Column: "movement_kind", Op: storage.OpEq, Value: "expense"})
	}
	var empty []string // ixtiyoriy ölçov böş: SQL'da `= NULL` hamişa yolg'on, şuning uçun Go'da soliştiriladi
	for name, v := range c.dims {
		if v == nil {
			empty = append(empty, name)
			continue
		}
		where = append(where, storage.Condition{Column: name, Op: storage.OpEq, Value: v})
	}
	limit := 1
	if len(empty) > 0 {
		limit = 0
	}
	find := func(cond ...storage.Condition) (storage.Record, bool, error) {
		recs, err := s.rd.Find(s.ctx, storage.Query{Table: c.table, Where: append(slices.Clone(where), cond...), Limit: limit})
		if err != nil {
			return storage.Record{}, false, err
		}
		i := slices.IndexFunc(recs, func(r storage.Record) bool {
			return !slices.ContainsFunc(empty, func(name string) bool { return r.Fields[name] != nil })
		})
		if i < 0 {
			return storage.Record{}, false, nil
		}
		return recs[i], true, nil
	}
	if _, ok, err := find(storage.Condition{Column: "period", Op: storage.OpGt, Value: c.from}); ok || err != nil {
		return ok, err
	}
	same := []storage.Condition{{Column: "period", Op: storage.OpEq, Value: c.from}}
	if _, ok, err := find(same...); !ok || err != nil {
		return false, err
	}
	own, err := s.own()
	if own == "" || err != nil {
		return err == nil, err
	}
	same = append(same, storage.Condition{Column: "id", Op: storage.OpGt, Value: own})
	for {
		m, ok, err := find(same...)
		if !ok || err != nil {
			return false, err
		}
		if p, err := s.other(rd, m); err != nil {
			return false, err
		} else if p == "" || p > own {
			return true, nil
		}
		same = append(same, storage.Condition{Column: "recorder_id", Op: storage.OpNeq, Value: m.Fields["recorder_id"]}) // u oldin turadi
	}
}
