package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/document"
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
//
// Yoziş registrning qulfi ostida (O39): ikkinçi qayta hisoblaş ham, asl yozuvning bekor qilinişi ham (document.RecalcLock)
// uning tugaşini kutadi. Tuzatiş kerakmi - avval qulfsiz qaraladi, yozişdan oldin esa hammasi qulf ostida qayta öqiladi.
//
// Taqiqlaş sanasi (O40) tuzatişning `registration_period` kuniga qaraydi: ötgan (yopilgan) davr yozuviga tuzatiş joriy davrda
// röyxatga olinadi. Shu kun yopilgan bölsa - period_locked. Yopilgan davrda qatori bor yetim tuzatişga tegilmaydi, soni
// javobda (`orphans_locked`).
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

	job := &recalcJob{cr: cr, regPeriod: regPeriod, from: from, to: to}
	res, err := job.run(r.Context(), s.Store)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type recalcJob struct {
	cr        *metadata.CalculationRegisterDef
	regPeriod time.Time
	from, to  *time.Time
}

type recalcPlan struct {
	rows    []storage.Record // yangi tuzatişlar
	shown   []map[string]any
	orphans []orphanSet
	locked  int // yopilgan davrda qatori bölgani uçun qoldirilgan yetim qatorlar
}

// orphanSet - asl yozuvi yöq tuzatişlar, bitta recorder_id. Öçiriş faqat recorder_id böyiça (AGENTS 8) - hammasi yoki heç biri.
type orphanSet struct {
	recorder string
	periods  []time.Time // registration_period
}

func (o orphanSet) checkLock(ctx context.Context, store any) error {
	for _, p := range o.periods {
		if err := document.CheckCorrectionLock(ctx, store, p); err != nil {
			return err
		}
	}
	return nil
}

// skipLocked - yopilgan davrdagi yetim tuzatişlarni rejadan çiqaradi: ular qayta hisoblaşni töxtatmaydi.
func (p *recalcPlan) skipLocked(ctx context.Context, store any) error {
	var open []orphanSet
	for _, o := range p.orphans {
		switch err := o.checkLock(ctx, store); {
		case err == nil:
			open = append(open, o)
		case errors.Is(err, storage.ErrPeriodLocked):
			p.locked += len(o.periods)
		default:
			return err
		}
	}
	p.orphans = open
	return nil
}

// checkLock - yoziladigan va öçiriladigan hamma tuzatiş oçiq davrda.
func (j *recalcJob) checkLock(ctx context.Context, store any, p *recalcPlan) error {
	if len(p.rows) > 0 {
		if err := document.CheckCorrectionLock(ctx, store, j.regPeriod); err != nil {
			return err
		}
	}
	for _, o := range p.orphans {
		if err := o.checkLock(ctx, store); err != nil {
			return err
		}
	}
	return nil
}

func (p *recalcPlan) empty() bool { return len(p.rows) == 0 && len(p.orphans) == 0 }

func (j *recalcJob) run(ctx context.Context, store storage.Engine) (map[string]any, error) {
	p, err := j.plan(ctx, store)
	if err != nil {
		return nil, err
	}
	if err := p.skipLocked(ctx, store); err != nil {
		return nil, err
	}
	removed := 0
	if !p.empty() {
		if err := j.checkLock(ctx, store, p); err != nil {
			return nil, err
		}
		if p, removed, err = j.write(ctx, store); err != nil {
			return nil, err
		}
	}
	res := map[string]any{"created": len(p.rows), "orphans_removed": removed, "corrections": p.shown}
	if p.locked > 0 {
		res["orphans_locked"] = p.locked
	}
	return res, nil
}

