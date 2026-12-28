package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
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
	ctx := r.Context()
	tx, err := s.Store.BeginTx(ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()
	recorderType := metadata.MappingRecorderType(m.Name)
	dstTable := postgres.LedgerTable(dstLedger.Name)
	// Mapping qulfi alohida çaqiruvda: uni faqat materialize oladi, şuning uçun keyingi hisob qulflari bilan
	// teskari tartibdagi kutiş (deadlock) yuzaga kelmaydi.
	if err := tx.Lock(ctx, []storage.LockKey{{Register: recorderType, Key: storage.BalanceKey{Dims: map[string]any{"into": dstLedger.Name}}}}); err != nil {
		writeError(w, err)
		return
	}
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		writeError(w, err)
		return
	}
	srcRecs, err := rd.Find(ctx, storage.Query{Table: postgres.LedgerTable(srcLedger.Name), Where: conds, OrderBy: []string{"period", "id"}, Limit: translateMaxRows + 1})
	if err != nil {
		writeError(w, fmt.Errorf("ledger %q: o'qishda xato: %w", srcLedger.Name, err))
		return
	}
	if len(srcRecs) > translateMaxRows {
		writeError(w, fmt.Errorf("ledger %q: %d dan ortiq provodka — davr bering (from/to)", srcLedger.Name, translateMaxRows))
		return
	}

	nameByID := map[string]string{}
	for _, a := range src.OrderedAccounts() {
		nameByID[strings.ToLower(src.AccountID(a.Name).String())] = a.Name
	}
	var newRecs []storage.Record
	var untranslated []map[string]any
	lineNo := map[string]int64{}
	for _, rec := range srcRecs {
		dName, dOK := nameByID[strings.ToLower(fmt.Sprint(rec.Fields["debit_account"]))]
		cName, cOK := nameByID[strings.ToLower(fmt.Sprint(rec.Fields["credit_account"]))]
		if !dOK || !cOK {
			untranslated = append(untranslated, map[string]any{"id": rec.ID, "reason": "hisob oldindan belgilanmagan (nomsiz) — mapping faqat sxemadagi hisob nomlari bo'yicha"})
			continue
		}
		in := businesslogic.TranslateInput{
			Debit: dName, Credit: cName, RecorderID: fmt.Sprint(rec.Fields["recorder_id"]), RecorderType: fmt.Sprint(rec.Fields["recorder_type"]),
			SubcontoDt: parseSubconto(rec.Fields["subconto_dt"]), SubcontoCt: parseSubconto(rec.Fields["subconto_ct"]), Resources: map[string]string{},
		}
		period, _ := rec.Fields["period"].(time.Time)
		in.Period = period.UTC().Format(time.RFC3339Nano)
		for _, rn := range resources {
			in.Resources[rn] = fmt.Sprint(rec.Fields[rn])
		}
		translated, terr := businesslogic.TranslateEntryWith(s.reg(), m, in)
		if terr != nil {
			untranslated = append(untranslated, map[string]any{"id": rec.ID, "reason": terr.Error()})
			continue
		}
		var batch []storage.Record
		reason := ""
		for _, te := range translated {
			if reason = missingSubconto(tgt.Account, te.Debit, te.SubcontoDt); reason != "" {
				break
			}
			if reason = missingSubconto(tgt.Account, te.Credit, te.SubcontoCt); reason != "" {
				break
			}
			dtJSON, _ := json.Marshal(nonNilSubconto(te.SubcontoDt))
			ctJSON, _ := json.Marshal(nonNilSubconto(te.SubcontoCt))
			id, ierr := uuid.NewV7()
			if ierr != nil {
				writeError(w, ierr)
				return
			}
			lineNo[in.RecorderID]++
			fields := map[string]any{
				"recorder_id": in.RecorderID, "recorder_type": recorderType, "line_no": lineNo[in.RecorderID], "period": period,
				"debit_account": tgt.AccountID(te.Debit).String(), "credit_account": tgt.AccountID(te.Credit).String(),
				"subconto_dt": string(dtJSON), "subconto_ct": string(ctJSON),
			}
			for _, f := range dstLedger.Resources {
				fields[f.Name] = te.Resources[f.Name]
			}
			for _, f := range dstLedger.Attributes {
				fields[f.Name] = rec.Fields[f.Name]
			}
			batch = append(batch, storage.Record{Table: dstTable, ID: id.String(), Fields: fields})
		}
		if reason != "" {
			untranslated = append(untranslated, map[string]any{"id": rec.ID, "reason": reason})
			continue
		}
		newRecs = append(newRecs, batch...)
	}

	// Avval shu mapping yozgan qatorlar (davr ichida) o'chiriladi — recorder bo'yicha (Append-Only istisnosi).
	existing, err := rd.Find(ctx, storage.Query{Table: dstTable, Where: append([]storage.Condition{{Column: "recorder_type", Op: storage.OpEq, Value: recorderType}}, conds...), OrderBy: []string{"period", "id"}})
	if err != nil {
		writeError(w, fmt.Errorf("ledger %q: avval yozilganlarni o'qishda xato: %w", dstLedger.Name, err))
		return
	}
	lockKeys := []storage.LockKey{}
	periods := map[time.Time]bool{}
	for _, recs := range [][]storage.Record{existing, newRecs} {
		for _, rec := range recs {
			if p, ok := rec.Fields["period"].(time.Time); ok {
				periods[p] = true
			}
			// Nishon leder hisoblari - ötkaziş bilan bir xil qulf kaliti (ledger_balances.get qoldiq nazorati eskirmasin).
			for _, col := range []string{"debit_account", "credit_account"} {
				lockKeys = append(lockKeys, storage.LockKey{Register: "ledger:" + dstLedger.Name,
					Key: storage.BalanceKey{Dims: map[string]any{"account": strings.ToLower(fmt.Sprint(rec.Fields[col]))}}})
			}
		}
	}
	if err := tx.Lock(ctx, lockKeys); err != nil {
		writeError(w, err)
		return
	}
	seen := map[string]bool{}
	deleted := 0
	for _, e := range existing {
		rid := fmt.Sprint(e.Fields["recorder_id"])
		if seen[rid] {
			continue
		}
		seen[rid] = true
		n, derr := tx.DeleteWhere(ctx, dstTable, []storage.Condition{
			{Column: "recorder_id", Op: storage.OpEq, Value: rid}, {Column: "recorder_type", Op: storage.OpEq, Value: recorderType},
		})
		if derr != nil {
			writeError(w, fmt.Errorf("ledger %q: eski qatorlarni o'chirishda xato: %w", dstLedger.Name, derr))
			return
		}
		deleted += int(n)
	}
	if len(newRecs) > 0 {
		if err := tx.BulkInsert(ctx, dstTable, newRecs); err != nil {
			writeError(w, fmt.Errorf("ledger %q: yozishda xato: %w", dstLedger.Name, err))
			return
		}
	}
	// Taqiqlaş sanasi: yopilgan davrdagi qatorlar özgarmaydi (yozuvçi kutadi). Sozlamalar qulfi eng oxirida olinadi (AGENTS 86):
	// uni uşlab hisob kalitini kutgan mapping tahrir bilan bir-birini kutib qolardi.
	if err := storage.GuardSettings(ctx, tx, false); err != nil {
		writeError(w, err)
		return
	}
	for p := range periods {
		if err := storage.CheckPeriodLock(ctx, tx, p); err != nil {
			writeError(w, err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, err)
		return
	}
	committed = true
	if untranslated == nil {
		untranslated = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"mapping": m.Name, "ledger": srcLedger.Name, "into": dstLedger.Name, "written": len(newRecs), "replaced": deleted, "untranslated": untranslated})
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
