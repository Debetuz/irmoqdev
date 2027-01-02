package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ko'p hisoblar rejasi tarjimasi — runtime (2026-10-02, ChartOfAccountsMappingDef):
//
//	GET /api/v1/chart-mappings/{name}                        — mapping tavsifi (manba/nishon reja, yozuvlar)
//	GET /api/v1/chart-mappings/{name}/translate?ledger=Journal&from=..&to=..&aggregate=true
//
// translate: manba rejaga (mapping.source_chart) bog'langan buxgalteriya registri provodkalari nishon rejadagi
// provodkaga tarjima qilinadi (mapping + ixtiyoriy Tengo skripti, qarang businesslogic/mapping.go). BAZAGA YOZILMAYDI
// — natija ko'rinishi (hisobot). aggregate=true — (nishon debet, nishon kredit) juftligi bo'yicha resurslar ANIQ
// yig'indisi. Dasturda qo'shilgan (oldindan belgilanmagan, nomsiz) hisobga tegadigan provodkalar tarjima
// qilinmaydi — "untranslated" ro'yxatida sababi bilan qaytadi (mapping faqat sxemadagi hisob nomlari bo'yicha).

const translateMaxRows = 100000

func (s *Server) lookupMapping(name string) (*metadata.ChartOfAccountsMappingDef, error) {
	m, ok := s.reg().ChartOfAccountsMapping(name)
	if !ok {
		return nil, fmt.Errorf("%w: chart_of_accounts_mapping %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return m, nil
}

func (s *Server) handleMappingGet(w http.ResponseWriter, r *http.Request) {
	m, err := s.lookupMapping(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mappingJSON(m, true))
}

func mappingJSON(m *metadata.ChartOfAccountsMappingDef, withEntries bool) map[string]any {
	out := map[string]any{"name": m.Name, "source_chart": m.SourceChartName, "target_chart": m.TargetChartName, "entries_count": len(m.Entries)}
	if withEntries {
		entries := make([]map[string]any, len(m.Entries))
		for i, e := range m.Entries {
			entries[i] = map[string]any{"source": nonNil(e.SourceNames), "target": e.TargetName, "has_script": e.TengoScript != ""}
		}
		out["entries"] = entries
	}
	return out
}

func (s *Server) mappingsJSON() []map[string]any {
	names := make([]string, 0, len(s.reg().ChartsOfAccountsMappings))
	for n := range s.reg().ChartsOfAccountsMappings {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]map[string]any, 0, len(names))
	for _, n := range names {
		out = append(out, mappingJSON(s.reg().ChartsOfAccountsMappings[n], false))
	}
	return out
}

func (s *Server) handleMappingTranslate(w http.ResponseWriter, r *http.Request) {
	m, err := s.lookupMapping(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	q := r.URL.Query()
	ledgerName := q.Get("ledger")
	ar, ok := s.reg().AccountingRegister(ledgerName)
	// mappings: run registrni öqiş huquqi emas (O132). Huquq nom tekşiruvidan oldin: yöq va yopiq registr bir xil javob beradi (O237).
	if ledgerName != "" && !principalOf(r).can(metadata.PermAccountingRegisters, ledgerName, metadata.ActionRead) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "bu amal uchun ruxsat yo'q", "code": "forbidden"})
		return
	}
	if !ok {
		writeError(w, fmt.Errorf("query parametri \"ledger\" majburiy va sxemadagi buxgalteriya registri bo'lishi kerak, olingani: %q", ledgerName))
		return
	}
	src, tgt := m.SourceChart(), m.TargetChart()
	if ar.Chart() != src {
		writeError(w, fmt.Errorf("ledger %q hisoblar rejasi %q — mapping %q manbasi %q bilan mos emas", ar.Name, chartName(ar.Chart()), m.Name, chartName(src)))
		return
	}
	aggregate := false
	if v := q.Get("aggregate"); v != "" {
		if aggregate = v == "true"; v != "true" && v != "false" {
			writeError(w, fmt.Errorf("query parametri \"aggregate\" true yoki false bo'lishi kerak"))
			return
		}
	}
	var conds []storage.Condition
	for key, op := range map[string]storage.Op{"from": storage.OpGte, "to": storage.OpLte} {
		if raw := q.Get(key); raw != "" {
			t, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeError(w, fmt.Errorf("query parametri %q RFC3339 bo'lishi kerak: %w", key, err))
				return
			}
			conds = append(conds, storage.Condition{Column: "period", Op: op, Value: t})
		}
	}
	acc, err := s.ledgerAllowed(r.Context(), principalOf(r), ar) // qator çeklovi - /ledgers/{name} dagidek
	if err != nil {
		writeError(w, err)
		return
	}
	deny := false
	if !acc.Unrestricted {
		var cond storage.Condition
		if cond, deny = ledgerScopeCond(acc); !deny {
			conds = append(conds, cond)
		}
	}
	var recs []storage.Record
	if !deny {
		recs, err = s.Store.Find(r.Context(), storage.Query{Table: postgres.LedgerTable(ar.Name), Where: conds, OrderBy: []string{"period", "id"}, Limit: translateMaxRows + 1})
	}
	if err != nil {
		writeError(w, fmt.Errorf("ledger %q: o'qishda xato: %w", ar.Name, err))
		return
	}
	if len(recs) > translateMaxRows {
		writeError(w, fmt.Errorf("ledger %q: %d dan ortiq provodka — davr bering (?from=&to=)", ar.Name, translateMaxRows))
		return
	}

	nameByID := map[string]string{}
	for _, a := range src.OrderedAccounts() {
		nameByID[strings.ToLower(src.AccountID(a.Name).String())] = a.Name
	}
	resources := make([]string, 0, len(ar.Resources))
	for _, f := range ar.Resources {
		resources = append(resources, f.Name)
	}
	accountJSON := func(name string) map[string]any {
		a, _ := tgt.Account(name)
		if a == nil {
			return map[string]any{"name": name}
		}
		return map[string]any{"name": a.Name, "code": a.Code, "title": a.Title}
	}
	type agg struct {
		debit, credit string
		sums          map[string]decimal.Decimal
		count         int
	}
	groups := map[string]*agg{}
	var gorder []string
	entries := []map[string]any{}
	untranslated := []map[string]any{}
	for _, rec := range recs {
		dName, dOK := nameByID[strings.ToLower(fmt.Sprint(rec.Fields["debit_account"]))]
		cName, cOK := nameByID[strings.ToLower(fmt.Sprint(rec.Fields["credit_account"]))]
		if oneSided(rec) {
			untranslated = append(untranslated, map[string]any{"id": rec.ID, "reason": oneSidedReason})
			continue
		}
		if !dOK || !cOK {
			untranslated = append(untranslated, map[string]any{"id": rec.ID, "reason": "hisob oldindan belgilanmagan (nomsiz) — mapping faqat sxemadagi hisob nomlari bo'yicha"})
			continue
		}
		in := businesslogic.TranslateInput{
			Debit: dName, Credit: cName, RecorderID: fmt.Sprint(rec.Fields["recorder_id"]), RecorderType: fmt.Sprint(rec.Fields["recorder_type"]),
			SubcontoDt: parseSubconto(rec.Fields["subconto_dt"]), SubcontoCt: parseSubconto(rec.Fields["subconto_ct"]),
			Resources: map[string]string{},
		}
		if t, ok := rec.Fields["period"].(time.Time); ok {
			in.Period = t.UTC().Format(time.RFC3339Nano)
		}
		for _, rn := range resources {
			in.Resources[rn] = fmt.Sprint(rec.Field(rn))
		}
		translated, err := businesslogic.TranslateEntryWith(s.reg(), m, in)
		if err != nil {
			untranslated = append(untranslated, map[string]any{"id": rec.ID, "reason": err.Error()})
			continue
		}
		mixed := ""
		for _, te := range translated {
			if mixed = mixedTarget(tgt, te); mixed != "" {
				break
			}
		}
		if mixed != "" { // yozişda (materialize) ham rad etiladi
			untranslated = append(untranslated, map[string]any{"id": rec.ID, "reason": mixed})
			continue
		}
		for _, te := range translated {
			if aggregate {
				key := te.Debit + "\x1f" + te.Credit
				g, ok := groups[key]
				if !ok {
					g = &agg{debit: te.Debit, credit: te.Credit, sums: map[string]decimal.Decimal{}}
					groups[key] = g
					gorder = append(gorder, key)
				}
				g.count++
				for _, rn := range resources {
					d, derr := decimal.NewFromString(te.Resources[rn])
					if derr != nil {
						writeError(w, fmt.Errorf("resurs %q qiymati son emas: %w", rn, derr))
						return
					}
					g.sums[rn] = g.sums[rn].Add(d)
				}
				continue
			}
			entries = append(entries, map[string]any{
				"id": rec.ID, "period": in.Period, "recorder_id": in.RecorderID, "recorder_type": in.RecorderType,
				"debit": accountJSON(te.Debit), "credit": accountJSON(te.Credit),
				"source_debit": te.SourceDebit, "source_credit": te.SourceCredit,
				"subconto_dt": te.SubcontoDt, "subconto_ct": te.SubcontoCt, "resources": te.Resources, "from_script": te.FromScript,
			})
		}
	}
	res := map[string]any{"mapping": m.Name, "ledger": ar.Name, "untranslated": untranslated}
	if aggregate {
		sort.Strings(gorder)
		rows := make([]map[string]any, 0, len(gorder))
		for _, k := range gorder {
			g := groups[k]
			sums := make(map[string]string, len(resources))
			for _, rn := range resources {
				f, _ := ar.Res(rn)
				if f.Type == metadata.TypeDecimal {
					sums[rn] = g.sums[rn].StringFixed(int32(f.Scale))
				} else {
					sums[rn] = g.sums[rn].String()
				}
			}
			rows = append(rows, map[string]any{"debit": accountJSON(g.debit), "credit": accountJSON(g.credit), "resources": sums, "count": g.count})
		}
		res["aggregate"] = rows
	} else {
		res["entries"] = entries
	}
	writeJSON(w, http.StatusOK, res)
}

func chartName(c *metadata.ChartOfAccountsDef) string {
	if c == nil {
		return ""
	}
	return c.Name
}

// parseSubconto — ledger'dagi subconto_dt/subconto_ct (kanonik JSON matn) -> xarita.
func parseSubconto(v any) map[string]string {
	out := map[string]string{}
	switch x := v.(type) {
	case string:
		_ = json.Unmarshal([]byte(x), &out)
	case []byte:
		_ = json.Unmarshal(x, &out)
	}
	return out
}
