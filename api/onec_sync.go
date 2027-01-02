package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/onec"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ma'lumotnomani 1C bilan sinxronlash (2026-12-07, docs/onec_bux_reja_2026-12-06.md, 3-bosqich).
//
// POST /api/v1/catalogs/{name}/onec-sync {dry_run?}: e'lon (metadata.OneCSyncDef) bo'yicha 1C OData'dan
// hamma elementlar o'qiladi, IRMOQ elementlari bilan moslanadi (avval onec.key = Ref_Key, keyin match),
// havola qilinadigan ma'lumotnomalar (onec:) AVVAL sinxronlanadi va hammasi BITTA tranzaksiyada yoziladi.
// Faqat o'qish: 1C'ga hech narsa yozilmaydi. 1C'da o'chirishga belgilangan element IRMOQ'da ham belgilanadi
// (jismonan o'chirilmaydi); 1C'da yo'q bo'lib qolgan IRMOQ elementiga tegilmaydi.
//
// before_write skripti chaqirilmaydi: sinxronlash - sxemada e'lon qilingan mexanizm (ishlov va HTTP servis
// kabi), qiymatlar turi, uzunligi, pattern va noyob indekslar esa tekshiriladi.

const (
	onecSyncSkipList = 100 // hisobotdagi o'tkazib yuborilganlar ro'yxati chegarasi (soni - to'liq)
	onecEmptyGUID    = "00000000-0000-0000-0000-000000000000"
)

type onecSyncNote struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type onecSyncReport struct {
	Catalog       string         `json:"catalog"`
	Object        string         `json:"object"`
	Read          int            `json:"read"`
	Created       int            `json:"created"`
	Updated       int            `json:"updated"`
	Unchanged     int            `json:"unchanged"`
	Marked        int            `json:"marked"` // o'chirish belgisi o'zgargan (updated ichida)
	SkippedCount  int            `json:"skipped_count"`
	Skipped       []onecSyncNote `json:"skipped"`
	WarningsCount int            `json:"warnings_count"`
	Warnings      []onecSyncNote `json:"warnings"`
}

func (rp *onecSyncReport) skip(key, title, reason string) {
	rp.SkippedCount++
	if len(rp.Skipped) < onecSyncSkipList {
		rp.Skipped = append(rp.Skipped, onecSyncNote{Key: key, Title: title, Reason: reason})
	}
}

func (rp *onecSyncReport) warn(key, title, reason string) {
	rp.WarningsCount++
	if len(rp.Warnings) < onecSyncSkipList {
		rp.Warnings = append(rp.Warnings, onecSyncNote{Key: key, Title: title, Reason: reason})
	}
}

// onecSyncRun - bitta sinxronlash: 1C GUID -> IRMOQ id (shu ishga tushirishda yaratiladiganlari bilan),
// yoziladigan yozuvlar va hisobot.
type onecSyncRun struct {
	ids     map[string]map[string]string // ma'lumotnoma -> 1C GUID (kichik harf) -> IRMOQ id
	creates []storage.Record
	updates []storage.Record
	reports []*onecSyncReport
	// Faqat tanlangan elementlar (2026-12-07, 1C'dan to'ldirishda topilmagan elementlarni yaratish):
	// only[ma'lumotnoma] != nil bo'lsa butun ro'yxat emas, faqat shu GUID'lar (rows - oldindan o'qilgan),
	// preset - yangi element uchun oldindan berilgan id (hujjat qoralamasidagi id saqlansin).
	only   map[string]map[string]bool
	rows   map[string][]map[string]any
	preset map[string]map[string]string
}

// onecSelect - 1C'dan o'qiladigan xossalar.
func onecSelect(d *metadata.OneCSyncDef) []string {
	sel := []string{"Ref_Key", "DeletionMark"}
	if d.Groups {
		sel = append(sel, "IsFolder", "Parent_Key")
	}
	for _, m := range d.Fields {
		if !containsStr(sel, m.Prop) {
			sel = append(sel, m.Prop)
		}
	}
	return sel
}