func (j *recalcJob) write(ctx context.Context, store storage.Engine) (p *recalcPlan, removed int, err error) {
	table := postgres.CalcRegisterTable(j.cr.Name)
	tx, err := store.BeginTx(ctx)
	if err != nil {
		return nil, 0, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()
	if err := tx.Lock(ctx, []storage.LockKey{document.RecalcLock(j.cr.Name)}); err != nil {
		return nil, 0, err
	}
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return nil, 0, err
	}
	if p, err = j.plan(ctx, rd); err != nil {
		return nil, 0, err
	}
	if err := p.skipLocked(ctx, tx); err != nil {
		return nil, 0, err
	}
	for _, o := range p.orphans {
		n, err := tx.DeleteWhere(ctx, table, []storage.Condition{
			{Column: "recorder_id", Op: storage.OpEq, Value: o.recorder}, {Column: "recorder_type", Op: storage.OpEq, Value: calcRecalcRecorder},
		})
		if err != nil {
			return nil, 0, fmt.Errorf("yetim tuzatishlarni o'chirishda xato: %w", err)
		}
		removed += int(n)
	}
	if len(p.rows) > 0 {
		if err := tx.BulkInsert(ctx, table, p.rows); err != nil {
			return nil, 0, fmt.Errorf("tuzatishlarni yozishda xato: %w", err)
		}
	}
	// Taqiqlaş sanasi Commit oldidan, uni özgartiruvçi kutadi (AGENTS 86).
	if err := storage.GuardSettings(ctx, tx, false); err != nil {
		return nil, 0, err
	}
	if err := j.checkLock(ctx, tx, p); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	committed = true
	return p, removed, nil
}

// plan - registrdagi yozuvlardan kerakli tuzatişlar; heç narsa yozmaydi.
func (j *recalcJob) plan(ctx context.Context, rd interface {
	Find(ctx context.Context, q storage.Query) ([]storage.Record, error)
}) (*recalcPlan, error) {
	cr := j.cr
	table := postgres.CalcRegisterTable(cr.Name)
	recs, err := rd.Find(ctx, storage.Query{Table: table, OrderBy: []string{"period_start", "id"}, Limit: translateMaxRows + 1})
	if err != nil {
		return nil, fmt.Errorf("calculation_register %q: o'qishda xato: %w", cr.Name, err)
	}
	if len(recs) > translateMaxRows {
		return nil, fmt.Errorf("calculation_register %q: %d dan ortiq yozuv", cr.Name, translateMaxRows)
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
		sums  map[string]decimal.Decimal
		count int
		orphanSet
	}
	corr := map[string]*corrInfo{}
	for _, rec := range recs {
		if rt, _ := rec.Fields["recorder_type"].(string); rt == calcRecalcRecorder {
			sid := fmt.Sprint(rec.Fields["source_id"])
			ci := corr[sid]
			if ci == nil {
				ci = &corrInfo{sums: map[string]decimal.Decimal{}, orphanSet: orphanSet{recorder: fmt.Sprint(rec.Fields["recorder_id"])}}
				corr[sid] = ci
			}
			ci.count++
			if p, ok := rec.Fields["registration_period"].(time.Time); ok {
				ci.periods = append(ci.periods, p)
			}
			for _, f := range cr.Resources {
				d, derr := decimal.NewFromString(fmt.Sprint(rec.Fields[f.Name]))
				if derr != nil {
					return nil, fmt.Errorf("resurs %q qiymati son emas: %w", f.Name, derr)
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
	out := []map[string]any{}
	for i, rec := range nominal {
		row := nominalRows[i]
		ct, _ := cr.Chart().Type(row.typ)
		if ct == nil || !ct.Prorate {
			continue
		}
		if j.from != nil && row.start.Before(*j.from) || j.to != nil && row.start.After(*j.to) {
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
				return nil, fmt.Errorf("resurs %q qiymati son emas: %w", f.Name, derr)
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
			return nil, ierr
		}
		lineNo := int64(1)
		if ci != nil {
			lineNo = int64(ci.count) + 1
		}
		fields := map[string]any{
			"calculation_type": row.typ, "period_start": row.start, "period_end": row.end, "registration_period": j.regPeriod,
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
	var orphans []orphanSet
	for sid, ci := range corr {
		if !nominalIDs[sid] {
			orphans = append(orphans, ci.orphanSet)
		}
	}
	sort.Slice(orphans, func(a, b int) bool { return orphans[a].recorder < orphans[b].recorder })

	return &recalcPlan{rows: newRecs, shown: out, orphans: orphans}, nil
}
