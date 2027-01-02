package sqlgen

import (
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Virtual jadvallar SQL'i (so'rov tili 4-bosqich). Semantika MAVJUD generatorlar bilan bir xil (testlarda ListBalances/
// ListRegisterTurnover/SliceLast natijalari bilan solishtiriladi):
//   - Balance: qoldiq = yo'nalish bo'yicha ishoralangan yig'indi (receipt +, expense −); jamlanma bo'lsa: oldingi oylar jamlanmadan
//     (month < AsOf oyi) + oy "dumi" harakatlardan (oy boshi <= period <= AsOf); AsOf NULL — jamlanmaning o'zi / barcha harakatlar.
//   - Turnover: [From, To] davr harakatlari, kirim/chiqim ALOHIDA (jamlanma sof ishorali — kirim/chiqimni ajratmaydi), aylanma = kirim − chiqim.
//   - SliceLast: har o'lchov kaliti bo'yicha period <= AsOf bo'lgan eng so'nggi qator.
// Qiymatlar (sana) parametrdan olinadi: oy kaliti va jamlanma tanlovi qiymatga bog'liq.

func (g *gen) virtual(v *storage.PlanVirtual) (string, error) {
	switch v.Kind {
	case "register_balance":
		return g.vBalance(v)
	case "register_turnover":
		return g.vTurnover(v)
	case "register_balance_turnover":
		return g.vBalanceAndTurnover(v)
	case "info_slice_last":
		return g.vSliceLast(v)
	case "ledger_balance", "ledger_turnover":
		return g.vLedger(v)
	case "ledger_turnover_drcr":
		return g.vLedgerDrCr(v)
	case "ledger_balance_turnover":
		return g.vLedgerBT(v)
	}
	return "", fmt.Errorf("sqlgen: noma'lum virtual jadval %q", v.Kind)
}

// constDate — virtual jadval sana argumentining QIYMATI (nil/NULL — ok=false).
func (g *gen) constDate(e storage.PlanExpr) (time.Time, bool, error) {
	switch x := e.(type) {
	case nil:
		return time.Time{}, false, nil
	case *storage.PLiteral:
		if x.T.Kind == storage.ValNull {
			return time.Time{}, false, nil
		}
	case *storage.PParam:
		i, ok := g.pidx[x.Name]
		if !ok {
			return time.Time{}, false, fmt.Errorf("sqlgen: &%s parametri rejada yo'q", x.Name)
		}
		if g.bound == nil {
			return time.Time{}, false, fmt.Errorf("sqlgen: virtual jadval uchun &%s qiymati kerak (Generate'ga bound bering)", x.Name)
		}
		if err := g.scalarOnly(i, x.Name); err != nil {
			return time.Time{}, false, err
		}
		if g.bound[i] == nil {
			return time.Time{}, false, nil
		}
		if t, ok := g.bound[i].(time.Time); ok {
			return t, true, nil
		}
		return time.Time{}, false, fmt.Errorf("sqlgen: &%s vaqt bo'lishi kerak, olingan %T", x.Name, g.bound[i])
	}
	return time.Time{}, false, fmt.Errorf("sqlgen: virtual jadval sanasi parametr yoki NULL bo'lishi kerak")
}

// until - davr oxiri bilan soliştiriş: odatda oxirgi lahza ham kiradi.
func until(v *storage.PlanVirtual) string {
	if v.ExclusiveEnd {
		return " < "
	}
	return " <= "
}

// cond — virtual jadval sharti (o'lchovlar taxallussiz yoziladi).
func (g *gen) cond(v *storage.PlanVirtual) (string, error) {
	if v.Cond == nil {
		return "", nil
	}
	saved := g.bare
	g.bare = v.CondAlias
	defer func() { g.bare = saved }()
	op, err := g.expr(v.Cond)
	return op.SQL, err
}

func where(parts ...string) string {
	var ps []string
	for _, p := range parts {
		if p != "" {
			ps = append(ps, p)
		}
	}
	if len(ps) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(ps, " AND ")
}

func idents(cols []storage.PlanColumn) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = Ident(c.Name)
	}
	return out
}

func tsType() storage.ColType  { return storage.ColType{Kind: storage.ValTimestamp} }
func strType() storage.ColType { return storage.ColType{Kind: storage.ValString} }

// zero — resurs turidagi nol (decimal — shkalali matn, SQLite'da ham).
func (g *gen) zero(t storage.ColType) string {
	if t.Kind == storage.ValInt {
		return "0"
	}
	return g.d.Cast(Operand{SQL: "0", T: storage.ColType{Kind: storage.ValInt}}, t)
}

// signed — resursning yo'nalish bo'yicha ishoralangan qiymati (receipt +, expense −).
func (g *gen) signed(r storage.PlanColumn) string {
	col := Ident(r.Name)
	neg := "(-" + col + ")"
	if r.Type.Kind != storage.ValInt {
		neg = g.d.Neg(Operand{SQL: col, T: r.Type}, r.Type)
	}
	return "CASE WHEN " + Ident("movement_kind") + " = 'receipt' THEN " + col + " ELSE " + neg + " END"
}

