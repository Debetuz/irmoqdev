package api

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Перерасчет — hisob-kitobni qayta hisoblash (2026-10-02):
//
//	POST /api/v1/calc-registers/{name}/recalculate {"registration_period": "RFC3339" (standart — hozir), "from": "..", "to": ".."}
//
// `prorate: true` turdagi yozuv summasi amal qilish davrining HAQIQIY (siqib chiqarilmagan, qarang /effective) qismiga
// mutanosib bo'lishi kerak: maqsad = summa × (haqiqiy davr uzunligi / to'liq davr uzunligi), decimal aniq, resurs shkalasiga
// yaxlitlanadi (butun resurs — butun songa). Hisobda turgan summa = yozuvning o'zi + unga bog'langan tuzatishlar. Farq nolga teng
// bo'lmasa, TUZATISH yozuvi qo'shiladi (qo'shimcha qator, `source_id` = asl yozuv, `recorder_type` = "recalc",
// `registration_period` = so'ralgan vaqt; manfiy ham bo'lishi mumkin). Takroriy chaqiruv — farq yo'q bo'lsa hech narsa yozmaydi
// (idempotent). Siqib chiqaruvchi hujjat Unpost/Post qilinsa — keyingi recalculate farqni qaytadan tuzatadi. Asl yozuvi
// o'chirilgan (Unpost) tuzatishlar (yetim) olib tashlanadi - 2026-12-20 dan Unpost ularni özi öçiradi, bu faqat eski bazalar uçun. Faqat tuzatish yozuvlari tegiladi; asl yozuvlar o'zgarmaydi. Faqat admin.
// Tuzatishlar /effective ro'yxatida va /base yig'indisida ko'rinadi (yig'indi = haqiqiy summa).

// Tuzatiş qatorining recorder kaliti metadata'da: hujjat bekor qilinganda (document.Unpost) ham şu kalit bilan öçiriladi.
const calcRecalcRecorder = metadata.CalcRecalcRecorderType

func recalcRecorderID(register, sourceID string) string {
	return metadata.RecalcRecorderID(register, sourceID)
}

func roundResource(f metadata.FieldDef, d decimal.Decimal) decimal.Decimal {
	if f.Type == metadata.TypeDecimal {
		return d.Round(int32(f.Scale))
	}
	return d.Round(0)
}

