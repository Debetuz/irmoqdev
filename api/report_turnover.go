package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// turnoverMomentField — `RegisterTurnover` hisobotining davr oralig'i filtri (UI timestamp
// maydonini `moment__from` / `moment__to` parametrlariga aylantiradi).
const turnoverMomentField = "moment"

// runTurnoverReport — `RegisterTurnover.<Registr>` manbali hisobot (2026-09-19): davr bo'yicha
// kirim/chiqim/aylanma SQL'da (storage.Engine.ListRegisterPeriodTurnover — butun jadval xotiraga
// olinmaydi), keyin mavjud hisobot mexanizmi (guruhlash, tartib, format, diagramma) shu natija
// ustida ishlaydi. Filtr: registr o'lchovlari (tenglik) va moment__from/moment__to (RFC3339).
func (s *Server) runTurnoverReport(w http.ResponseWriter, r *http.Request, rep *metadata.ReportDef) {
	reg, err := s.lookupRegister(rep.SourceName)
	if err != nil {
		writeError(w, err)
		return
	}
	q := storage.RegisterPeriodTurnoverQuery{Register: reg.Name, Period: rep.Period, WithBalances: rep.Balances, FillGaps: rep.FillGaps, Limit: reportMaxRows + 1}
	for _, d := range reg.Dimensions {
		q.Dimensions = append(q.Dimensions, d.Name)
	}
	for _, f := range reg.Resources {
		q.Resources = append(q.Resources, f.Name)
	}
	filter := map[string]any{}
	for key, vals := range r.URL.Query() {
		if len(vals) == 0 || vals[0] == "" {
			continue
		}
		raw := vals[0]
		switch key {
		case turnoverMomentField + "__from", turnoverMomentField + "__to":
			t, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeError(w, fmt.Errorf("query parametri %q RFC3339 sifatida tahlil qilinmadi: %w", key, err))
				return
			}
			if strings.HasSuffix(key, "__from") {
				q.From = &t
			} else {
				q.To = &t
			}
		default:
			f, ok := reg.Dim(key)
			if !ok {
				writeError(w, fmt.Errorf("noma'lum query parametri %q (registr o'lchovi emas)", key))
				return
			}
			v, err := parseQueryValue(f, raw)
			if err != nil {
				writeError(w, fmt.Errorf("query parametri %q: %w", key, err))
				return
			}
			filter[key] = v
		}
	}
	if q.From != nil && q.To != nil && q.To.Before(*q.From) {
		writeError(w, fmt.Errorf("davr oxiri boshidan oldin bo'lishi mumkin emas"))
		return
	}
	// RLS: registr o'lchovlari bo'yicha foydalanuvchi doirasi (mijoz filtri bilan birlashadi).
	sc := principalOf(r).scope(metadata.PermRegisters, s.canonicalName(metadata.PermRegisters, reg.Name), metadata.ActionRead)
	scoped, deny, err := sc.filterMap()
	if err != nil {
		writeRowForbidden(w, err)
		return
	}
	for k, v := range scoped {
		if cur, has := filter[k]; has && fmt.Sprint(cur) != fmt.Sprint(v) {
			deny = true
		}
		filter[k] = v
	}
	if len(filter) > 0 {
		q.Filter = filter
	}
	var rows []storage.RegisterPeriodTurnoverRow
	if !deny {
		if rows, err = s.Store.ListRegisterPeriodTurnover(r.Context(), q); err != nil {
			writeError(w, fmt.Errorf("report %q: davr bo'yicha aylanmada xato: %w", rep.Name, err))
			return
		}
	}
	if len(rows) > reportMaxRows {
		writeError(w, fmt.Errorf("report %q: %d dan ortiq qator — filtr bering (?maydon=qiymat)", rep.Name, reportMaxRows))
		return
	}
	recs := make([]storage.Record, len(rows))
	for i, row := range rows {
		fields := map[string]any{"period": row.Period}
		for n, v := range row.Dims {
			fields[n] = v
		}
		for _, f := range reg.Resources {
			fields[f.Name+"_receipt"] = reportResourceValue(f, row.Receipt[f.Name])
			fields[f.Name+"_expense"] = reportResourceValue(f, row.Expense[f.Name])
			fields[f.Name+"_turnover"] = reportResourceValue(f, row.Turnover[f.Name])
			if rep.Balances {
				fields[f.Name+"_opening"] = reportResourceValue(f, row.Opening[f.Name])
				fields[f.Name+"_closing"] = reportResourceValue(f, row.Closing[f.Name])
			}
		}
		recs[i] = storage.Record{Fields: fields}
	}
	res, err := buildReportResult(rep, recs, len(recs))
	if err != nil {
		writeError(w, err)
		return
	}
	s.pivotLabels(r.Context(), res)
	s.hideReportColumns(r.Context(), rep, res)
	writeJSON(w, http.StatusOK, res)
}

// reportResourceValue — storage'dan kelgan aniq decimal matnni resurs shkalasiga keltiradi
// (backend'lar "10" / "10.000" turlicha qaytarishi mumkin); butun resurs — int64.
func reportResourceValue(f metadata.FieldDef, text string) any {
	d, err := decimal.NewFromString(text)
	if err != nil {
		return text
	}
	if f.Type == metadata.TypeInt64 {
		return d.IntPart()
	}
	return d.StringFixed(int32(f.Scale))
}

// overrideEdgeTotals — RegisterTurnover hisobotida `<res>_opening` / `<res>_closing` "Итого" qiymati davrlar
// bo'yicha yig'indi EMAS (bu ma'nosiz): boshlang'ich qoldiq = BIRINCHI davrning barcha qatorlari boshlang'ich
// qoldig'i yig'indisi, oxirgi qoldiq = SO'NGGI davrniki (manba qatorlaridan, aniq decimal). Guruhlash kaliti
// `period` bo'lishi metadata'da tekshirilgan.
func overrideEdgeTotals(rep *metadata.ReportDef, recs []storage.Record, totals map[string]any) error {
	if rep.SourceKind != "register_turnover" || !rep.Balances || len(recs) == 0 {
		return nil
	}
	first, last := "", ""
	for _, r := range recs {
		p, _ := r.Fields["period"].(string)
		if first == "" || p < first {
			first = p
		}
		if p > last {
			last = p
		}
	}
	for _, name := range rep.Totals {
		var edge string
		switch {
		case strings.HasSuffix(name, "_opening"):
			edge = first
		case strings.HasSuffix(name, "_closing"):
			edge = last
		default:
			continue
		}
		f, _ := rep.Field(name)
		sum := decimal.Zero
		var isum int64
		for _, r := range recs {
			if p, _ := r.Fields["period"].(string); p != edge {
				continue
			}
			if f.Type == metadata.TypeInt64 {
				n, err := toInt64(r.Fields[name])
				if err != nil {
					return fmt.Errorf("report %q: %q: %w", rep.Name, name, err)
				}
				isum += n
				continue
			}
			d, err := toDecimal(r.Fields[name])
			if err != nil {
				return fmt.Errorf("report %q: %q: %w", rep.Name, name, err)
			}
			sum = sum.Add(d)
		}
		if f.Type == metadata.TypeInt64 {
			totals[name] = isum
		} else {
			totals[name] = sum.StringFixed(int32(f.Scale))
		}
	}
	return nil
}