func (g *gen) sum(sql string, t storage.ColType) (string, error) {
	return g.d.Agg("SUM", false, &Operand{SQL: sql, T: t}, t)
}

func (g *gen) vBalance(v *storage.PlanVirtual) (string, error) {
	asOf, hasAsOf, err := g.constDate(v.AsOf)
	if err != nil {
		return "", err
	}
	if hasAsOf {
		asOf = asOf.Round(g.d.Precision())
	}
	reg, err := g.d.Table(&storage.PlanTable{Kind: "register", Name: v.Register})
	if err != nil {
		return "", err
	}
	totals, useTotals := g.d.Totals(v.Register)
	cond, err := g.cond(v)
	if err != nil {
		return "", err
	}
	dims := idents(v.Dims)
	dimList := strings.Join(dims, ", ")
	group := ""
	if len(dims) > 0 {
		group = " GROUP BY " + dimList
	}
	having := " HAVING COUNT(*) > 0" // harakatsiz kalit qatori chiqmaydi (o'lchovsiz registrda ham bo'sh natija)

	outSel := func(agg func(r storage.PlanColumn) (string, error)) (string, error) {
		parts := append([]string{}, dims...)
		for _, r := range v.Resources {
			a, err := agg(r)
			if err != nil {
				return "", err
			}
			parts = append(parts, a+" AS "+Ident(r.Name+"_balance"))
		}
		return strings.Join(parts, ", "), nil
	}

	switch {
	case !useTotals:
		var period string
		if hasAsOf {
			period = Ident("period") + until(v) + g.arg(asOf, tsType())
		}
		sel, err := outSel(func(r storage.PlanColumn) (string, error) { return g.sum(g.signed(r), r.Type) })
		if err != nil {
			return "", err
		}
		return "SELECT " + sel + " FROM " + reg + where(period, cond) + group + having, nil

	case !hasAsOf:
		sel, err := outSel(func(r storage.PlanColumn) (string, error) { return g.sum(Ident(r.Name), r.Type) })
		if err != nil {
			return "", err
		}
		return "SELECT " + sel + " FROM " + totals + where(cond) + group + having, nil
	}

	// Jamlanma bilan: oldingi oylar (jamlanmadan) + moment oyining dumi (harakatlardan).
	resIdents := idents(v.Resources)
	priorSel := strings.Join(append(append([]string{}, dims...), resIdents...), ", ")
	tail := append([]string{}, dims...)
	for _, r := range v.Resources {
		tail = append(tail, g.signed(r)+" AS "+Ident(r.Name))
	}
	mk := g.arg(storage.TotalsMonthKey(asOf), strType())
	ms := g.arg(storage.TotalsMonthStart(asOf), tsType())
	at := g.arg(asOf, tsType())
	inner := "SELECT " + priorSel + " FROM " + totals + where(Ident("month")+" < "+mk, cond) +
		" UNION ALL SELECT " + strings.Join(tail, ", ") + " FROM " + reg +
		where(Ident("period")+" >= "+ms, Ident("period")+until(v)+at, cond)
	sel, err := outSel(func(r storage.PlanColumn) (string, error) { return g.sum(Ident(r.Name), r.Type) })
	if err != nil {
		return "", err
	}
	return "SELECT " + sel + " FROM (" + inner + ") AS " + Ident("u") + group + having, nil
}

func (g *gen) vTurnover(v *storage.PlanVirtual) (string, error) {
	from, hasFrom, err := g.constDate(v.From)
	if err != nil {
		return "", err
	}
	to, hasTo, err := g.constDate(v.To)
	if err != nil {
		return "", err
	}
	if hasFrom && hasTo && to.Before(from) {
		return "", fmt.Errorf("sqlgen: Turnover: tugash sanasi boshlanishdan oldin")
	}
	reg, err := g.d.Table(&storage.PlanTable{Kind: "register", Name: v.Register})
	if err != nil {
		return "", err
	}
	cond, err := g.cond(v)
	if err != nil {
		return "", err
	}
	var period []string
	if hasFrom {
		period = append(period, Ident("period")+" >= "+g.arg(from, tsType()))
	}
	if hasTo {
		period = append(period, Ident("period")+until(v)+g.arg(to, tsType()))
	}

	dims := idents(v.Dims)
	var keySQL string
	innerSel := append([]string{}, dims...)
	group := append([]string{}, dims...)
	if v.Period != "" {
		if keySQL, err = g.d.PeriodKey(v.Period); err != nil {
			return "", err
		}
		innerSel = append([]string{keySQL + " AS " + Ident("period")}, innerSel...)
		group = append([]string{keySQL}, group...)
	}
	kind := Ident("movement_kind")
	for _, r := range v.Resources {
		col := Ident(r.Name)
		for _, k := range []string{"receipt", "expense"} {
			s, err := g.sum("CASE WHEN "+kind+" = '"+k+"' THEN "+col+" ELSE "+g.zero(r.Type)+" END", r.Type)
			if err != nil {
				return "", err
			}
			innerSel = append(innerSel, s+" AS "+Ident(r.Name+"_"+k))
		}
	}
	inner := "SELECT " + strings.Join(innerSel, ", ") + " FROM " + reg + where(append(period, cond)...)
	if len(group) > 0 {
		inner += " GROUP BY " + strings.Join(group, ", ")
	}
	inner += " HAVING COUNT(*) > 0"

	var outer []string
	if v.Period != "" {
		outer = append(outer, Ident("period"))
	}
	outer = append(outer, dims...)
	for _, r := range v.Resources {
		rc, ex := Ident(r.Name+"_receipt"), Ident(r.Name+"_expense")
		diff, err := g.d.Arith("-", Operand{SQL: rc, T: r.Type}, Operand{SQL: ex, T: r.Type}, r.Type)
		if err != nil {
			return "", err
		}
		outer = append(outer, rc, ex, diff+" AS "+Ident(r.Name+"_turnover"))
	}
	return "SELECT " + strings.Join(outer, ", ") + " FROM (" + inner + ") AS " + Ident("t"), nil
}