func (s *Server) handleCalcRegisterRecalculate(w http.ResponseWriter, r *http.Request) {
	cr, err := s.lookupCalcRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	body, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	parse := func(k string) (*time.Time, error) {
		raw, _ := body[k].(string)
		if raw == "" {
			return nil, nil
		}
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, fmt.Errorf("%q RFC3339 bo'lishi kerak: %w", k, err)
		}
		return &t, nil
	}
	regPeriod := s.now()
	if t, err := parse("registration_period"); err != nil {
		writeError(w, err)
		return
	} else if t != nil {
		regPeriod = *t
	}
	from, err := parse("from")
	if err != nil {
		writeError(w, err)
		return
	}
	to, err := parse("to")
	if err != nil {
		writeError(w, err)
		return
	}

	table := postgres.CalcRegisterTable(cr.Name)
	recs, err := s.Store.Find(r.Context(), storage.Query{Table: table, OrderBy: []string{"period_start", "id"}, Limit: translateMaxRows + 1})
	if err != nil {
		writeError(w, fmt.Errorf("calculation_register %q: o'qishda xato: %w", cr.Name, err))
		return
	}
	if len(recs) > translateMaxRows {
		writeError(w, fmt.Errorf("calculation_register %q: %d dan ortiq yozuv", cr.Name, translateMaxRows))
		return
	}

	keyAttrs := cr.DisplaceBy
	if len(keyAttrs) == 0 {
		for _, f := range cr.Attributes {
			keyAttrs = append(keyAttrs, f.Name)
		}
	}
	var nominal []storage.Record
	var nominalRows []calcRow
	nominalIDs := map[string]bool{}
	type corrInfo struct {
		sums     map[string]decimal.Decimal
		count    int
		recorder string
	}
	corr := map[string]*corrInfo{}
	for _, rec := range recs {
		if rt, _ := rec.Fields["recorder_type"].(string); rt == calcRecalcRecorder {
			sid := fmt.Sprint(rec.Fields["source_id"])
			ci := corr[sid]
			if ci == nil {
				ci = &corrInfo{sums: map[string]decimal.Decimal{}, recorder: fmt.Sprint(rec.Fields["recorder_id"])}
				corr[sid] = ci
			}
			ci.count++
			for _, f := range cr.Resources {
				d, derr := decimal.NewFromString(fmt.Sprint(rec.Fields[f.Name]))
				if derr != nil {
					writeError(w, fmt.Errorf("resurs %q qiymati son emas: %w", f.Name, derr))
					return
				}
				ci.sums[f.Name] = ci.sums[f.Name].Add(d)
			}
			continue
		}
		parts := make([]string, len(keyAttrs))
		for j, a := range keyAttrs {
			parts[j] = fmt.Sprint(rec.Fields[a])
		}
		st, _ := rec.Fields["period_start"].(time.Time)
		en, _ := rec.Fields["period_end"].(time.Time)
		typ, _ := rec.Fields["calculation_type"].(string)
		nominal = append(nominal, rec)
		nominalRows = append(nominalRows, calcRow{typ: typ, start: st, end: en, group: fmt.Sprint(parts)})
		nominalIDs[rec.ID] = true
	}
	eff := effectiveIntervals(cr.Chart(), nominalRows)

	var newRecs []storage.Record
	var out []map[string]any
	for i, rec := range nominal {
		row := nominalRows[i]
		ct, _ := cr.Chart().Type(row.typ)
		if ct == nil || !ct.Prorate {
			continue
		}
		if from != nil && row.start.Before(*from) || to != nil && row.start.After(*to) {
			continue
		}
		total := int64(row.end.Sub(row.start) / time.Second)
		var actual int64
		for _, sg := range eff[i] {
			actual += int64(sg.End.Sub(sg.Start) / time.Second)
		}
		ratio := decimal.NewFromInt(1)
		switch {
		case total > 0:
			ratio = decimal.NewFromInt(actual).DivRound(decimal.NewFromInt(total), 18) // soniyalar — butun
		case len(eff[i]) == 0:
			ratio = decimal.Zero
		}
		ci := corr[rec.ID]
		delta := map[string]decimal.Decimal{}
		nonZero := false
		for _, f := range cr.Resources {
			a, derr := decimal.NewFromString(fmt.Sprint(rec.Fields[f.Name]))
			if derr != nil {
				writeError(w, fmt.Errorf("resurs %q qiymati son emas: %w", f.Name, derr))
				return
			}
			net := a
			if ci != nil {
				net = net.Add(ci.sums[f.Name])
			}
			d := roundResource(f, a.Mul(ratio)).Sub(net)
			delta[f.Name] = d
			nonZero = nonZero || !d.IsZero()
		}
		if !nonZero {
			continue
		}
		id, ierr := uuid.NewV7()
		if ierr != nil {
			writeError(w, ierr)
			return
		}
		lineNo := int64(1)
		if ci != nil {
			lineNo = int64(ci.count) + 1
		}
		fields := map[string]any{
			"calculation_type": row.typ, "period_start": row.start, "period_end": row.end, "registration_period": regPeriod,
			"recorder_id": recalcRecorderID(cr.Name, rec.ID), "recorder_type": calcRecalcRecorder, "line_no": lineNo, "source_id": rec.ID,
		}
		for _, f := range cr.Attributes {
			fields[f.Name] = rec.Fields[f.Name]
		}
		shown := map[string]string{}
		for _, f := range cr.Resources {
			d := delta[f.Name]
			if f.Type == metadata.TypeDecimal {
				fields[f.Name] = d.StringFixed(int32(f.Scale))
			} else {
				fields[f.Name] = d.IntPart()
			}
			shown[f.Name] = fmt.Sprint(fields[f.Name])
		}
		newRecs = append(newRecs, storage.Record{Table: table, ID: id.String(), Fields: fields})
		out = append(out, map[string]any{"source_id": rec.ID, "calculation_type": row.typ, "delta": shown})
	}

	// Yetim tuzatishlar: asl yozuvi yo'q (Unpost qilingan).
	var orphanRecorders []string
	for sid, ci := range corr {
		if !nominalIDs[sid] {
			orphanRecorders = append(orphanRecorders, ci.recorder)
		}
	}
	sort.Strings(orphanRecorders)

	removed := 0
	if len(newRecs) > 0 || len(orphanRecorders) > 0 {
		tx, err := s.Store.BeginTx(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		committed := false
		defer func() {
			if !committed {
				_ = tx.Rollback(r.Context())
			}
		}()
		for _, rid := range orphanRecorders {
			n, derr := tx.DeleteWhere(r.Context(), table, []storage.Condition{
				{Column: "recorder_id", Op: storage.OpEq, Value: rid}, {Column: "recorder_type", Op: storage.OpEq, Value: calcRecalcRecorder},
			})
			if derr != nil {
				writeError(w, fmt.Errorf("yetim tuzatishlarni o'chirishda xato: %w", derr))
				return
			}
			removed += int(n)
		}
		if len(newRecs) > 0 {
			if err := tx.BulkInsert(r.Context(), table, newRecs); err != nil {
				writeError(w, fmt.Errorf("tuzatishlarni yozishda xato: %w", err))
				return
			}
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeError(w, err)
			return
		}
		committed = true
	}
	if out == nil {
		out = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": len(newRecs), "orphans_removed": removed, "corrections": out})
}
