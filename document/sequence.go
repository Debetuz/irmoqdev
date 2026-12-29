package document

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hujjatlar ketma-ketligi belgisi (storage.SettingSequenceFrom): keyingi hujjatlarning natijasi (FIFO tannarx) eskirgan
// eng erta sana. Faqat natijasi tartibga bog'liq registrlar tekşiriladi (metadata.RegisterDef.SequenceRule, 0.58):
// kassa, qarz va provodka qoldig'i yig'indi, unga orqa sanali hujjat taʼsir qilmaydi.

// seqCheck - bitta savol: shu kalitda from'dan keyin boşqa hujjat harakati bormi.
type seqCheck struct {
	table       string
	dims        map[string]any
	expenseOnly bool
	from        time.Time
}

// MarkSequence - hujjat ötkazildi: undan keyingi hujjatlarning natijasi eskirgan bölsa, ketma-ketlik belgilanadi.
// Xato ötkazişni buzmaydi (faqat belgi).
func MarkSequence(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string) {
	ctx = context.WithoutCancel(ctx) // ötkaziş yozilgan - sahifa yopilsa ham belgi qolmasin
	if rows, ok := movementRows(ctx, store, doc, id); ok {
		markBroken(ctx, store, doc, id, rows, nil)
	}
}

// movementRows - hujjatning tartibga boğliq registrlardagi harakatlari (jadval -> qatorlar).
func movementRows(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string) (map[string][]map[string]any, bool) {
	rows := map[string][]map[string]any{}
	for _, rd := range doc.PostRegisterDefs() {
		if on, _ := rd.SequenceRule(); !on {
			continue
		}
		table := postgres.RegisterTable(rd.Name)
		recs, err := store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
		if err != nil {
			return nil, false
		}
		for _, r := range recs {
			rows[table] = append(rows[table], r.Fields)
		}
	}
	return rows, true
}

// LaterKeys - ötkazilgan hujjatdan keyin eskirgan guruhlar, skip aytganlarisiz: qayta ötkazilgan hujjat navbatga kirmagan
// guruhga yozib yuborgan bölsa, u yerdagi keyingi hujjatlar eskiradi (api/repostscope.go).
func LaterKeys(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, skip func(storage.SequenceKey) bool) []storage.SequenceKey {
	rows, ok := movementRows(ctx, store, doc, id)
	if !ok {
		return nil
	}
	return brokenKeys(ctx, store, doc, id, rows, nil, skip)
}

// markUnposted - hujjat bekor qilindi, rows - uning öçirilgan harakatlari (jadval -> qatorlar), seq - örni (ownSeq).
func markUnposted(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, rows map[string][]map[string]any, seq string) {
	markBroken(context.WithoutCancel(ctx), store, doc, id, rows, &seq)
}

func markBroken(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, rows map[string][]map[string]any, removed *string) {
	_ = storage.AddSequence(ctx, store, brokenKeys(ctx, store, doc, id, rows, removed, nil))
}

// brokenKeys - natijasi eskirgan guruhlar (metadata.RegisterDef.SequenceBy), har biri eng erta sanasi bilan. Hammasi
// aytiladi, faqat birinçisi emas: aytilmagan guruh qayta ötkazilmay qolardi. removed - harakatlar öçirilgan, qiymati - hujjat
// örni (ownSeq): bazadan endi öqib bölmaydi.
func brokenKeys(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, rows map[string][]map[string]any, removed *string, skip func(storage.SequenceKey) bool) []storage.SequenceKey {
	if doc.ClosesPeriod { // davr yopilişi tannarx ketma-ketligiga taʼsir qilmaydi (B57)
		return nil
	}
	var out []storage.SequenceKey
	own := sync.OnceValue(func() string {
		if removed != nil {
			return *removed
		}
		return ownSeq(ctx, store, doc, id)
	})
	others := map[string]string{} // boşqa hujjat -> uning örni: bir neçta guruhda uçrasa bir marta öqiladi
	for _, rd := range doc.PostRegisterDefs() {
		place := func(movement storage.Record) string {
			other, _ := movement.Fields["recorder_id"].(string)
			seq, known := others[other]
			if !known {
				name, _ := movement.Fields["recorder_type"].(string)
				if d := rd.Recorder(name); d != nil {
					seq = ownSeq(ctx, store, d, other)
				}
				others[other] = seq
			}
			return seq
		}
		checks := seqChecks(rd, rows[postgres.RegisterTable(rd.Name)], removed != nil)
		if skip != nil {
			checks = slices.DeleteFunc(checks, func(c seqCheck) bool { return skip(checkKey(rd, c)) })
		}
		if len(checks) == 0 || !anyLater(ctx, store, id, checks[0]) {
			continue
		}
		found := map[string]bool{}
		for _, c := range checks { // sana böyiça saralangan: guruhning birinçi topilgani - eng ertasi
			k := checkKey(rd, c)
			if key := k.ID(); !found[key] && hasLater(ctx, store, id, c, own, place) {
				found[key] = true
				out = append(out, k)
			}
		}
	}
	return out
}