func (g *gen) vSliceLast(v *storage.PlanVirtual) (string, error) {
	asOf, hasAsOf, err := g.constDate(v.AsOf)
	if err != nil {
		return "", err
	}
	tbl, err := g.d.Table(&storage.PlanTable{Kind: "info_register", Name: v.Register})
	if err != nil {
		return "", err
	}
	cond, err := g.cond(v)
	if err != nil {
		return "", err
	}
	t, s := Ident("t"), Ident("s")
	var corr []string
	for _, d := range v.Dims {
		c := Ident(d.Name)
		corr = append(corr, g.d.Compare("=", Operand{SQL: s + "." + c, T: d.Type}, Operand{SQL: t + "." + c, T: d.Type}))
	}
	if hasAsOf {
		corr = append(corr, s+"."+Ident("period")+until(v)+g.arg(asOf, tsType()))
	}
	latest := t + "." + Ident("period") + " = (SELECT MAX(" + s + "." + Ident("period") + ") FROM " + tbl + " AS " + s + where(corr...) + ")"

	cols := make([]string, len(v.Columns))
	for i, c := range v.Columns {
		cols[i] = t + "." + Ident(c.Name) + " AS " + Ident(c.Name)
	}
	return "SELECT " + strings.Join(cols, ", ") + " FROM " + tbl + " AS " + t + where(latest, cond), nil
}

