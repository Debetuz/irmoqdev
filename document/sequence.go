package document

import (
	"context"
	"slices"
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
	lastID      string // from paytidagi oxirgi öz harakatimiz: öşa paytda keyin ötkazilgan hujjat ham "keyingi"
}

// MarkSequence - hujjat ötkazildi: undan keyingi hujjatlarning natijasi eskirgan bölsa, ketma-ketlik belgilanadi.
// Xato ötkazişni buzmaydi (faqat belgi).
func MarkSequence(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string) {
	ctx = context.WithoutCancel(ctx) // ötkaziş yozilgan - sahifa yopilsa ham belgi qolmasin
	rows := map[string][]map[string]any{}
	for _, rd := range doc.PostRegisterDefs() {
		if on, _ := rd.SequenceRule(); !on {
			continue
		}
		table := postgres.RegisterTable(rd.Name)
		recs, err := store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
		if err != nil {
			return
		}
		for _, r := range recs {
			rows[table] = append(rows[table], r.Fields)
		}
	}
	markBroken(ctx, store, doc, id, rows, false)
}

// markUnposted - hujjat bekor qilindi, rows - uning öçirilgan harakatlari (jadval -> qatorlar).
func markUnposted(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, rows map[string][]map[string]any) {
	markBroken(context.WithoutCancel(ctx), store, doc, id, rows, true)
}

func markBroken(ctx context.Context, store storage.Engine, doc *metadata.DocumentDef, id string, rows map[string][]map[string]any, removed bool) {
	if doc.ClosesPeriod { // davr yopilişi tannarx ketma-ketligiga taʼsir qilmaydi (B57)
		return
	}
	var from time.Time
	for _, rd := range doc.PostRegisterDefs() {
		checks := seqChecks(rd, rows[postgres.RegisterTable(rd.Name)], removed)
		if len(checks) == 0 || !anyLater(ctx, store, id, checks[0]) {
			continue
		}
		for _, c := range checks {
			if !from.IsZero() && !c.from.Before(from) {
				break // tekşiruvlar sana böyiça saralangan: ertarog'i topilgan
			}
			if hasLater(ctx, store, id, c) {
				from = c.from
				break
			}
		}
	}
	if !from.IsZero() {
		markSequenceFrom(ctx, store, from)
	}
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
		if old, ok := byKey[key]; ok && (old.from.Before(c.from) || old.from.Equal(c.from) && old.lastID >= c.lastID) {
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
		if removed {
			c.lastID = movementID(storage.Record{Fields: f})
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

func hasLater(ctx context.Context, store storage.Engine, id string, c seqCheck) bool {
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
	found := func(cond ...storage.Condition) bool {
		recs, err := store.Find(ctx, storage.Query{Table: c.table, Where: append(slices.Clone(where), cond...), Limit: limit})
		return err == nil && slices.ContainsFunc(recs, func(r storage.Record) bool {
			return !slices.ContainsFunc(empty, func(name string) bool { return r.Fields[name] != nil })
		})
	}
	return found(storage.Condition{Column: "period", Op: storage.OpGt, Value: c.from}) ||
		c.lastID != "" && found(storage.Condition{Column: "period", Op: storage.OpEq, Value: c.from}, storage.Condition{Column: "id", Op: storage.OpGt, Value: c.lastID})
}

// markSequenceFrom - belgini qöyadi; eng erta sana saqlanadi.
func markSequenceFrom(ctx context.Context, store storage.Engine, from time.Time) {
	ss, ok := store.(storage.SettingsStore)
	if !ok {
		return
	}
	cur, _, err := ss.Setting(ctx, storage.SettingSequenceFrom)
	if err != nil {
		return
	}
	if t, err := time.Parse(time.RFC3339Nano, cur); err == nil && !from.Before(t) {
		return
	}
	_ = ss.SetSetting(ctx, storage.SettingSequenceFrom, from.UTC().Format(time.RFC3339Nano))
}