// ownSeq - hujjatning bir xil sanadagi örni: birinçi harakat raqami, qayta ötkaziş navbatidagi kabi hamma registrlari böyiça
// (api/repost.go, collectRows). Böş - öqib bölmadi: şu sanadagi hamma hujjat "keyingi" deb olinadi.
func ownSeq(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string) string {
	first := ""
	var tables []string
	for _, rd := range doc.PostRegisterDefs() {
		tables = append(tables, postgres.RegisterTable(rd.Name))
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
		recs, err := store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
		if err != nil {
			return ""
		}
		for _, r := range recs {
			first = firstID(first, movementID(r))
		}
	}
	return first
}

// firstID - ikki raqamning kiçigi; böşi hisobga olinmaydi.
func firstID(a, b string) string {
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

// anyLater - registrda umuman keyingi harakat bormi: odatdagi (oxirgi sanali) hujjat uçun har qatorga sörov ketmaydi.
func anyLater(ctx context.Context, store storage.Engine, id string, first seqCheck) bool {
	where := []storage.Condition{{Column: "recorder_id", Op: storage.OpNeq, Value: id}, {Column: "period", Op: storage.OpGte, Value: first.from}}
	recs, err := store.Find(ctx, storage.Query{Table: first.table, Where: where, Limit: 1})
	return err == nil && len(recs) > 0
}

// hasLater - c kalitida keyingi hujjat harakati: sanasi keyin yoki sanasi bir xil, lekin örni own'dan (şu hujjatning örni)
// keyin. Bir xil sanada ham soliştiriladi: raqam harakat yozilişidan OLDIN beriladi, orada boşqa hujjat ötib ulguradi.
// place - harakat egasining örni (ownSeq): bir paytda ötgan ikki hujjatning raqamlari aralaşadi, şuning uçun harakatning öz
// raqami yetarli emas - navbatda oldin turgan hujjat ham "keyingi" bölib körinardi (O38).
func hasLater(ctx context.Context, store storage.Engine, id string, c seqCheck, own func() string, place func(storage.Record) string) bool {
	where := []storage.Condition{{Column: "recorder_id", Op: storage.OpNeq, Value: id}}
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
	find := func(cond ...storage.Condition) (storage.Record, bool) {
		recs, err := store.Find(ctx, storage.Query{Table: c.table, Where: append(slices.Clone(where), cond...), Limit: limit})
		if err != nil {
			return storage.Record{}, false
		}
		i := slices.IndexFunc(recs, func(r storage.Record) bool {
			return !slices.ContainsFunc(empty, func(name string) bool { return r.Fields[name] != nil })
		})
		if i < 0 {
			return storage.Record{}, false
		}
		return recs[i], true
	}
	if _, ok := find(storage.Condition{Column: "period", Op: storage.OpGt, Value: c.from}); ok {
		return true
	}
	same := []storage.Condition{{Column: "period", Op: storage.OpEq, Value: c.from}}
	if _, ok := find(same...); !ok {
		return false
	}
	if own() == "" {
		return true
	}
	same = append(same, storage.Condition{Column: "id", Op: storage.OpGt, Value: own()})
	for {
		m, ok := find(same...)
		if !ok {
			return false
		}
		if p := place(m); p == "" || p > own() {
			return true
		}
		same = append(same, storage.Condition{Column: "recorder_id", Op: storage.OpNeq, Value: m.Fields["recorder_id"]}) // u oldin turadi
	}
}