func (s *Server) handleCatalogOneCSync(w http.ResponseWriter, r *http.Request) {
	cat, err := s.lookupCatalog(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if cat.OneC == nil {
		writeError(w, fmt.Errorf("Catalog.%s: sxemada onec: (1C bilan sinxronlash) e'lon qilinmagan", cat.Name))
		return
	}
	var req struct {
		DryRun bool `json:"dry_run"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, err)
			return
		}
	}
	p := principalOf(r)
	if p.restricted() {
		writeRowForbidden(w, fmt.Errorf("1C bilan sinxronlash qator cheklovi bor foydalanuvchiga ochilmaydi"))
		return
	}
	order := s.reg().OneCSyncOrder(cat.Name)
	for _, n := range order {
		if p != nil && !p.Admin && !p.can(metadata.PermCatalogs, n, metadata.ActionWrite) {
			writeRowForbidden(w, fmt.Errorf("Catalog.%s ga yozish huquqi yo'q (u %s bilan birga sinxronlanadi)", n, cat.Name))
			return
		}
	}
	run := &onecSyncRun{ids: map[string]map[string]string{}}
	for _, n := range order {
		c, _ := s.reg().Catalog(n)
		if err := s.onecSyncCatalog(r.Context(), c, run); err != nil {
			writeError(w, err)
			return
		}
	}
	if !req.DryRun && (len(run.creates) > 0 || len(run.updates) > 0) {
		if err := s.writeAllCtx(r.Context(), run.creates, run.updates); err != nil {
			writeError(w, fmt.Errorf("1C sinxronlash: yozishda xato (hech narsa yozilmadi): %w", err))
			return
		}
		for _, rp := range run.reports {
			if rp.Created+rp.Updated > 0 {
				s.publishChange("catalog", rp.Catalog, "", "onec-sync", clientOf(r))
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dry_run": req.DryRun, "catalogs": run.reports})
}

// onecSyncCatalog - bitta ma'lumotnoma: 1C'dan o'qish, moslash, yozuvlarni run'ga qo'shish.
func (s *Server) onecSyncCatalog(ctx context.Context, cat *metadata.CatalogDef, run *onecSyncRun) error {
	d := cat.OneC
	rp := &onecSyncReport{Catalog: cat.Name, Object: d.Object, Skipped: []onecSyncNote{}, Warnings: []onecSyncNote{}}
	run.reports = append(run.reports, rp)
	ids := map[string]string{}
	run.ids[cat.Name] = ids

	cl, err := s.oneCClient(ctx, d.Source)
	if err != nil {
		return err
	}
	only := run.only[cat.Name]
	var rows []map[string]any
	if only != nil {
		rows = run.rows[cat.Name]
	} else {
		rows, err = cl.List(ctx, d.Object, onec.ListOptions{Filter: d.Filter, Select: strings.Join(onecSelect(d), ","), All: true})
		if err != nil {
			return fmt.Errorf("Catalog.%s: 1C'dan o'qib bo'lmadi: %w", cat.Name, err)
		}
	}
	rp.Read = len(rows)

	table := postgres.CatalogTable(cat.Name)
	existing, err := s.Store.Find(ctx, storage.Query{Table: table})
	if err != nil {
		return err
	}
	byID := map[string]storage.Record{}
	byKey := map[string]string{}
	byMatch := map[string]map[string][]string{} // maydon -> qiymat -> onec_id bo'sh elementlar
	for _, rec := range existing {
		byID[rec.ID] = rec
		if k := strings.ToLower(asString(rec.Fields[d.Key])); k != "" {
			byKey[k] = rec.ID
			continue
		}
		for _, mf := range d.Match {
			if v := strings.TrimSpace(asString(rec.Fields[mf])); v != "" {
				if byMatch[mf] == nil {
					byMatch[mf] = map[string][]string{}
				}
				byMatch[mf][strings.ToLower(v)] = append(byMatch[mf][strings.ToLower(v)], rec.ID)
			}
		}
	}

	if only != nil { // mavjud elementlar havolalar uchun ham kerak (butun ro'yxat o'qilmagan)
		for guid, id := range byKey {
			ids[guid] = id
		}
	}

	label := metadata.CatalogLabelField(cat.Attributes)
	titleOf := func(row map[string]any) string {
		if m, ok := d.OneCField(label); ok {
			return asString(row[m.Prop])
		}
		return asString(row["Description"])
	}

	// 1-o'tish: har 1C elementiga IRMOQ id (mavjud yoki yangi) - havolalar va guruhlar shu bo'yicha topiladi.
	type planned struct {
		row   map[string]any
		guid  string
		id    string
		isNew bool
	}
	var plan []planned
	bound := map[string]bool{}
	for _, row := range rows {
		guid := strings.ToLower(asString(row["Ref_Key"]))
		if !uuidRe.MatchString(guid) {
			rp.skip(guid, titleOf(row), "1C Ref_Key GUID emas")
			continue
		}
		id, found := byKey[guid]
		if !found {
			for _, mf := range d.Match {
				m, _ := d.OneCField(mf)
				v := strings.ToLower(strings.TrimSpace(asString(row[m.Prop])))
				if v == "" {
					continue
				}
				var free []string
				for _, cand := range byMatch[mf][v] {
					if !bound[cand] {
						free = append(free, cand)
					}
				}
				if len(free) == 1 {
					id, found = free[0], true
					break
				}
				if len(free) > 1 {
					rp.warn(guid, titleOf(row), fmt.Sprintf("%s = %q bo'yicha %d ta element topildi - biriktirilmadi", mf, v, len(free)))
				}
			}
		}
		deleted, _ := row["DeletionMark"].(bool)
		if !found && deleted {
			rp.skip(guid, titleOf(row), "1C'da o'chirishga belgilangan (IRMOQ'da yo'q - yaratilmaydi)")
			continue
		}
		isNew := !found
		if isNew {
			if p := run.preset[cat.Name][guid]; p != "" {
				id = p
			} else {
				u, err := uuid.NewV7()
				if err != nil {
					return err
				}
				id = u.String()
			}
		}
		bound[id] = true
		ids[guid] = id
		plan = append(plan, planned{row: row, guid: guid, id: id, isNew: isNew})
	}

	// Noyob indekslar: qiymat -> egasi (id). Bo'sh qiymat cheklanmaydi (B66 indeksi kabi).
	type uniq struct {
		fields []string
		owner  map[string]string
	}
	var uniqs []*uniq
	for _, ix := range cat.Indexes {
		if !ix.Unique || (len(ix.Fields) == 1 && ix.Fields[0] == d.Key) {
			continue
		}
		u := &uniq{fields: ix.Fields, owner: map[string]string{}}
		for _, rec := range existing {
			if k := uniqKey(ix.Fields, rec.Fields); k != "" {
				u.owner[k] = rec.ID
			}
		}
		uniqs = append(uniqs, u)
	}

	// 2-o'tish: qiymatlar.
	var creates []storage.Record
	parentOf := map[string]string{}
	var moved []onecMove
	for _, it := range plan {
		title := titleOf(it.row)
		isGroup := false
		if d.Groups {
			isGroup, _ = it.row["IsFolder"].(bool)
		}
		vals := map[string]any{d.Key: it.guid}
		if d.Groups {
			vals[metadata.HierarchyIsGroup] = isGroup
			var parent any
			if pg := strings.ToLower(asString(it.row["Parent_Key"])); pg != "" && pg != onecEmptyGUID {
				if pid, ok := ids[pg]; ok && pid != it.id {
					parent = pid
				} else {
					rp.warn(it.guid, title, "1C guruhi topilmadi (filtr yoki o'chirilgan) - ildizga qo'yildi")
				}
			}
			vals[metadata.HierarchyParent] = parent
			if p, ok := parent.(string); ok {
				parentOf[it.id] = p
			}
		} else if cat.Hierarchical && it.isNew {
			vals[metadata.HierarchyIsGroup] = false
		}
		reason := ""
		for _, m := range d.Fields {
			f, _ := cat.Attr(m.Field)
			canBeEmpty := f.Optional || (isGroup && f.GroupOptional)
			v, note := onecFieldValue(f, m, it.row[m.Prop], run.ids)
			if note != "" {
				if !canBeEmpty {
					reason = m.Field + ": " + note
					break
				}
				rp.warn(it.guid, title, m.Field+": "+note+" - bo'sh qoldirildi")
				v = emptyValue(f)
			}
			if isEmptyValue(v) && !canBeEmpty && f.Type != metadata.TypeString && f.Type != metadata.TypeBool {
				reason = m.Field + ": 1C'da bo'sh, IRMOQ'da majburiy"
				break
			}
			vals[m.Field] = v
		}
		if reason != "" {
			rp.skip(it.guid, title, reason)
			delete(ids, it.guid)
			continue
		}
		deleted, _ := it.row["DeletionMark"].(bool)

		// Noyoblik: boshqa element band qilgan qiymat - o'tkazib yuboriladi (butun tranzaksiya yiqilmasin).
		cur := map[string]any{}
		if !it.isNew {
			for k, v := range byID[it.id].Fields {
				cur[k] = v
			}
		}
		for k, v := range vals {
			cur[k] = v
		}
		conflict := ""
		for _, u := range uniqs {
			if k := uniqKey(u.fields, cur); k != "" {
				if o, ok := u.owner[k]; ok && o != it.id {
					conflict = fmt.Sprintf("%s = %q boshqa elementda bor (noyob)", strings.Join(u.fields, ","), k)
					break
				}
			}
		}
		if conflict != "" {
			rp.skip(it.guid, title, conflict)
			delete(ids, it.guid)
			continue
		}
		for _, u := range uniqs {
			for k, o := range u.owner {
				if o == it.id {
					delete(u.owner, k)
				}
			}
			if k := uniqKey(u.fields, cur); k != "" {
				u.owner[k] = it.id
			}
		}

		if it.isNew {
			fields := map[string]any{}
			for _, f := range cat.Attributes {
				if v, ok := vals[f.Name]; ok {
					fields[f.Name] = v
				} else if f.Optional || f.Type == metadata.TypeBool || f.Name == metadata.HierarchyParent || (isGroup && f.GroupOptional) {
					fields[f.Name] = emptyValue(f)
				}
			}
			creates = append(creates, storage.Record{Table: table, ID: it.id, Fields: fields})
			rp.Created++
			continue
		}
		old := byID[it.id].Fields
		changed := map[string]any{}
		for name, v := range vals {
			f, ok := cat.Attr(name)
			if !ok {
				continue
			}
			if !sameValue(f, old[name], v) {
				changed[name] = v
			}
		}
		if od, _ := old["deleted"].(bool); od != deleted {
			changed["deleted"] = deleted
			rp.Marked++
		}
		if len(changed) == 0 {
			rp.Unchanged++
			continue
		}
		run.updates = append(run.updates, storage.Record{Table: table, ID: it.id, Fields: changed})
		rp.Updated++
		if p, _ := changed[metadata.HierarchyParent].(string); p != "" {
			moved = append(moved, onecMove{it.guid, title, it.id, changed})
		}
	}
	if len(moved) > 0 {
		cutOneCCycles(rp, existing, creates, run.updates, moved)
	}
	// Yangi elementlar: avval guruh (ota), keyin ichidagilar - FK bitta paketda ham to'g'ri tekshirilsin.
	depth := func(id string) int {
		n := 0
		for p, ok := parentOf[id]; ok && n < 100; p, ok = parentOf[p] {
			n++
		}
		return n
	}
	sort.SliceStable(creates, func(i, j int) bool { return depth(creates[i].ID) < depth(creates[j].ID) })
	run.creates = append(run.creates, creates...)
	return nil
}

// onecMove - sinxronlaş boşqa guruhga köçirayotgan element; fields - yoziladigan özgarişlar.
type onecMove struct {
	guid, title, id string
	fields          map[string]any
}

// cutOneCCycles - manbada aylana yöq, lekin ötkazib yuborilgan (yoki filtrga tuşmagan) guruh eski joyida qoladi va qolganlari bilan
// aylana beradi. Şunda köçirilayotgan guruh yuqori darajaga qöyiladi: aks holda butun sinxronlaş rad etilardi.
func cutOneCCycles(rp *onecSyncReport, existing, creates, updates []storage.Record, moved []onecMove) {
	parent := map[string]string{}
	for _, list := range [][]storage.Record{existing, creates, updates} {
		for _, rec := range list {
			if p, ok := rec.Fields[metadata.HierarchyParent]; ok {
				parent[rec.ID], _ = p.(string)
			}
		}
	}
	for _, m := range moved {
		at := parent[m.id]
		for n := 0; at != "" && at != m.id && n <= len(parent); n++ {
			at = parent[at]
		}
		if at != m.id {
			continue
		}
		parent[m.id], m.fields[metadata.HierarchyParent] = "", nil
		rp.warn(m.guid, m.title, "guruhi öz içida qolib aylana berardi (ötkazib yuborilgan guruh eski joyida) - ildizga qo'yildi")
	}
}

// onecFieldValue - 1C qiymatini IRMOQ maydoni turiga keltiradi. note bo'sh emas - qiymat yaroqsiz (sababi).
func onecFieldValue(f metadata.FieldDef, m metadata.OneCFieldMap, raw any, ids map[string]map[string]string) (any, string) {
	if m.Ref {
		g := strings.ToLower(asString(raw))
		if g == "" || g == onecEmptyGUID {
			return nil, ""
		}
		tc, _ := f.RefCatalog()
		if id, ok := ids[tc.Name][g]; ok {
			return id, ""
		}
		return nil, fmt.Sprintf("havola Catalog.%s da topilmadi (1C %s)", tc.Name, g)
	}
	if m.Map != nil {
		k := asString(raw)
		if k == "" {
			return emptyValue(f), "" // 1C'da tanlanmagan (bo'sh) qiymat
		}
		v, ok := m.Map[k]
		if !ok {
			return nil, fmt.Sprintf("1C qiymati %q map'da yo'q", k)
		}
		raw = v
	}
	switch f.Type {
	case metadata.TypeString:
		s := asString(raw)
		if f.Length > 0 && len([]rune(s)) > f.Length {
			return nil, fmt.Sprintf("matn juda uzun (%d belgi, ruxsat %d)", len([]rune(s)), f.Length)
		}
		if err := f.CheckPattern(s); err != nil {
			return nil, err.Error()
		}
		return s, ""
	case metadata.TypeEnum:
		s := asString(raw)
		if s == "" {
			return nil, ""
		}
		for _, v := range f.Values {
			if v == s {
				return s, ""
			}
		}
		return nil, fmt.Sprintf("%q enum qiymati emas", s)
	case metadata.TypeDecimal, metadata.TypeInt64:
		var dv decimal.Decimal
		switch x := raw.(type) {
		case nil:
			return nil, ""
		case decimal.Decimal:
			dv = x
		default:
			p, err := decimal.NewFromString(strings.TrimSpace(asString(raw)))
			if err != nil {
				return nil, fmt.Sprintf("son emas: %q", asString(raw))
			}
			dv = p
		}
		scale := int32(f.Scale)
		if f.Type == metadata.TypeInt64 {
			scale = 0
		}
		if !dv.Equal(dv.Round(scale)) {
			return nil, fmt.Sprintf("%s - kasr xonalari ko'p (ruxsat %d)", dv.String(), scale)
		}
		if f.Type == metadata.TypeInt64 {
			return dv.IntPart(), ""
		}
		if f.Precision > 0 {
			if digits := len(dv.Abs().Truncate(0).String()); dv.Abs().Truncate(0).Sign() != 0 && digits > f.Precision-f.Scale {
				return nil, fmt.Sprintf("%s - son sig'maydi (decimal(%d,%d))", dv.String(), f.Precision, f.Scale)
			}
		}
		return dv.StringFixed(scale), ""
	case metadata.TypeBool:
		switch x := raw.(type) {
		case bool:
			return x, ""
		case nil:
			return false, ""
		}
		return nil, fmt.Sprintf("mantiqiy qiymat emas: %v", raw)
	case metadata.TypeTimestamp:
		s := asString(raw)
		if s == "" || strings.HasPrefix(s, "0001-01-01") {
			return nil, ""
		}
		t, err := time.Parse("2006-01-02T15:04:05", s)
		if err != nil {
			if t2, err2 := time.Parse(time.RFC3339, s); err2 == nil {
				return metadata.WallClock(t2), ""
			}
			return nil, fmt.Sprintf("sana emas: %q", s)
		}
		return t.UTC(), ""
	}
	return nil, fmt.Sprintf("%s turidagi maydon sinxronlanmaydi", f.Type)
}

func emptyValue(f metadata.FieldDef) any {
	switch f.Type {
	case metadata.TypeString:
		return ""
	case metadata.TypeBool:
		return false
	}
	return nil
}

func isEmptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	}
	return false
}

// sameValue - bazadagi qiymat va yangi qiymat bir xilmi (turi bo'yicha: decimal - son sifatida).
func sameValue(f metadata.FieldDef, old, nv any) bool {
	if isEmptyValue(old) && isEmptyValue(nv) {
		return true
	}
	switch f.Type {
	case metadata.TypeDecimal, metadata.TypeInt64:
		a, err1 := decimal.NewFromString(asString(old))
		b, err2 := decimal.NewFromString(asString(nv))
		return err1 == nil && err2 == nil && a.Equal(b)
	case metadata.TypeBool:
		return asBool(old) == asBool(nv)
	case metadata.TypeTimestamp:
		ta, ok1 := asTime(old)
		tb, ok2 := asTime(nv)
		return ok1 && ok2 && ta.Equal(tb)
	case metadata.TypeRef, metadata.TypeUUID:
		return strings.EqualFold(asString(old), asString(nv))
	}
	return asString(old) == asString(nv)
}

func uniqKey(fields []string, vals map[string]any) string {
	parts := make([]string, len(fields))
	for i, f := range fields {
		s := asString(vals[f])
		if s == "" {
			return ""
		}
		parts[i] = s
	}
	return strings.Join(parts, "\x1f")
}

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []byte:
		return string(x)
	case decimal.Decimal:
		return x.String()
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprint(v)
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int64:
		return x != 0
	case string:
		return x == "true" || x == "1"
	}
	return false
}

func asTime(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return x, true
	case string:
		for _, l := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999 -0700 MST", "2006-01-02T15:04:05"} {
			if t, err := time.Parse(l, x); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
