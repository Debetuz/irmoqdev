package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Mapping natijasini nishon leder'ga YOZISH (2026-10-02):
//
//	POST /api/v1/chart-mappings/{name}/materialize {"ledger": "Journal", "into": "JournalIFRS", "from": "..", "to": ".."}
//
// Manba leder (mapping.source_chart'ga bog'langan) provodkalari tarjima qilinib (translate bilan bir xil qoida), nishon leder'ga
// (mapping.target_chart'ga bog'langan, resurslari manba resurslarini qamrab olgan, rekvizitlari manbada bor) yoziladi:
// recorder_id = manba hujjat, recorder_type = "mapping:<Nom>". IDEMPOTENT: shu mapping avval yozgan qatorlar [from, to] ichida
// avval o'chiriladi (manbasi Unpost qilingan hujjatniki ham), keyin yangilari yoziladi — hammasi bitta tranzaksiyada.
// Nishon hisob subkonto talab qilsa va manba provodkada u yo'q bo'lsa — provodka `untranslated`ga tushadi (yozilmaydi).
// Faqat admin (yozadi). Bir vaqtda bitta (takroriy so'rov - 409 duplicate); taqiqlaş sanasi yopgan davrga yozmaydi.
// Manba hujjat bekor qilinganda (Unpost) uning nishon qatorlari şu tranzaksiyada öçiriladi (2026-12-20, tekşiruv №12).

