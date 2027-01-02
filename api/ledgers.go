package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

func (s *Server) lookupLedger(name string) (*metadata.AccountingRegisterDef, error) {
	ar, ok := s.reg().AccountingRegister(name)
	if !ok {
		return nil, fmt.Errorf("%w: accounting_register %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return ar, nil
}

// ledgerKnownFields — Resources+Attributes + implicit (recorder_id/
// recorder_type/period/debit_account/credit_account) — filtrlash uchun.
// subconto_dt/subconto_ct ATAYLAB bu yerda YO'Q — ular JSON matn, oddiy
// tenglik filtri bilan mazmunli qidiruv bermaydi (kelajakdagi ish).
func ledgerKnownFields(ar *metadata.AccountingRegisterDef) map[string]metadata.FieldDef {
	known := make(map[string]metadata.FieldDef)
	for _, f := range ar.Resources {
		known[f.Name] = f
	}
	for _, f := range ar.Attributes {
		known[f.Name] = f
	}
	known["recorder_id"] = implicitStringField("recorder_id")
	known["recorder_type"] = implicitStringField("recorder_type")
	known["period"] = implicitTimestampField("period")
	known["debit_account"] = implicitStringField("debit_account")
	known["credit_account"] = implicitStringField("credit_account")
	return known
}

// ledgerRecordJSON — recordJSON bilan bir xil, lekin subconto_dt/subconto_ct
// ustunlarini (DB'da kanonik JSON MATN sifatida saqlanadi — qarang
// businesslogic/ledger.go, marshalSubconto) qayta-kodlanmagan JSON obyekt
// sifatida qo'shadi (aks holda mijoz ikki marta kodlangan matn olar edi).
func ledgerRecordJSON(rec storage.Record) map[string]any {
	out := recordJSON(rec)
	for _, col := range []string{"subconto_dt", "subconto_ct"} {
		s, ok := out[col].(string)
		if !ok {
			continue
		}
		var m map[string]string
		if err := json.Unmarshal([]byte(s), &m); err == nil {
			out[col] = m
		}
	}
	return out
}

// GET /api/v1/ledgers/{name}?debit_account=...&credit_account=...&
// recorder_id=...&period=...&limit=N&offset=M
//
// Tartib — "period", so'ng "id" (registers.go'dagi bilan bir xil sabab:
// offset sahifalari barqaror bo'lishi uchun unikal tie-breaker).
//
// FAQAT O'QISH — bu ledger'ga yozish MUMKIN EMAS bu API orqali: provodkalar
// FAQAT Document.Post orkestratsiyasi (entries.<Nom>.add) orqali yoziladi
// (qarang doc.go). Xom provodka qatorlarini emas, tayyor aylanma-saldoni
// kerak bo'lsa — qarang handleLedgerBalances (POST .../balances).
func (s *Server) handleLedgerFind(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	ar, err := s.lookupLedger(name)
	if err != nil {
		writeError(w, err)
		return
	}

	q := storage.Query{Table: postgres.LedgerTable(ar.Name), OrderBy: []string{"period", "id"}}
	if err := applyListFilters(&q, r, ledgerKnownFields(ar)); err != nil {
		writeError(w, err)
		return
	}
	if !s.applyLedgerScope(w, r, &q, ar) {
		return
	}

	recs, err := s.Store.Find(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("ledger %q: o'qishda xato: %w", ar.Name, err))
		return
	}
	out := make([]map[string]any, len(recs))
	for i, rec := range recs {
		out[i] = ledgerRecordJSON(rec)
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/v1/ledgers/{name}/balances — storage.Engine.
// BatchGetLedgerBalances ustidan yupqa qobiq (Bosqich E kengaytmasi,
// 2026-09-09 — avval bu yerda HECH QANDAY "balans" so'rovi yo'q edi, qarang
// doc.go eski "Hali ochiq" bandi). Tana: {"resources": ["amount"],
// "accounts": ["acc_cash", "acc_expense"], "as_of": "2026-01-01T00:00:00Z"
// (ixtiyoriy)} — "accounts" hisob NOMI (charts.go bilan bir xil konvensiya),
// UUID EMAS. Natija — so'ralgan "accounts" bilan BIR XIL tartibda massiv,
// har biri debit/kredit/net (Debit − Kredit, SQL NUMERIC ayirish orqali,
// qarang storage.LedgerBalance doc-izohi) yig'indisi bilan (topilmagan
// hisob uchun Found=false, xaritalar bo'sh — "provodka bo'lmagan" bilan
// "qoldiq nolga teng"ni farqlash, BatchGetBalances bilan bir xil semantika).
func (s *Server) handleLedgerBalances(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	var req ledgerBalanceQueryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}

	ar, lq, accountNames, err := buildLedgerBalanceQuery(s.reg(), name, req, posting.NewAccountResolver(r.Context(), s.reg(), s.Store))
	if err != nil {
		writeError(w, err)
		return
	}

	sq := lq
	var groups map[string][]string // guruh hisob ID -> avlod barg hisoblar ID
	if req.Rollup {
		var err error
		if groups, sq.Accounts, err = s.expandGroupAccounts(r.Context(), ar, lq.Accounts); err != nil {
			writeError(w, err)
			return
		}
	}
	acc, err := s.ledgerAllowed(r.Context(), principalOf(r), ar)
	if err != nil {
		writeError(w, err)
		return
	}
	if !acc.Unrestricted {
		if len(acc.Sub) > 0 { // subkonto bo'yicha cheklov hisob balansiga ifodalanmaydi (fail-closed)
			writeRowForbidden(w, fmt.Errorf("subkonto bo'yicha cheklangan foydalanuvchiga hisob balansi ochilmaydi (aylanma-saldo subkonto bilan)"))
			return
		}
		ok := map[string]bool{}
		for _, id := range acc.IDs {
			ok[id] = true
		}
		for _, id := range sq.Accounts {
			if !ok[strings.ToLower(id)] {
				writeRowForbidden(w, nil)
				return
			}
		}
	}
	balances, err := s.Store.BatchGetLedgerBalances(r.Context(), sq)
	if err != nil {
		writeError(w, fmt.Errorf("ledger %q: balans so'rovida xato: %w", ar.Name, err))
		return
	}
	if len(groups) > 0 {
		rollupBalances(ar, lq.Resources, groups, balances)
	}
	writeJSON(w, http.StatusOK, ledgerBalanceResults(lq, accountNames, balances))
}

// ledgerTurnoverRequest — POST .../turnover tanasi (aylanma-saldo, subconto
// kesimida, 2026-09-19). Hammasi ixtiyoriy: resources bo'sh bo'lsa — ledgerning
// barcha resurslari; accounts bo'sh bo'lsa — barcha hisoblar; by bo'sh bo'lsa —
// faqat hisob kesimi.
type ledgerTurnoverRequest struct {
	Resources []string          `json:"resources"`
	Accounts  []string          `json:"accounts"` // hisob nomi, kodi yoki ID
	By        []string          `json:"by"`       // guruhlanadigan subconto turlari
	Subconto  map[string]string `json:"subconto"` // filtr: tur -> qiymat
	From      *string           `json:"from"`     // RFC3339, ochilish qoldig'i shu sanadan OLDIN
	To        *string           `json:"to"`       // RFC3339, shu sanagacha (kiritilgan)
	HideZero  bool              `json:"hide_zero"`
	Limit     int               `json:"limit"`
	Offset    int               `json:"offset"`
}

// POST /api/v1/ledgers/{name}/turnover — storage.Engine.ListLedgerTurnover
// ustidan yupqa qobiq. Natija — massiv: har qator {account (ID), subconto
// {tur: qiymat}, opening/debit/credit/closing {resurs: decimal matn}}.
// opening va closing — net (Debit − Kredit; manfiy = kredit qoldig'i).
func (s *Server) handleLedgerTurnover(w http.ResponseWriter, r *http.Request) {
	ar, err := s.lookupLedger(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req ledgerTurnoverRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	q, err := buildLedgerTurnoverQuery(s.reg(), ar, req, posting.NewAccountResolver(r.Context(), s.reg(), s.Store))
	if err != nil {
		writeError(w, err)
		return
	}
	acc, err := s.ledgerAllowed(r.Context(), principalOf(r), ar)
	if err != nil {
		writeError(w, err)
		return
	}
	allowed := acc.IDs
	if !acc.Unrestricted && len(acc.Sub) > 0 {
		// Subkonto bo'yicha doira: faqat BITTA qoida va hisob qoidalarisiz — aylanma shu subkonto filtri bilan (aks holda 403).
		if len(acc.Sub) != 1 || len(acc.IDs) > 0 {
			writeRowForbidden(w, fmt.Errorf("aylanma-saldo faqat bitta subkonto qoidasi bilan cheklangan foydalanuvchiga ochiq"))
			return
		}
		sv := acc.Sub[0]
		if cur, has := q.Subconto[sv.Type]; has && cur != sv.Value {
			writeJSON(w, http.StatusOK, []map[string]any{})
			return
		}
		if q.Subconto == nil {
			q.Subconto = map[string]string{}
		}
		q.Subconto[sv.Type] = sv.Value
	} else if !acc.Unrestricted {
		if len(q.Accounts) == 0 { // hisoblar ko'rsatilmagan — ruxsat etilganlargacha toraytiriladi
			if len(allowed) == 0 {
				writeJSON(w, http.StatusOK, []map[string]any{})
				return
			}
			q.Accounts = allowed
		} else {
			ok := map[string]bool{}
			for _, id := range allowed {
				ok[id] = true
			}
			for _, id := range q.Accounts {
				if !ok[strings.ToLower(id)] {
					writeRowForbidden(w, nil)
					return
				}
			}
		}
	}
	rows, err := s.Store.ListLedgerTurnover(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("ledger %q: aylanma-saldo so'rovida xato: %w", ar.Name, err))
		return
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		out[i] = map[string]any{
			"account": row.Account, "subconto": row.Subconto,
			"opening": row.Opening, "debit": row.DebitTurnover, "credit": row.CreditTurnover, "closing": row.Closing,
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func buildLedgerTurnoverQuery(reg *metadata.SchemaRegistry, ar *metadata.AccountingRegisterDef, req ledgerTurnoverRequest, resolve businesslogic.AccountResolver) (storage.LedgerTurnoverQuery, error) {
	q := storage.LedgerTurnoverQuery{Ledger: ar.Name, HideZero: req.HideZero, Limit: req.Limit, Offset: req.Offset, SubcontoBy: req.By, Subconto: req.Subconto}
	if req.Limit < 0 || req.Offset < 0 {
		return q, fmt.Errorf("ledger %q: limit/offset manfiy bo'lishi mumkin emas", ar.Name)
	}
	for _, f := range ar.Resources {
		q.Resources = append(q.Resources, f.Name)
	}
	if len(req.Resources) > 0 {
		known := map[string]bool{}
		for _, n := range q.Resources {
			known[n] = true
		}
		for _, n := range req.Resources {
			if !known[n] {
				return q, fmt.Errorf("ledger %q: noma'lum resurs %q", ar.Name, n)
			}
		}
		q.Resources = req.Resources
	}
	for _, t := range req.By {
		if _, ok := reg.SubcontoTypes[t]; !ok {
			return q, fmt.Errorf("ledger %q: noma'lum subconto turi %q (\"by\")", ar.Name, t)
		}
	}
	for t, v := range req.Subconto {
		if _, ok := reg.SubcontoTypes[t]; !ok {
			return q, fmt.Errorf("ledger %q: noma'lum subconto turi %q (\"subconto\" filtri)", ar.Name, t)
		}
		req.Subconto[t] = metadata.CanonicalUUID(v) // provodkada yagona yozuvda (O237)
	}
	chart := ar.Chart()
	if chart == nil {
		return q, fmt.Errorf("ledger %q: hisoblar rejasi bog'lanmagan", ar.Name)
	}
	for _, accRef := range req.Accounts {
		a, ok, err := resolve(chart.Name, accRef)
		if err != nil {
			return q, fmt.Errorf("ledger %q: %w", ar.Name, err)
		}
		if !ok {
			return q, fmt.Errorf("ledger %q: hisoblar rejasi %q'da noma'lum hisob %q", ar.Name, chart.Name, accRef)
		}
		q.Accounts = append(q.Accounts, a.ID)
	}
	parse := func(name string, v *string) (*time.Time, error) {
		if v == nil || *v == "" {
			return nil, nil
		}
		t, err := time.Parse(time.RFC3339, *v)
		if err != nil {
			return nil, fmt.Errorf("ledger %q: %q RFC3339 sifatida tahlil qilinmadi: %w", ar.Name, name, err)
		}
		return &t, nil
	}
	var err error
	if q.From, err = parse("from", req.From); err != nil {
		return q, err
	}
	if q.To, err = parse("to", req.To); err != nil {
		return q, err
	}
	return q, nil
}

// expandGroupAccounts — so'ralgan hisoblar ichidagi GURUH hisoblarni ularning barcha barg avlodlariga
// yoyadi (hisoblar rejasi bazadan: parent_id). Qaytaradi: guruh ID -> avlod barglar va storage so'roviga
// beriladigan (asl hisoblar + avlodlar, takrorsiz) ro'yxat.
func (s *Server) expandGroupAccounts(ctx context.Context, ar *metadata.AccountingRegisterDef, ids []string) (map[string][]string, []string, error) {
	chart := ar.Chart()
	if chart == nil {
		return nil, nil, fmt.Errorf("ledger %q: hisoblar rejasi bog'lanmagan", ar.Name)
	}
	recs, err := s.chartRecords(ctx, chart)
	if err != nil {
		return nil, nil, err
	}
	children := map[string][]string{}
	isGroup := map[string]bool{}
	for _, r := range recs {
		id := strings.ToLower(r.ID)
		g, _ := r.Fields["is_group"].(bool)
		isGroup[id] = g
		if p, _ := r.Fields["parent_id"].(string); p != "" {
			children[strings.ToLower(p)] = append(children[strings.ToLower(p)], id)
		}
	}
	var leaves func(id string, seen map[string]bool) []string
	leaves = func(id string, seen map[string]bool) []string {
		if seen[id] {
			return nil
		}
		seen[id] = true
		if !isGroup[id] {
			return []string{id}
		}
		var out []string
		for _, c := range children[id] {
			out = append(out, leaves(c, seen)...)
		}
		return out
	}
	groups := map[string][]string{}
	all := append([]string{}, ids...)
	have := map[string]bool{}
	for _, id := range ids {
		have[strings.ToLower(id)] = true
	}
	for _, id := range ids {
		lid := strings.ToLower(id)
		if !isGroup[lid] {
			continue
		}
		ls := leaves(lid, map[string]bool{})
		groups[lid] = ls
		for _, leaf := range ls {
			if !have[leaf] {
				have[leaf] = true
				all = append(all, leaf)
			}
		}
	}
	return groups, all, nil
}

// rollupBalances — guruh hisoblar balansini avlod barglar balanslarining ANIQ yig'indisi sifatida
// balances xaritasiga yozadi (decimal, resurs shkalasi bilan). Hech bir avlodda provodka bo'lmasa —
// guruh "topilmadi" (xaritaga yozilmaydi).
func rollupBalances(ar *metadata.AccountingRegisterDef, resources []string, groups map[string][]string, balances map[string]storage.LedgerBalance) {
	for gid, leaves := range groups {
		found := false
		dt, ct := map[string]decimal.Decimal{}, map[string]decimal.Decimal{}
		for _, leaf := range leaves {
			b, ok := balances[leaf]
			if !ok {
				continue
			}
			found = true
			for _, res := range resources {
				if d, err := decimal.NewFromString(b.Debit[res]); err == nil {
					dt[res] = dt[res].Add(d)
				}
				if c, err := decimal.NewFromString(b.Credit[res]); err == nil {
					ct[res] = ct[res].Add(c)
				}
			}
		}
		if !found {
			continue
		}
		out := storage.LedgerBalance{Debit: map[string]string{}, Credit: map[string]string{}, Net: map[string]string{}}
		for _, res := range resources {
			scale := int32(0)
			if f, ok := ar.Res(res); ok && f.Type == metadata.TypeDecimal {
				scale = int32(f.Scale)
			}
			out.Debit[res], out.Credit[res] = dt[res].StringFixed(scale), ct[res].StringFixed(scale)
			out.Net[res] = dt[res].Sub(ct[res]).StringFixed(scale)
		}
		balances[gid] = out
	}
}