// vLedger — buxgalteriya virtual jadvali: hisob (+ tanlangan subconto turlari) kesimida debit/kredit yig'indisi va farq.
//   - Balance(AsOf): <= AsOf gacha yig'indi; jamlanma (ltotals) bo'lsa — oldingi oylar jamlanmadan + oy dumi provodkalardan.
//   - Turnover(From, To): [From, To] davri provodkalari.
//
// Har provodka IKKI "yarim"ga (debit tomon / kredit tomon) yoyiladi — mavjud ListLedgerTurnover/BatchGetLedgerBalances bilan bir xil ta'rif.
// Shart yarimlar ustida (hisob va subconto ustunlari) guruhlashdan OLDIN qo'llanadi.
func (g *gen) vLedger(v *storage.PlanVirtual) (string, error) {
	balance := v.Kind == "ledger_balance"
	var asOf, from, to time.Time
	var hasAsOf, hasFrom, hasTo bool
	var err error
	if balance {
		if asOf, hasAsOf, err = g.constDate(v.AsOf); err != nil {
			return "", err
		}
		if hasAsOf {
			asOf = asOf.Round(g.d.Precision())
		}
	} else {
		if from, hasFrom, err = g.constDate(v.From); err != nil {
			return "", err
		}
		if to, hasTo, err = g.constDate(v.To); err != nil {
			return "", err
		}
		if hasFrom && hasTo && to.Before(from) {
			return "", fmt.Errorf("sqlgen: Turnover: tugash sanasi boshlanishdan oldin")
		}
	}
	ledger, err := g.d.Table(&storage.PlanTable{Kind: "ledger", Name: v.Register})
	if err != nil {
		return "", err
	}
	totals, useTotals := g.d.LedgerTotals(v.Register)
	cond, err := g.cond(v)
	if err != nil {
		return "", err
	}

	acct := Ident("account")
	subs := make([]string, len(v.Subconto))
	for i, s := range v.Subconto {
		subs[i] = Ident(s.Name)
	}

	// half — bitta tomon: hisob ustuni, subconto ustunlari, resurs qiymatlari (o'z tomonida — summa, qarama-qarshisida — nol).
	half := func(side string, bounds []string) string {
		accCol, subCol := "debit_account", "subconto_dt"
		if side == "c" {
			accCol, subCol = "credit_account", "subconto_ct"
		}
		sel := []string{Ident(accCol) + " AS " + acct}
		for i, s := range v.Subconto {
			sel = append(sel, g.d.SubcontoUUID(Ident(subCol), s.Name)+" AS "+subs[i])
		}
		for _, r := range v.Resources {
			col := Ident(r.Name)
			d, c := col, g.zero(r.Type)
			if side == "c" {
				d, c = c, col
			}
			sel = append(sel, d+" AS "+Ident(r.Name+"_d"), c+" AS "+Ident(r.Name+"_c"))
		}
		return "SELECT " + strings.Join(sel, ", ") + " FROM " + ledger + where(append([]string{Ident(accCol) + " IS NOT NULL"}, bounds...)...) // balansdan taşqari provodkaning böş tomoni yarim emas
	}
	// totalsBranch — jamlanma jadvalidan (allaqachon debit/kredit yig'indilari): hisob, subconto, <res>_dt/_ct.
	totalsBranch := func(bounds ...string) string {
		sel := []string{Ident("account") + " AS " + acct}
		for i, s := range v.Subconto {
			sel = append(sel, g.d.SubcontoUUID(Ident("subconto"), s.Name)+" AS "+subs[i])
		}
		for _, r := range v.Resources {
			sel = append(sel, Ident(r.Name+"_dt")+" AS "+Ident(r.Name+"_d"), Ident(r.Name+"_ct")+" AS "+Ident(r.Name+"_c"))
		}
		return "SELECT " + strings.Join(sel, ", ") + " FROM " + totals + where(bounds...)
	}

	var src string
	switch {
	case balance && hasAsOf && useTotals:
		mk := g.arg(storage.TotalsMonthKey(asOf), strType())
		ms := g.arg(storage.TotalsMonthStart(asOf), tsType())
		at := g.arg(asOf, tsType())
		bounds := []string{Ident("period") + " >= " + ms, Ident("period") + until(v) + at}
		src = totalsBranch(Ident("month")+" < "+mk) + " UNION ALL " + half("d", bounds) + " UNION ALL " + half("c", bounds)
	case balance && !hasAsOf && useTotals:
		src = totalsBranch()
	case balance && hasAsOf:
		bounds := []string{Ident("period") + until(v) + g.arg(asOf, tsType())}
		src = half("d", bounds) + " UNION ALL " + half("c", bounds)
	case balance:
		src = half("d", nil) + " UNION ALL " + half("c", nil)
	default:
		var bounds []string
		if hasFrom {
			bounds = append(bounds, Ident("period")+" >= "+g.arg(from, tsType()))
		}
		if hasTo {
			bounds = append(bounds, Ident("period")+until(v)+g.arg(to, tsType()))
		}
		src = half("d", bounds) + " UNION ALL " + half("c", bounds)
	}

	group := append([]string{acct}, subs...)
	inner := append([]string{}, group...)
	for _, r := range v.Resources {
		d, err := g.sum(Ident(r.Name+"_d"), r.Type)
		if err != nil {
			return "", err
		}
		c, err := g.sum(Ident(r.Name+"_c"), r.Type)
		if err != nil {
			return "", err
		}
		inner = append(inner, d+" AS "+Ident(r.Name+"_debit"), c+" AS "+Ident(r.Name+"_credit"))
	}
	agg := "SELECT " + strings.Join(inner, ", ") + " FROM (" + src + ") AS " + Ident("h") + where(cond) +
		" GROUP BY " + strings.Join(group, ", ") + " HAVING COUNT(*) > 0"

	suffix := "_turnover"
	if balance {
		suffix = "_balance"
	}
	outer := append([]string{}, group...)
	for _, r := range v.Resources {
		dc, cc := Ident(r.Name+"_debit"), Ident(r.Name+"_credit")
		diff, err := g.d.Arith("-", Operand{SQL: dc, T: r.Type}, Operand{SQL: cc, T: r.Type}, r.Type)
		if err != nil {
			return "", err
		}
		outer = append(outer, dc, cc, diff+" AS "+Ident(r.Name+suffix))
	}
	return "SELECT " + strings.Join(outer, ", ") + " FROM (" + agg + ") AS " + Ident("t"), nil
}