func (s *Server) handleMappingMaterialize(w http.ResponseWriter, r *http.Request) {
	m, err := s.lookupMapping(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	body, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	str := func(k string) string { v, _ := body[k].(string); return v }
	srcLedger, ok := s.reg().AccountingRegister(str("ledger"))
	if !ok {
		writeError(w, fmt.Errorf("\"ledger\" majburiy va sxemadagi buxgalteriya registri bo'lishi kerak"))
		return
	}
	dstLedger, ok := s.reg().AccountingRegister(str("into"))
	if !ok {
		writeError(w, fmt.Errorf("\"into\" majburiy va sxemadagi buxgalteriya registri bo'lishi kerak"))
		return
	}
	src, tgt := m.SourceChart(), m.TargetChart()
	if srcLedger.Chart() != src {
		writeError(w, fmt.Errorf("ledger %q hisoblar rejasi mapping %q manbasi %q bilan mos emas", srcLedger.Name, m.Name, chartName(src)))
		return
	}
	if dstLedger.Chart() != tgt {
		writeError(w, fmt.Errorf("into %q hisoblar rejasi mapping %q nishoni %q bilan mos emas", dstLedger.Name, m.Name, chartName(tgt)))
		return
	}
	srcRes := map[string]bool{}
	resources := make([]string, 0, len(srcLedger.Resources))
	for _, f := range srcLedger.Resources {
		srcRes[f.Name] = true
		resources = append(resources, f.Name)
	}
	for _, f := range dstLedger.Resources {
		if !srcRes[f.Name] {
			writeError(w, fmt.Errorf("into %q resursi %q manba leder'da yo'q", dstLedger.Name, f.Name))
			return
		}
	}
	srcAttr := map[string]bool{}
	for _, f := range srcLedger.Attributes {
		srcAttr[f.Name] = true
	}
	for _, f := range dstLedger.Attributes {
		if !srcAttr[f.Name] {
			writeError(w, fmt.Errorf("into %q rekviziti %q manba leder'da yo'q (qiymat qayerdan olinadi?)", dstLedger.Name, f.Name))
			return
		}
	}

	var conds []storage.Condition
	for key, op := range map[string]storage.Op{"from": storage.OpGte, "to": storage.OpLte} {
		if raw := str(key); raw != "" {
			t, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeError(w, fmt.Errorf("%q RFC3339 bo'lishi kerak: %w", key, err))
				return
			}
			conds = append(conds, storage.Condition{Column: "period", Op: op, Value: t})
		}
	}
	// Tekşiruv №10 (2026-12-20): bir vaqtda bitta yoziş (şu jarayonda - darhol 409), boşqa server jarayoni bilan esa
	// mapping qulfi orqali navbat. Manba va avval yozilgan qatorlar qulfdan KEYIN öqiladi - avval ikki parallel so'rov
	// ikkalasi ham "eski qator yöq" deb öqib, natijani ikki marta yozardi.
	if !s.mappingBulk.TryLock() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": errMappingBusy.Error(), "code": "duplicate"})
		return
	}
	defer s.mappingBulk.Unlock()
	job := &mappingJob{s: s, m: m, src: srcLedger, dst: dstLedger, resources: resources, conds: conds, names: map[string]string{}, done: map[string]translatedEntry{}}
	for _, a := range src.OrderedAccounts() {
		job.names[strings.ToLower(src.AccountID(a.Name).String())] = a.Name
	}
	res, err := job.run(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// mappingJob - bitta yoziş amali. Tarjima qulfdan oldin, tranzaksiyadan taşqarida qilinadi; qulf ostida manba va nişon qayta
// öqiladi, faqat yangi provodkalar tarjima qilinadi (provodka özgarmaydi, ID si bir xil bölsa mazmuni ham bir xil).
type mappingJob struct {
	s         *Server
	m         *metadata.ChartOfAccountsMappingDef
	src, dst  *metadata.AccountingRegisterDef
	resources []string
	conds     []storage.Condition
	names     map[string]string // manba hisob ID -> nom
	done      map[string]translatedEntry
}

type translatedEntry struct {
	recorder string
	rows     []storage.Record
	reason   string // böş emas - tarjima qilinmadi
}

type mappingPlan struct {
	rows, existing []storage.Record
	untranslated   []map[string]any
	keys           map[string]storage.LockKey // manba va nişon hisoblari
	earliest       time.Time                  // eng erta qator sanasi; nol - qator yöq
}

// run (O33): manba hisoblari ham qulflanadi. Faqat nişon qulflansa, manba hujjatining tahriri yoki bekor qilinişi oraga kirardi:
// u nişonda hali yöq qatorni körmaydi, mapping esa eski summani yozib qöyardi. Qulf kutilganda yangi hisoblar paydo bölsa,
// tranzaksiya hamma maʼlum kalit bilan boşidan boşlanadi (AGENTS 86); kalitlar faqat köpayadi, demak takror çekli.
func (j *mappingJob) run(ctx context.Context) (map[string]any, error) {
	plan, err := j.plan(ctx, j.s.Store)
	if err != nil {
		return nil, err
	}
	keys := plan.keys
	for {
		res, missing, err := j.write(ctx, keys)
		if err != nil || len(missing) == 0 {
			return res, err
		}
		maps.Copy(keys, missing)
	}
}

func (j *mappingJob) plan(ctx context.Context, rd interface {
	Find(ctx context.Context, q storage.Query) ([]storage.Record, error)
}) (*mappingPlan, error) {
	srcRecs, err := rd.Find(ctx, storage.Query{Table: postgres.LedgerTable(j.src.Name), Where: j.conds, OrderBy: []string{"period", "id"}, Limit: translateMaxRows + 1})
	if err != nil {
		return nil, fmt.Errorf("ledger %q: o'qishda xato: %w", j.src.Name, err)
	}
	if len(srcRecs) > translateMaxRows {
		return nil, fmt.Errorf("ledger %q: %d dan ortiq provodka — davr bering (from/to)", j.src.Name, translateMaxRows)
	}
	// Avval şu mapping yozgan qatorlar (davr içida): özgargani recorder böyiça öçiriladi (Append-Only istisnosi).
	existing, err := rd.Find(ctx, storage.Query{Table: postgres.LedgerTable(j.dst.Name), Where: append([]storage.Condition{{Column: "recorder_type", Op: storage.OpEq, Value: metadata.MappingRecorderType(j.m.Name)}}, j.conds...), OrderBy: []string{"period", "id"}})
	if err != nil {
		return nil, fmt.Errorf("ledger %q: avval yozilganlarni o'qishda xato: %w", j.dst.Name, err)
	}
	p := &mappingPlan{existing: existing, untranslated: []map[string]any{}, keys: map[string]storage.LockKey{}}
	lineNo := map[string]int64{}
	for _, rec := range srcRecs {
		te, ok := j.done[rec.ID]
		if !ok {
			if te, err = j.translate(rec); err != nil {
				return nil, err
			}
			j.done[rec.ID] = te
		}
		if te.reason != "" {
			p.untranslated = append(p.untranslated, map[string]any{"id": rec.ID, "reason": te.reason})
			continue
		}
		for _, row := range te.rows {
			lineNo[te.recorder]++
			row.Fields["line_no"] = lineNo[te.recorder]
			p.rows = append(p.rows, row)
		}
	}
	// Ötkaziş bilan bir xil qulf kaliti: hisob ID si böyiça.
	lock := func(ledger string, recs []storage.Record) {
		for _, rec := range recs {
			for _, col := range []string{"debit_account", "credit_account"} {
				if rec.Fields[col] == nil {
					continue // balansdan taşqari provodkaning böş tomoni
				}
				id := strings.ToLower(fmt.Sprint(rec.Fields[col]))
				p.keys[ledger+"|"+id] = storage.LockKey{Register: "ledger:" + ledger, Key: storage.BalanceKey{Dims: map[string]any{"account": id}}}
			}
		}
	}
	lock(j.src.Name, srcRecs)
	for _, recs := range [][]storage.Record{existing, p.rows} {
		lock(j.dst.Name, recs)
		for _, rec := range recs {
			if t, ok := rec.Fields["period"].(time.Time); ok && (p.earliest.IsZero() || t.Before(p.earliest)) {
				p.earliest = t
			}
		}
	}
	return p, nil
}

// oneSidedReason - mapping (Tengo translate) har doim debet va kredit juftini oladi; bir tomonli provodka taşlab
// yuborilmaydi, tarjima bölmaganlar röyxatida körinadi.
const oneSidedReason = "balansdan taşqari hisobning bir tomonli provodkasi - mapping ikkala tomoni bor provodkani tarjima qiladi"

func account(c *metadata.ChartOfAccountsDef, name string) *metadata.AccountDef {
	a, _ := c.Account(name)
	return a
}

// mixedTarget - tarjima balans hisobini balansdan taşqari hisob bilan juftlaganmi (sababi); körik va yozişda bir xil.
func mixedTarget(tgt *metadata.ChartOfAccountsDef, te businesslogic.TranslatedEntry) string {
	if d, c := account(tgt, te.Debit), account(tgt, te.Credit); d != nil && c != nil && d.OffBalance != c.OffBalance {
		return fmt.Sprintf("maqsad hisoblari %s va %s: biri balans hisobi, ikkinçisi balansdan taşqari", d.Code, c.Code)
	}
	return ""
}

func oneSided(rec storage.Record) bool {
	return rec.Fields["debit_account"] == nil || rec.Fields["credit_account"] == nil
}

// translate - xato faqat amalni töxtatadigan holatda; tarjima bölmagan provodka - reason.
func (j *mappingJob) translate(rec storage.Record) (translatedEntry, error) {
	dName, dOK := j.names[strings.ToLower(fmt.Sprint(rec.Fields["debit_account"]))]
	cName, cOK := j.names[strings.ToLower(fmt.Sprint(rec.Fields["credit_account"]))]
	if oneSided(rec) {
		return translatedEntry{reason: oneSidedReason}, nil
	}
	if !dOK || !cOK {
		return translatedEntry{reason: "hisob oldindan belgilanmagan (nomsiz) — mapping faqat sxemadagi hisob nomlari bo'yicha"}, nil
	}
	in := businesslogic.TranslateInput{
		Debit: dName, Credit: cName, RecorderID: fmt.Sprint(rec.Fields["recorder_id"]), RecorderType: fmt.Sprint(rec.Fields["recorder_type"]),
		SubcontoDt: parseSubconto(rec.Fields["subconto_dt"]), SubcontoCt: parseSubconto(rec.Fields["subconto_ct"]), Resources: map[string]string{},
	}
	period, _ := rec.Fields["period"].(time.Time)
	in.Period = period.UTC().Format(time.RFC3339Nano)
	for _, rn := range j.resources {
		in.Resources[rn] = fmt.Sprint(rec.Fields[rn])
	}
	translated, err := businesslogic.TranslateEntryWith(j.s.reg(), j.m, in)
	if err != nil {
		return translatedEntry{reason: err.Error()}, nil
	}
	tgt := j.m.TargetChart()
	out := translatedEntry{recorder: in.RecorderID}
	for _, te := range translated {
		reason := missingSubconto(tgt.Account, te.Debit, te.SubcontoDt)
		if reason == "" {
			reason = missingSubconto(tgt.Account, te.Credit, te.SubcontoCt)
		}
		if reason == "" {
			reason = mixedTarget(tgt, te)
		}
		if reason != "" {
			return translatedEntry{reason: reason}, nil
		}
		dtJSON, _ := json.Marshal(nonNilSubconto(te.SubcontoDt))
		ctJSON, _ := json.Marshal(nonNilSubconto(te.SubcontoCt))
		id, err := uuid.NewV7()
		if err != nil {
			return out, err
		}
		fields := map[string]any{
			"recorder_id": in.RecorderID, "recorder_type": metadata.MappingRecorderType(j.m.Name), "period": period,
			"debit_account": tgt.AccountID(te.Debit).String(), "credit_account": tgt.AccountID(te.Credit).String(),
			"subconto_dt": string(dtJSON), "subconto_ct": string(ctJSON),
		}
		for _, f := range j.dst.Resources {
			fields[f.Name] = te.Resources[f.Name]
		}
		for _, f := range j.dst.Attributes {
			fields[f.Name] = rec.Fields[f.Name]
		}
		out.rows = append(out.rows, storage.Record{Table: postgres.LedgerTable(j.dst.Name), ID: id.String(), Fields: fields})
	}
	return out, nil
}

// write - bitta tranzaksiya. missing böş emas - heç narsa yozilmadi: şu kalitlar ham boşida olinişi kerak.
func (j *mappingJob) write(ctx context.Context, keys map[string]storage.LockKey) (res map[string]any, missing map[string]storage.LockKey, err error) {
	tx, err := j.s.Store.BeginTx(ctx)
	if err != nil {
		return nil, nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()
	recorderType := metadata.MappingRecorderType(j.m.Name)
	// Mapping qulfi alohida çaqiruvda: uni faqat materialize oladi, şuning uçun keyingi hisob qulflari bilan
	// teskari tartibdagi kutiş (deadlock) yuzaga kelmaydi.
	if err := tx.Lock(ctx, []storage.LockKey{{Register: recorderType, Key: storage.BalanceKey{Dims: map[string]any{"into": j.dst.Name}}}}); err != nil {
		return nil, nil, err
	}
	if err := tx.Lock(ctx, slices.Collect(maps.Values(keys))); err != nil {
		return nil, nil, err
	}
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return nil, nil, err
	}
	p, err := j.plan(ctx, rd)
	if err != nil {
		return nil, nil, err
	}
	missing = map[string]storage.LockKey{}
	for id, k := range p.keys {
		if _, ok := keys[id]; !ok {
			missing[id] = k
		}
	}
	if len(missing) > 0 {
		return nil, missing, nil
	}
	dstTable := postgres.LedgerTable(j.dst.Name)
	// Özgarmagan hujjatlarning qatorlariga tegilmaydi: manba qulfi boşqalarning ötkazişini kuttiradi, u qisqa bölsin.
	old, fresh, same := byRecorder(p.existing), byRecorder(p.rows), map[string]bool{}
	for _, e := range p.existing {
		rid := fmt.Sprint(e.Fields["recorder_id"])
		if _, seen := same[rid]; seen {
			continue
		}
		if same[rid] = slices.EqualFunc(old[rid], fresh[rid], j.sameEntry); same[rid] {
			continue
		}
		if _, err := tx.DeleteWhere(ctx, dstTable, []storage.Condition{
			{Column: "recorder_id", Op: storage.OpEq, Value: rid}, {Column: "recorder_type", Op: storage.OpEq, Value: recorderType},
		}); err != nil {
			return nil, nil, fmt.Errorf("ledger %q: eski qatorlarni o'chirishda xato: %w", j.dst.Name, err)
		}
	}
	var write []storage.Record
	for _, rec := range p.rows {
		if !same[fmt.Sprint(rec.Fields["recorder_id"])] {
			write = append(write, rec)
		}
	}
	if len(write) > 0 {
		if err := tx.BulkInsert(ctx, dstTable, write); err != nil {
			return nil, nil, fmt.Errorf("ledger %q: yozishda xato: %w", j.dst.Name, err)
		}
		if err := posting.VerifyEntrySides(ctx, tx, j.s.reg(), j.dst.Name, write); err != nil {
			return nil, nil, err
		}
	}
	// Taqiqlaş sanasi: yopilgan davrdagi qatorlar özgarmaydi (yozuvçi kutadi). Sozlamalar qulfi eng oxirida olinadi (AGENTS 86):
	// uni uşlab hisob kalitini kutgan mapping tahrir bilan bir-birini kutib qolardi.
	if err := storage.GuardSettings(ctx, tx, false); err != nil {
		return nil, nil, err
	}
	if !p.earliest.IsZero() {
		if err := storage.CheckPeriodLock(ctx, tx, p.earliest); err != nil {
			return nil, nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}
	committed = true
	return map[string]any{"mapping": j.m.Name, "ledger": j.src.Name, "into": j.dst.Name, "written": len(p.rows), "replaced": len(p.existing), "untranslated": p.untranslated}, nil, nil
}

func byRecorder(recs []storage.Record) map[string][]storage.Record {
	out := map[string][]storage.Record{}
	for _, r := range recs {
		rid := fmt.Sprint(r.Fields["recorder_id"])
		out[rid] = append(out[rid], r)
	}
	return out
}

// sameEntry - yozilgan qator yangi tarjima bilan bir xil. Şubhali farq (masalan böş rekvizit) - "boşqa": qator qayta yoziladi.
func (j *mappingJob) sameEntry(old, fresh storage.Record) bool {
	a, b := old.Fields, fresh.Fields
	t1, ok1 := a["period"].(time.Time)
	t2, ok2 := b["period"].(time.Time)
	if !ok1 || !ok2 || !t1.Equal(t2) || !maps.Equal(parseSubconto(a["subconto_dt"]), parseSubconto(b["subconto_dt"])) ||
		!maps.Equal(parseSubconto(a["subconto_ct"]), parseSubconto(b["subconto_ct"])) {
		return false
	}
	for _, f := range j.dst.Resources {
		x, err1 := decimal.NewFromString(fmt.Sprint(a[f.Name]))
		y, err2 := decimal.NewFromString(fmt.Sprint(b[f.Name]))
		if err1 != nil || err2 != nil || !x.Equal(y) {
			return false
		}
	}
	for _, f := range j.dst.Attributes {
		if fmt.Sprint(a[f.Name]) != fmt.Sprint(b[f.Name]) {
			return false
		}
	}
	return fmt.Sprint(a["line_no"]) == fmt.Sprint(b["line_no"]) &&
		strings.EqualFold(fmt.Sprint(a["debit_account"]), fmt.Sprint(b["debit_account"])) &&
		strings.EqualFold(fmt.Sprint(a["credit_account"]), fmt.Sprint(b["credit_account"]))
}

func nonNilSubconto(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// missingSubconto — nishon hisob talab qilgan subkonto turlari provodkada bormi ("" — hammasi bor).
func missingSubconto(account func(string) (*metadata.AccountDef, bool), name string, sub map[string]string) string {
	a, ok := account(name)
	if !ok {
		return fmt.Sprintf("nishon hisob %q yo'q", name)
	}
	for _, typ := range a.RequiredSubconto {
		if _, has := sub[typ]; !has {
			return fmt.Sprintf("nishon hisob %q subkonto %q talab qiladi, manba provodkada yo'q", name, typ)
		}
	}
	return ""
}

// errMappingBusy - shu jarayonda mapping natijasi allaqachon yozilmoqda.
var errMappingBusy = errors.New("mapping natijasi allaqachon yozilmoqda - tugashini kuting")
