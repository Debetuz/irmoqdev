package query

import (
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Virtual jadvallar (so'rov tili 4-bosqich, 2026-09-20):
//
//	Register.X.Balance(&AsOf [, shart])                   — qoldiq: o'lchovlar + <resurs>_balance
//	Register.X.Turnover(&From, &To [, davr] [, shart])    — aylanma: [davr,] o'lchovlar + <resurs>_receipt/_expense/_turnover
//	Ledger.X.BalanceAndTurnover(&From, &To [, subconto...] [, shart]) — hisob (+ subconto) kesimida <res>_opening(_dt/_ct),
//	                                                     <res>_debit, <res>_credit, <res>_closing(_dt/_ct) (1C "ОстаткиИОбороты")
//	InfoRegister.X.SliceLast(&AsOf [, shart])             — periodik ma'lumot registrining har o'lchov kaliti bo'yicha eng so'nggi qatori
//
// Argumentlar: sana — `&Param` yoki `NULL` (cheklovsiz); davr — day|week|month|quarter|year; shart — O'LCHOVLAR bo'yicha mantiqiy ifoda
// (`item = &X AND warehouse IN (&A, &B)`): faqat o'lchovlar, parametrlar va literallar (ichki so'rov, agregat, havola bo'ylab o'tish YO'Q).
// SQL 3-bosqich generatoridagi mavjud qoidalar bilan bir xil (oy jamlanmasi + dum), qarang storage/sqlgen/virtual.go.

// condAlias — shart doirasidagi yagona manba taxallusi ("_" bilan boshlanadi — foydalanuvchi taxallusi bilan to'qnashmaydi).
const condAlias = "_v"

var periodLevels = map[string]bool{"day": true, "week": true, "month": true, "quarter": true, "year": true}

// virtualKind — yo'l virtual jadvalmi (Register.X.Balance, …): jadval turi va virtual nomi.
func virtualKind(path []string) (kind, vt string, ok bool) {
	if len(path) != 3 {
		return "", "", false
	}
	switch strings.ToLower(path[0]) {
	case "register":
		switch strings.ToLower(path[2]) {
		case "balance", "turnover", "balanceandturnover":
			return "register", strings.ToLower(path[2]), true
		}
	case "inforegister":
		if strings.EqualFold(path[2], "slicelast") {
			return "inforegister", "slicelast", true
		}
	case "ledger":
		switch strings.ToLower(path[2]) {
		case "balance", "turnover", "turnoverdrcr", "balanceandturnover":
			return "ledger", strings.ToLower(path[2]), true
		}
	}
	return "", "", false
}

func (r *resolver) addVirtual(sc *scope, x *TableSource, kind, vt string) (storage.PlanSource, *srcEntry, error) {
	pos := x.P
	if !x.HasArgs {
		return nil, nil, errAt(pos, "virtual jadval qavs bilan yoziladi: %s(…)", strings.Join(x.Path, "."))
	}
	alias := x.Alias
	if alias == "" {
		alias = x.Path[2]
	}

	v := &storage.PlanVirtual{Alias: alias, CondAlias: condAlias}
	var relCols []column // shart doirasi ustunlari (o'lchovlar yoki hamma ustun)
	var outCols []column // virtual jadvalning natija ustunlari
	var label string
	var ledgerRes []column // buxgalteriya: resurs ustunlari (hisob va subconto ustunlaridan keyin)

	switch kind {
	case "register":
		name, ok := r.idx.registers[strings.ToLower(x.Path[1])]
		if !ok {
			return nil, nil, errAt(pos, "Register.%s topilmadi (mavjud: %s)", x.Path[1], sortedValues(r.idx.registers))
		}
		def := r.idx.reg.Registers[name]
		if def.Kind != metadata.KindBalance {
			return nil, nil, errAt(pos, "Register.%s: %s faqat balance turidagi registr uchun", name, x.Path[2])
		}
		v.Register = name
		label = "Register." + name + "." + x.Path[2]
		for _, f := range def.Dimensions {
			c := column{name: f.Name, t: fieldTyp(f)}
			relCols = append(relCols, c)
			v.Dims = append(v.Dims, storage.PlanColumn{Name: f.Name, Type: c.t.ColType})
		}
		for _, f := range def.Resources {
			v.Resources = append(v.Resources, storage.PlanColumn{Name: f.Name, Type: sumType(fieldTyp(f)).ColType})
		}
		if vt == "balance" {
			v.Kind = "register_balance"
			outCols = append(outCols, relCols...)
			for _, f := range def.Resources {
				outCols = append(outCols, column{name: f.Name + "_balance", t: sumType(fieldTyp(f))})
			}
		} else if vt == "balanceandturnover" {
			// 1C "ОстаткиИОбороты" (2026-09-24): boshlang'ich qoldiq + davr kirim/chiqimi + oxirgi qoldiq.
			// Ixtiyoriy davr (2026-09-26): `BalanceAndTurnover(&From, &To, month)` — har davr uchun
			// alohida qator (`period` ustuni), boshlang'ich qoldiq oyna funksiyasi bilan;
			// davrsiz variant `ListRegisterTurnover`, davrli — `ListRegisterPeriodTurnover(WithBalances)`
			// bilan bir xil ta'rif.
			v.Kind = "register_balance_turnover"
			outCols = append(outCols, relCols...)
			for _, f := range def.Resources {
				st := sumType(fieldTyp(f))
				outCols = append(outCols,
					column{name: f.Name + "_opening", t: st}, column{name: f.Name + "_receipt", t: st},
					column{name: f.Name + "_expense", t: st}, column{name: f.Name + "_closing", t: st})
			}
		} else {
			v.Kind = "register_turnover"
			outCols = append(outCols, relCols...) // davr ustuni (bo'lsa) keyin qo'shiladi
			for _, f := range def.Resources {
				st := sumType(fieldTyp(f))
				outCols = append(outCols, column{name: f.Name + "_receipt", t: st}, column{name: f.Name + "_expense", t: st}, column{name: f.Name + "_turnover", t: st})
			}
		}
	case "ledger":
		name, ok := r.idx.ledgers[strings.ToLower(x.Path[1])]
		if !ok {
			return nil, nil, errAt(pos, "Ledger.%s topilmadi (mavjud: %s)", x.Path[1], sortedValues(r.idx.ledgers))
		}
		def := r.idx.reg.AccountingRegisters[name]
		v.Register = name
		label = "Ledger." + name + "." + x.Path[2]
		v.Kind = "ledger_" + vt
		if vt == "turnoverdrcr" {
			// 1C "ОборотыДтКт" (2026-12-07): provodka korrespondensiyasi — debet hisob x kredit hisob kesimida aylanma.
			// Har provodka BIR marta sanaladi (yarimlarga yoyilmaydi).
			v.Kind = "ledger_turnover_drcr"
			chart := refTyp("chart", def.ChartName)
			relCols = []column{{name: "debit_account", t: chart}, {name: "credit_account", t: chart}}
			for _, f := range def.Resources {
				st := sumType(fieldTyp(f))
				v.Resources = append(v.Resources, storage.PlanColumn{Name: f.Name, Type: st.ColType})
				ledgerRes = append(ledgerRes, column{name: f.Name + "_turnover", t: st})
			}
			break
		}
		relCols = []column{{name: "account", t: refTyp("chart", def.ChartName)}}
		if vt == "balanceandturnover" {
			// 1C "ОстаткиИОбороты" buxgalteriya registri uchun (2026-12-15): boshlang'ich qoldiq (sof va Dt/Kt yoyilgan),
			// davr debet/kredit aylanmasi, oxirgi qoldiq (sof va Dt/Kt yoyilgan).
			v.Kind = "ledger_balance_turnover"
			for _, f := range def.Resources {
				st := sumType(fieldTyp(f))
				v.Resources = append(v.Resources, storage.PlanColumn{Name: f.Name, Type: st.ColType})
				for _, sfx := range []string{"_opening", "_opening_dt", "_opening_ct", "_debit", "_credit", "_closing", "_closing_dt", "_closing_ct"} {
					ledgerRes = append(ledgerRes, column{name: f.Name + sfx, t: st})
				}
			}
			break
		}
		for _, f := range def.Resources {
			st := sumType(fieldTyp(f))
			v.Resources = append(v.Resources, storage.PlanColumn{Name: f.Name, Type: st.ColType})
			last := "_balance"
			if vt == "turnover" {
				last = "_turnover"
			}
			ledgerRes = append(ledgerRes, column{name: f.Name + "_debit", t: st}, column{name: f.Name + "_credit", t: st}, column{name: f.Name + last, t: st})
		}
	case "inforegister":
		name, ok := r.idx.infoRegs[strings.ToLower(x.Path[1])]
		if !ok {
			return nil, nil, errAt(pos, "InfoRegister.%s topilmadi (mavjud: %s)", x.Path[1], sortedValues(r.idx.infoRegs))
		}
		def := r.idx.reg.InformationRegisters[name]
		if !def.Periodic {
			return nil, nil, errAt(pos, "InfoRegister.%s noperiodik: SliceLast faqat periodik registr uchun (noperiodik registr oddiy jadval sifatida o'qiladi)", name)
		}
		v.Kind, v.Register = "info_slice_last", name
		label = "InfoRegister." + name + ".SliceLast"
		rel := r.idx.infoRegister(name)
		relCols, outCols = rel.cols, rel.cols
		for _, f := range def.Dimensions {
			v.Dims = append(v.Dims, storage.PlanColumn{Name: f.Name, Type: fieldTyp(f).ColType})
		}
	}

	// Argumentlar.
	args := x.Args
	take := func(what string) (Expr, error) {
		if len(args) == 0 {
			return nil, errAt(pos, "%s: %s argumenti kerak", label, what)
		}
		a := args[0]
		args = args[1:]
		return a, nil
	}
	var err error
	switch v.Kind {
	case "register_balance", "info_slice_last", "ledger_balance":
		a, err2 := take("sana (&Param yoki NULL)")
		if err2 != nil {
			return nil, nil, err2
		}
		if v.AsOf, err = r.vtDate(a, label); err != nil {
			return nil, nil, err
		}
	case "register_turnover", "ledger_turnover", "register_balance_turnover", "ledger_turnover_drcr", "ledger_balance_turnover":
		a, err2 := take("boshlanish sanasi (&Param yoki NULL)")
		if err2 != nil {
			return nil, nil, err2
		}
		if v.From, err = r.vtDate(a, label); err != nil {
			return nil, nil, err
		}
		b, err2 := take("tugash sanasi (&Param yoki NULL)")
		if err2 != nil {
			return nil, nil, err2
		}
		if v.To, err = r.vtDate(b, label); err != nil {
			return nil, nil, err
		}
		if len(args) > 0 && (v.Kind == "register_turnover" || v.Kind == "register_balance_turnover" || v.Kind == "ledger_turnover_drcr") {
			if p, ok := args[0].(*Path); ok && len(p.Parts) == 1 && periodLevels[strings.ToLower(p.Parts[0])] {
				v.Period = strings.ToLower(p.Parts[0])
				args = args[1:]
				outCols = append([]column{{name: "period", t: plain(storage.ValString)}}, outCols...)
			}
		}
	}
	if strings.HasPrefix(v.Kind, "ledger_") {
		// Subconto turlari: sana(lar)dan keyin oddiy identifikatorlar (masalan Counterparties, Items) — ustun sifatida ochiladi.
		for len(args) > 0 {
			p, ok := args[0].(*Path)
			if !ok || len(p.Parts) != 1 {
				break
			}
			st, found := r.subcontoType(p.Parts[0])
			if !found {
				break
			}
			for _, sc := range v.Subconto {
				if strings.EqualFold(sc.Name, st.Name) {
					return nil, nil, errAt(p.P, "%s: subconto %q takrorlandi", label, st.Name)
				}
			}
			t := subcontoTyp(st)
			if v.Kind == "ledger_turnover_drcr" {
				// Korrespondensiyada subconto ikki tomonda alohida: <Tur>_dt va <Tur>_ct.
				relCols = append(relCols, column{name: st.Name + "_dt", t: t}, column{name: st.Name + "_ct", t: t})
			} else {
				relCols = append(relCols, column{name: st.Name, t: t})
			}
			v.Subconto = append(v.Subconto, storage.PlanColumn{Name: st.Name, Type: t.ColType})
			args = args[1:]
		}
		outCols = append(append(outCols, relCols...), ledgerRes...)
	}
	if len(args) > 1 {
		return nil, nil, errAt(args[1].Position(), "%s: ortiqcha argument (kutilgan: shart — bitta mantiqiy ifoda)", label)
	}
	if len(args) == 1 {
		cond, err := r.vtCond(args[0], label, relCols)
		if err != nil {
			return nil, nil, err
		}
		v.Cond = cond
	}

	for _, c := range outCols {
		v.Columns = append(v.Columns, storage.PlanColumn{Name: c.name, Type: c.t.ColType})
	}
	return v, newEntry(alias, label, outCols), nil
}

// sumType — resurs yig'indisining turi (agregat qoidasi bilan bir xil: SUM(decimal(p,s)) = decimal(p+10, s), int — int).
func sumType(t typ) typ {
	if t.Kind == storage.ValInt {
		return plain(storage.ValInt)
	}
	p, s := decParams(t)
	return decimalType(p+10, s)
}

// vtDate — sana argumenti: &Param (timestamp turiga bog'lanadi) yoki NULL.
func (r *resolver) vtDate(e Expr, label string) (storage.PlanExpr, error) {
	switch x := e.(type) {
	case *Param:
		pe, _, err := r.resolveExpr(nil, x)
		if err != nil {
			return nil, err
		}
		if err := r.bind(pe, plain(storage.ValTimestamp), x.P); err != nil {
			return nil, err
		}
		return pe, nil
	case *Literal:
		if x.Kind == LitNull {
			return nil, nil
		}
	}
	return nil, errAt(e.Position(), "%s: sana argumenti &Param yoki NULL bo'lishi kerak (sana literali yo'q — sana parametr orqali beriladi)", label)
}

// vtCond — o'lchovlar bo'yicha shart: alohida doirada (faqat shu ustunlar), havola bo'ylab o'tishsiz.
func (r *resolver) vtCond(e Expr, label string, cols []column) (storage.PlanExpr, error) {
	if containsAgg(e) || hasSubquery(e) {
		return nil, errAt(e.Position(), "%s: shartda agregat va ichki so'rov ishlatilmaydi", label)
	}
	csc := &scope{sel: &storage.PlanSelect{}, nav: map[string]string{}, own: map[string]bool{}, noNav: true}
	csc.entries = []*srcEntry{newEntry(condAlias, label, cols)}
	ce, _, err := r.resolveExpr(csc, e)
	if err != nil {
		return nil, err
	}
	if err := r.requireBool(ce, e.Position(), label+" sharti"); err != nil {
		return nil, err
	}
	return ce, nil
}

// hasSubquery — AST'da ichki so'rov bormi.
func hasSubquery(e Expr) bool {
	switch x := e.(type) {
	case *Exists, *Subquery:
		return true
	case *In:
		if x.Sub != nil || hasSubquery(x.X) {
			return true
		}
		for _, a := range x.List {
			if hasSubquery(a) {
				return true
			}
		}
	case *Unary:
		return hasSubquery(x.X)
	case *Binary:
		return hasSubquery(x.L) || hasSubquery(x.R)
	case *IsNull:
		return hasSubquery(x.X)
	case *Between:
		return hasSubquery(x.X) || hasSubquery(x.Lo) || hasSubquery(x.Hi)
	case *Like:
		return hasSubquery(x.X) || hasSubquery(x.Pattern)
	case *Call:
		for _, a := range x.Args {
			if hasSubquery(a) {
				return true
			}
		}
	case *Case:
		if x.Operand != nil && hasSubquery(x.Operand) {
			return true
		}
		for _, w := range x.Whens {
			if hasSubquery(w.Cond) || hasSubquery(w.Then) {
				return true
			}
		}
		return x.Else != nil && hasSubquery(x.Else)
	}
	return false
}

// subcontoType — subconto turini nomi bo'yicha (katta-kichik harfga sezgir emas) topadi.
func (r *resolver) subcontoType(name string) (*metadata.SubcontoTypeDef, bool) {
	for n, st := range r.idx.reg.SubcontoTypes {
		if strings.EqualFold(n, name) {
			return st, true
		}
	}
	return nil, false
}

// subcontoTyp — subconto ustunining turi: bitta ruxsat etilgan obyekt bo'lsa unga havola (nuqta bilan o'tish ishlaydi), aks holda oddiy UUID.
func subcontoTyp(st *metadata.SubcontoTypeDef) typ {
	if len(st.AllowedRefs) == 1 {
		if kind, name, ok := strings.Cut(st.AllowedRefs[0], "."); ok {
			switch strings.ToLower(kind) {
			case "catalog":
				return refTyp("catalog", name)
			case "document":
				return refTyp("document", name)
			}
		}
	}
	return plain(storage.ValUUID)
}