// vLedgerBT — buxgalteriya "ОстаткиИОбороты" (Ledger.X.BalanceAndTurnover, 2026-12-15): hisob (+ tanlangan subconto
// turlari) kesimida boshlang'ich qoldiq (From'dan OLDINGI provodkalar), [From, To] davr debet/kredit aylanmasi va oxirgi
// qoldiq. Qoldiq sof (debet − kredit) va yoyilgan shaklda: <res>_opening_dt/_ct, <res>_closing_dt/_ct — sof qiymat
// musbat bo'lsa debetda, manfiy bo'lsa kreditda (natija qatori kesimida, 1C "развернутый остаток" kabi).
// Semantika Balance va Turnover bilan bir xil: opening = Balance(From'dan oldin), debit/credit = Turnover(From, To),
// closing = opening + debit − credit. Jamlanma bo'lsa boshlang'ich qoldiq oy jamlanmasi + oy dumidan olinadi.
// Shart (hisob va subconto ustunlari bo'yicha) guruhlashdan OLDIN qo'llanadi.
func (g *gen) vLedgerBT(v *storage.PlanVirtual) (string, error) {
	from, hasFrom, err := g.constDate(v.From)
	if err != nil {
		return "", err
	}
	to, hasTo, err := g.constDate(v.To)
	if err != nil {
		return "", err
	}
	if hasFrom {
		from = from.Round(g.d.Precision())
	}
	if hasTo {
		to = to.Round(g.d.Precision())
	}
	if hasFrom && hasTo && to.Before(from) {
		return "", fmt.Errorf("sqlgen: BalanceAndTurnover: tugash sanasi boshlanishdan oldin")
	}
	ledger, err := g.d.Table(&storage.PlanTable{Kind: "ledger", Name: v.Register})
	if err != nil {
		return "", err
	}
	totals, useTotals := g.d.LedgerTotals(v.Register)
	cond, err := g.cond(v)
	if err != nil {
		return "", err
	}

	acct := Ident("account")
	subs := make([]string, len(v.Subconto))
	for i, s := range v.Subconto {
		subs[i] = Ident(s.Name)
	}
	col := func(r storage.PlanColumn, p string) string { return Ident(r.Name + "_" + p) }

	// half — provodkaning bitta tomoni. opening=true: qiymat ishorali (<res>_o: debet +, kredit −), aylanma nol;
	// aks holda <res>_o nol, qiymat o'z tomonining aylanmasiga (<res>_d yoki <res>_c).
	half := func(side string, opening bool, bounds []string) string {
		accCol, subCol := "debit_account", "subconto_dt"
		if side == "c" {
			accCol, subCol = "credit_account", "subconto_ct"
		}
		sel := []string{Ident(accCol) + " AS " + acct}
		for i, s := range v.Subconto {
			sel = append(sel, g.d.SubcontoUUID(Ident(subCol), s.Name)+" AS "+subs[i])
		}
		for _, r := range v.Resources {
			c, z := Ident(r.Name), g.zero(r.Type)
			o, d, k := z, z, z
			switch {
			case opening && side == "d":
				o = c
			case opening:
				o = g.d.Neg(Operand{SQL: c, T: r.Type}, r.Type)
			case side == "d":
				d = c
			default:
				k = c
			}
			sel = append(sel, o+" AS "+col(r, "o"), d+" AS "+col(r, "d"), k+" AS "+col(r, "c"))
		}
		return "SELECT " + strings.Join(sel, ", ") + " FROM " + ledger + where(append([]string{Ident(accCol) + " IS NOT NULL"}, bounds...)...) // balansdan taşqari provodkaning böş tomoni yarim emas
	}
	both := func(opening bool, bounds []string) string {
		return half("d", opening, bounds) + " UNION ALL " + half("c", opening, bounds)
	}

	var sources []string
	if hasFrom {
		fa := g.arg(from, tsType())
		if useTotals {
			sel := []string{Ident("account") + " AS " + acct}
			for i, s := range v.Subconto {
				sel = append(sel, g.d.SubcontoUUID(Ident("subconto"), s.Name)+" AS "+subs[i])
			}
			for _, r := range v.Resources {
				net, err := g.d.Arith("-", Operand{SQL: Ident(r.Name + "_dt"), T: r.Type}, Operand{SQL: Ident(r.Name + "_ct"), T: r.Type}, r.Type)
				if err != nil {
					return "", err
				}
				sel = append(sel, net+" AS "+col(r, "o"), g.zero(r.Type)+" AS "+col(r, "d"), g.zero(r.Type)+" AS "+col(r, "c"))
			}
			mk := g.arg(storage.TotalsMonthKey(from), strType())
			ms := g.arg(storage.TotalsMonthStart(from), tsType())
			sources = append(sources,
				"SELECT "+strings.Join(sel, ", ")+" FROM "+totals+where(Ident("month")+" < "+mk),
				both(true, []string{Ident("period") + " >= " + ms, Ident("period") + " < " + fa}))
		} else {
			sources = append(sources, both(true, []string{Ident("period") + " < " + fa}))
		}
	}
	var bounds []string
	if hasFrom {
		bounds = append(bounds, Ident("period")+" >= "+g.arg(from, tsType()))
	}
	if hasTo {
		bounds = append(bounds, Ident("period")+until(v)+g.arg(to, tsType()))
	}
	sources = append(sources, both(false, bounds))

	group := append([]string{acct}, subs...)
	inner := append([]string{}, group...)
	for _, r := range v.Resources {
		for _, p := range []string{"o", "d", "c"} {
			s, err := g.sum(col(r, p), r.Type)
			if err != nil {
				return "", err
			}
			inner = append(inner, s+" AS "+col(r, p))
		}
	}
	agg := "SELECT " + strings.Join(inner, ", ") + " FROM (" + strings.Join(sources, " UNION ALL ") + ") AS " + Ident("h") +
		where(cond) + " GROUP BY " + strings.Join(group, ", ") + " HAVING COUNT(*) > 0"

	// O'rta daraja: oxirgi qoldiq (sof) hisoblanadi — tashqi daraja uni ikki marta ishlatadi.
	mid := append([]string{}, group...)
	for _, r := range v.Resources {
		o, d, k := col(r, "o"), col(r, "d"), col(r, "c")
		net, err := g.d.Arith("-", Operand{SQL: d, T: r.Type}, Operand{SQL: k, T: r.Type}, r.Type)
		if err != nil {
			return "", err
		}
		cl, err := g.d.Arith("+", Operand{SQL: o, T: r.Type}, Operand{SQL: net, T: r.Type}, r.Type)
		if err != nil {
			return "", err
		}
		mid = append(mid, o, d, k, cl+" AS "+col(r, "z"))
	}
	midSQL := "SELECT " + strings.Join(mid, ", ") + " FROM (" + agg + ") AS " + Ident("t")

	// split — sof qoldiqni debet/kredit tomonga yoyish: musbat — debetda, manfiy — kreditda (musbat qiymat bilan).
	split := func(x string, t storage.ColType) (string, string) {
		z := g.zero(t)
		xo, zo := Operand{SQL: x, T: t}, Operand{SQL: z, T: t}
		dt := "CASE WHEN " + g.d.Compare(">", xo, zo) + " THEN " + x + " ELSE " + z + " END"
		ct := "CASE WHEN " + g.d.Compare("<", xo, zo) + " THEN " + g.d.Neg(xo, t) + " ELSE " + z + " END"
		return dt, ct
	}
	outer := append([]string{}, group...)
	for _, r := range v.Resources {
		o, z := col(r, "o"), col(r, "z")
		odt, oct := split(o, r.Type)
		zdt, zct := split(z, r.Type)
		outer = append(outer,
			o+" AS "+col(r, "opening"), odt+" AS "+col(r, "opening_dt"), oct+" AS "+col(r, "opening_ct"),
			col(r, "d")+" AS "+col(r, "debit"), col(r, "c")+" AS "+col(r, "credit"),
			z+" AS "+col(r, "closing"), zdt+" AS "+col(r, "closing_dt"), zct+" AS "+col(r, "closing_ct"))
	}
	return "SELECT " + strings.Join(outer, ", ") + " FROM (" + midSQL + ") AS " + Ident("m"), nil
}

// vLedgerDrCr — korrespondensiya aylanmasi (1C "ОборотыДтКт", 2026-12-07): [From, To] davri provodkalari
// debet hisob x kredit hisob (+ ixtiyoriy davr, + tanlangan subconto turlari ikki tomonda: <Tur>_dt, <Tur>_ct)
// kesimida guruhlanadi, har resurs uchun <res>_turnover = yig'indi. Har provodka BIR marta sanaladi.
// Jamlanma (ltotals) ishlatilmaydi: u hisob bo'yicha yarimlarni saqlaydi, korrespondensiyani emas.
// Shart ichki tanlov ustida (hisob va subconto ustunlari) guruhlashdan OLDIN qo'llanadi.
func (g *gen) vLedgerDrCr(v *storage.PlanVirtual) (string, error) {
	from, hasFrom, err := g.constDate(v.From)
	if err != nil {
		return "", err
	}
	to, hasTo, err := g.constDate(v.To)
	if err != nil {
		return "", err
	}
	if hasFrom && hasTo && to.Before(from) {
		return "", fmt.Errorf("sqlgen: TurnoverDrCr: tugash sanasi boshlanishdan oldin")
	}
	ledger, err := g.d.Table(&storage.PlanTable{Kind: "ledger", Name: v.Register})
	if err != nil {
		return "", err
	}
	cond, err := g.cond(v)
	if err != nil {
		return "", err
	}
	var bounds []string
	if hasFrom {
		bounds = append(bounds, Ident("period")+" >= "+g.arg(from, tsType()))
	}
	if hasTo {
		bounds = append(bounds, Ident("period")+until(v)+g.arg(to, tsType()))
	}

	var keys []string // guruhlash kalitlari (ichki tanlov ustun nomlari)
	var sel []string
	if v.Period != "" {
		keySQL, err := g.d.PeriodKey(v.Period)
		if err != nil {
			return "", err
		}
		sel = append(sel, keySQL+" AS "+Ident("period"))
		keys = append(keys, Ident("period"))
	}
	for _, c := range []string{"debit_account", "credit_account"} {
		sel = append(sel, Ident(c)+" AS "+Ident(c))
		keys = append(keys, Ident(c))
	}
	for _, s := range v.Subconto {
		dt, ct := Ident(s.Name+"_dt"), Ident(s.Name+"_ct")
		sel = append(sel, g.d.SubcontoUUID(Ident("subconto_dt"), s.Name)+" AS "+dt, g.d.SubcontoUUID(Ident("subconto_ct"), s.Name)+" AS "+ct)
		keys = append(keys, dt, ct)
	}
	for _, r := range v.Resources {
		sel = append(sel, Ident(r.Name)+" AS "+Ident(r.Name))
	}
	src := "SELECT " + strings.Join(sel, ", ") + " FROM " + ledger + where(bounds...)

	outer := append([]string{}, keys...)
	for _, r := range v.Resources {
		s, err := g.sum(Ident(r.Name), r.Type)
		if err != nil {
			return "", err
		}
		outer = append(outer, s+" AS "+Ident(r.Name+"_turnover"))
	}
	return "SELECT " + strings.Join(outer, ", ") + " FROM (" + src + ") AS " + Ident("h") + where(cond) +
		" GROUP BY " + strings.Join(keys, ", ") + " HAVING COUNT(*) > 0", nil
}

// vBalanceAndTurnover — 1C "ОстаткиИОбороты" (2026-09-24): [From, To] davri uchun
// har o'lchov kaliti bo'yicha boshlang'ich qoldiq, kirim, chiqim va oxirgi qoldiq.
// Ta'rif MAVJUD generator (ListRegisterTurnover) bilan bir xil:
//   - boshlang'ich = From'gacha bo'lgan ishorali yig'indi; jamlanma yoqilgan bo'lsa
//     From oyidan OLDINGI oylar jamlanmadan + oy boshidan From'gacha "dum" harakatlardan;
//   - kirim/chiqim — HAR DOIM harakatlardan (jamlanma sof ishorali, ajratmaydi);
//   - oxirgi = boshlang'ich + kirim − chiqim.
//
// From berilmasa boshlang'ich nol (davr boshi yo'q), To berilmasa yuqori chegara yo'q.
// Davr bo'yicha bo'lish (Периодичность) hozircha YO'Q — qarang query/virtual.go.
func (g *gen) vBalanceAndTurnover(v *storage.PlanVirtual) (string, error) {
	from, hasFrom, err := g.constDate(v.From)
	if err != nil {
		return "", err
	}
	to, hasTo, err := g.constDate(v.To)
	if err != nil {
		return "", err
	}
	if hasFrom {
		from = from.Round(g.d.Precision())
	}
	if hasTo {
		to = to.Round(g.d.Precision())
	}
	if hasFrom && hasTo && to.Before(from) {
		return "", fmt.Errorf("sqlgen: BalanceAndTurnover: tugash sanasi boshlanishdan oldin")
	}
	reg, err := g.d.Table(&storage.PlanTable{Kind: "register", Name: v.Register})
	if err != nil {
		return "", err
	}
	totals, useTotals := g.d.Totals(v.Register)
	cond, err := g.cond(v)
	if err != nil {
		return "", err
	}
	dims := idents(v.Dims)
	kind := Ident("movement_kind")

	// Har manba BIR XIL ustunlarni beradi: o'lchovlar, so'ng har resurs uchun op/rc/ex.
	col := func(prefix string, r storage.PlanColumn) string { return Ident(prefix + "_" + r.Name) }
	// Davr bo'yicha bo'lish (1C Периодичность): har qatorga davr kaliti qo'shiladi; boshlang'ich
	// qoldiq manbalari BO'SH kalit ("") oladi — u tartibda eng oldin turadi va oyna funksiyasi uchun
	// "urug'" bo'lib xizmat qiladi, natijaga esa chiqarilmaydi.
	var periodKey string
	if v.Period != "" {
		var err error
		if periodKey, err = g.d.PeriodKey(v.Period); err != nil {
			return "", err
		}
	}
	part := func(rows [][3]string, src, filter, pk string) string {
		var sel []string
		if v.Period != "" {
			sel = append(sel, pk+" AS "+Ident("pk"))
		}
		sel = append(sel, dims...)
		for i, r := range v.Resources {
			sel = append(sel, rows[i][0]+" AS "+col("op", r), rows[i][1]+" AS "+col("rc", r), rows[i][2]+" AS "+col("ex", r))
		}
		return "SELECT " + strings.Join(sel, ", ") + " FROM " + src + filter
	}
	rows := func(get func(r storage.PlanColumn) [3]string) [][3]string {
		out := make([][3]string, len(v.Resources))
		for i, r := range v.Resources {
			out[i] = get(r)
		}
		return out
	}

	var sources []string
	if hasFrom {
		if useTotals {
			mk := g.arg(storage.TotalsMonthKey(from), strType())
			ms := g.arg(storage.TotalsMonthStart(from), tsType())
			sources = append(sources,
				part(rows(func(r storage.PlanColumn) [3]string { return [3]string{Ident(r.Name), g.zero(r.Type), g.zero(r.Type)} }),
					totals, where(Ident("month")+" < "+mk, cond), "''"),
				part(rows(func(r storage.PlanColumn) [3]string { return [3]string{g.signed(r), g.zero(r.Type), g.zero(r.Type)} }),
					reg, where(Ident("period")+" >= "+ms, Ident("period")+" < "+g.arg(from, tsType()), cond), "''"))
		} else {
			sources = append(sources,
				part(rows(func(r storage.PlanColumn) [3]string { return [3]string{g.signed(r), g.zero(r.Type), g.zero(r.Type)} }),
					reg, where(Ident("period")+" < "+g.arg(from, tsType()), cond), "''"))
		}
	}
	var period []string
	if hasFrom {
		period = append(period, Ident("period")+" >= "+g.arg(from, tsType()))
	}
	if hasTo {
		period = append(period, Ident("period")+until(v)+g.arg(to, tsType()))
	}
	sources = append(sources, part(rows(func(r storage.PlanColumn) [3]string {
		c := Ident(r.Name)
		return [3]string{
			g.zero(r.Type),
			"CASE WHEN " + kind + " = 'receipt' THEN " + c + " ELSE " + g.zero(r.Type) + " END",
			"CASE WHEN " + kind + " = 'expense' THEN " + c + " ELSE " + g.zero(r.Type) + " END",
		}
	}), reg, where(append(append([]string{}, period...), cond)...), periodKey))

	union := "(" + strings.Join(sources, " UNION ALL ") + ") AS " + Ident("u")
	if v.Period != "" {
		return g.btPeriodic(v, union, dims, col)
	}

	// Ichki daraja: o'lchovlar bo'yicha yig'indi; tashqi: oxirgi qoldiq = op + (rc − ex).
	aggSel := append([]string{}, dims...)
	for _, r := range v.Resources {
		for _, p := range []string{"op", "rc", "ex"} {
			a, err := g.sum(col(p, r), r.Type)
			if err != nil {
				return "", err
			}
			aggSel = append(aggSel, a+" AS "+col(p, r))
		}
	}
	group := ""
	if len(dims) > 0 {
		group = " GROUP BY " + strings.Join(dims, ", ")
	}
	agg := "SELECT " + strings.Join(aggSel, ", ") + " FROM " + union + group + " HAVING COUNT(*) > 0"

	outer := append([]string{}, dims...)
	for _, r := range v.Resources {
		op, rc, ex := col("op", r), col("rc", r), col("ex", r)
		net, err := g.d.Arith("-", Operand{SQL: rc, T: r.Type}, Operand{SQL: ex, T: r.Type}, r.Type)
		if err != nil {
			return "", err
		}
		cl, err := g.d.Arith("+", Operand{SQL: op, T: r.Type}, Operand{SQL: net, T: r.Type}, r.Type)
		if err != nil {
			return "", err
		}
		outer = append(outer, op+" AS "+Ident(r.Name+"_opening"), rc+" AS "+Ident(r.Name+"_receipt"),
			ex+" AS "+Ident(r.Name+"_expense"), cl+" AS "+Ident(r.Name+"_closing"))
	}
	return "SELECT " + strings.Join(outer, ", ") + " FROM (" + agg + ") AS " + Ident("bt"), nil
}

// btPeriodic — BalanceAndTurnover davr bo'yicha bo'linganda (1C `ОстаткиИОбороты(..., Периодичность)`).
// Boshlang'ich qoldiq — OYNA funksiyasi: shu kalit bo'yicha OLDINGI davrlarning (va bo'sh kalitli
// "urug'" qatorning) sof aylanmasi yig'indisi. Hisob ANIQ: qiymatlar dialektning "ichki shakli"ga
// o'tkaziladi (SQLite — shkalalangan butun son, PostgreSQL — numeric), chunki SQLite'dagi maxsus
// decimal agregati oyna funksiyasi sifatida ishlamaydi (qarang Dialect.ToExact).
//
// Natija: mavjud generator `ListRegisterPeriodTurnover(WithBalances)` bilan bir xil ta'rif —
// harakatsiz davr qatori CHIQMAYDI (1C `МетодДополнения` bu yerda yo'q).
func (g *gen) btPeriodic(v *storage.PlanVirtual, union string, dims []string, col func(string, storage.PlanColumn) string) (string, error) {
	pk := Ident("pk")
	partition := ""
	if len(dims) > 0 {
		partition = "PARTITION BY " + strings.Join(dims, ", ") + " "
	}
	// Ichki daraja — hammasi ICHKI SHAKLDA (aniq): o'z yig'indilari va oldingi qatorlar yig'indisi.
	aggSel := append([]string{pk}, dims...)
	for _, r := range v.Resources {
		ex := func(prefix string) string { return "SUM(" + g.d.ToExact(col(prefix, r), r.Type) + ")" }
		net := ex("op") + " + " + ex("rc") + " - " + ex("ex")
		aggSel = append(aggSel,
			ex("op")+" AS "+col("o", r), ex("rc")+" AS "+col("rc", r), ex("ex")+" AS "+col("ex", r),
			"COALESCE(SUM("+net+") OVER ("+partition+"ORDER BY "+pk+" ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0) AS "+col("w", r))
	}
	agg := "SELECT " + strings.Join(aggSel, ", ") + " FROM " + union + " GROUP BY " + strings.Join(append([]string{pk}, dims...), ", ")

	// Tashqi daraja: "urug'" qatorlar chiqarilmaydi, qiymatlar decimal shakliga qaytariladi.
	outer := append([]string{pk + " AS " + Ident("period")}, dims...)
	for _, r := range v.Resources {
		o, rc, exc, w := col("o", r), col("rc", r), col("ex", r), col("w", r)
		closing := w + " + " + o + " + " + rc + " - " + exc
		outer = append(outer,
			g.d.FromExact(w, r.Type)+" AS "+Ident(r.Name+"_opening"),
			g.d.FromExact(rc, r.Type)+" AS "+Ident(r.Name+"_receipt"),
			g.d.FromExact(exc, r.Type)+" AS "+Ident(r.Name+"_expense"),
			g.d.FromExact("("+closing+")", r.Type)+" AS "+Ident(r.Name+"_closing"))
	}
	return "SELECT " + strings.Join(outer, ", ") + " FROM (" + agg + ") AS " + Ident("bt") + " WHERE " + pk + " <> ''", nil
}
