package query

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Qator çeklovi (RLS) sörov rejasida (2026-12-27).
//
// Reja tayyor bölgandan keyin undagi HAR manba (FROM, JOIN, havola böyiça yaşirin JOIN, içki sörov, virtual jadval, TOTALS
// ota zanjiri) uçun doira söraladi va şart manbaning öziga qöyiladi. Sörov matni özgarmaydi, demak skript muallifi çeklovni
// unutib qoldira olmaydi. Doirasi yöq (nil) manba avvalgidek öqiladi.

// RowCond - ustun (yoki subconto turi) = qiymat.
type RowCond struct{ Field, Value string }

// RowScope - bitta obyektda köringan qatorlar. Hammasi böş bölsa - heç narsa körinmaydi.
type RowScope struct {
	// Sets - VA-töplamlar, özaro YOKI bilan (har rol - bitta töplam).
	Sets [][]RowCond
	// Buxgalteriya registri: provodka körinadi, agar debet YOKI kredit hisobi Accounts içida bölsa yoki
	// debet/kredit subcontosi Subconto dagi birorta qiymatga teng bölsa.
	Accounts []string
	Subconto []RowCond
}

// ScopeFunc - manbaning doirasi: src.Kind - storage.PlanSources dagi kabi. nil - çeklov yöq; xato - sörov bajarilmaydi.
type ScopeFunc func(src storage.SourceRef) (*RowScope, error)

// applyScope - rejaning hamma manbasiga çeklov qöyadi (reja özgaradi).
func applyScope(plan *storage.PlanQuery, reg *metadata.SchemaRegistry, scope ScopeFunc) error {
	a := &scoper{idx: newSchemaIndex(reg), scope: scope}
	srcs, err := planSourceNodes(plan)
	if err != nil {
		return err
	}
	for _, src := range srcs { // avval yig'iladi, keyin qöyiladi: çeklovning öz içki sörovi qayta çeklanmaydi
		if err := a.apply(src); err != nil {
			return err
		}
	}
	if inner := plan.WithParamTypes; inner != nil {
		plan.WithParamTypes = func(types map[string]storage.ColType) (*storage.PlanQuery, error) {
			p, err := inner(types) // yangi reja: çeklov unga ham kerak
			if err != nil {
				return nil, err
			}
			if err := applyScope(p, reg, scope); err != nil {
				return nil, err
			}
			return p, nil
		}
	}
	return nil
}

var planSourceType = reflect.TypeOf((*storage.PlanSource)(nil)).Elem()

// planSourceNodes - rejadagi manba tugunlari. Daraxt reflection bilan aylanadi (storage.PlanSources kabi): yangi tugun turi
// qöşilsa ham manba közdan qoçmaydi.
func planSourceNodes(plan *storage.PlanQuery) ([]storage.PlanSource, error) {
	var out []storage.PlanSource
	var bad error
	visited := map[uintptr]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if v.IsNil() || visited[v.Pointer()] {
				return
			}
			visited[v.Pointer()] = true
			walk(v.Elem())
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Struct:
			if reflect.PointerTo(v.Type()).Implements(planSourceType) {
				if !v.CanAddr() { // nusxa: şart asl tugunga tuşmaydi
					bad = fmt.Errorf("query: %s manbasiga qator çeklovini qöyib bölmadi", v.Type())
					return
				}
				out = append(out, v.Addr().Interface().(storage.PlanSource))
			}
			for i := 0; i < v.NumField(); i++ {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		case reflect.Map:
			for _, k := range v.MapKeys() {
				walk(v.MapIndex(k))
			}
		}
	}
	walk(reflect.ValueOf(plan))
	return out, bad
}

type scoper struct {
	idx   *schemaIndex
	scope ScopeFunc
}

func (a *scoper) apply(src storage.PlanSource) error {
	switch x := src.(type) {
	case *storage.PlanTable:
		kind := x.Kind
		if kind == "document_section" {
			kind = "document"
		}
		sc, err := a.scope(storage.SourceRef{Kind: kind, Name: x.Name})
		if err != nil || sc == nil {
			return err
		}
		if x.Kind != "document_section" {
			x.Filter, err = a.tableFilter(x.Kind, x.Name, x.Alias, sc)
			return err
		}
		// Tabel qismida sarlavha maydonlari yöq: hujjati körinadigan qatorlar. EXISTS, IN emas: bitta hujjat qatorlari
		// soralganda hujjat ID böyiça tekşiriladi, hamma ruxsat etilgan hujjatlar röyxati yiğilmaydi (100 000 hujjatda ~100 ms).
		const docAlias = "_d" // `_` bilan boşlanadigan taxallus skriptda taqiqlangan - toqnaşmaydi
		cond, err := a.tableFilter("document", x.Name, docAlias, sc)
		if err != nil {
			return err
		}
		uid := storage.ColType{Kind: storage.ValUUID}
		docID := &storage.PColumn{Alias: docAlias, Column: "id", T: uid}
		own := &storage.PBinary{Op: "=", L: docID, R: &storage.PColumn{Alias: x.Alias, Column: "doc_id", T: uid}, T: storage.ColType{Kind: storage.ValBool}}
		x.Filter = &storage.PExists{Sub: &storage.PlanQuery{
			Selects: []*storage.PlanSelect{{
				Items: []storage.PlanItem{{Name: "id", Expr: docID}},
				From:  &storage.PlanTable{Alias: docAlias, Kind: "document", Name: x.Name},
				Where: logic("AND", own, cond),
			}},
			Columns: []storage.PlanColumn{{Name: "id", Type: uid}},
		}}
		return nil

	case *storage.PlanSubquery:
		if x.Dataset == "" {
			return nil // oddiy içki sörov: uning manbalari alohida çeklanadi
		}
		sc, err := a.scope(storage.SourceRef{Kind: "dataset", Name: x.Dataset})
		if err != nil || sc == nil {
			return err
		}
		x.Filter, err = setsFilter("Dataset."+x.Dataset, x.Alias, x.Query.Columns, sc)
		return err

	case *storage.PlanVirtual:
		return a.applyVirtual(x)

	case *storage.PlanRows:
		return nil // qatorlarni sörov bergan tomonning özi beradi: bazadan heç narsa öqilmaydi
	}
	return fmt.Errorf("query: %T manbasiga qator çeklovini qöyib bölmadi", src)
}

// tableFilter - oddiy jadval (yoki registr harakatlari, provodkalar) uçun şart.
func (a *scoper) tableFilter(kind, name, alias string, sc *RowScope) (storage.PlanExpr, error) {
	if kind == "ledger" {
		uid := storage.ColType{Kind: storage.ValUUID}
		var alts []storage.PlanExpr
		for _, side := range []struct{ acc, sub string }{{"debit_account", "subconto_dt"}, {"credit_account", "subconto_ct"}} {
			alts = append(alts, inValues(&storage.PColumn{Alias: alias, Column: side.acc, T: uid}, sc.Accounts))
			for _, c := range sc.Subconto {
				alts = append(alts, equals(&storage.PSubconto{Alias: alias, Column: side.sub, Name: c.Field}, c.Value))
			}
		}
		return anyOf(alts), nil
	}
	rel, err := a.relation(kind, name)
	if err != nil {
		return nil, err
	}
	cols := make([]storage.PlanColumn, len(rel.cols))
	for i, c := range rel.cols {
		cols[i] = storage.PlanColumn{Name: c.name, Type: c.t.ColType}
	}
	return setsFilter(rel.label, alias, cols, sc)
}

func (a *scoper) relation(kind, name string) (*relation, error) {
	switch kind {
	case "catalog":
		return a.idx.catalog(name), nil
	case "document":
		return a.idx.document(name), nil
	case "register":
		return a.idx.register(name), nil
	case "info_register":
		return a.idx.infoRegister(name), nil
	case "dataset":
		return a.idx.dataset(name), nil
	}
	return nil, fmt.Errorf("query: %q turidagi manbaga qator çeklovini qöyib bölmadi", kind)
}

// applyVirtual - virtual jadval: şart uning ölçov şartiga VA bilan qöşiladi (guruhlaşdan OLDIN, jamlanma yöli bilan ham).
func (a *scoper) applyVirtual(v *storage.PlanVirtual) error {
	kind := "register"
	switch {
	case v.Kind == "info_slice_last":
		kind = "info_register"
	case strings.HasPrefix(v.Kind, "ledger_"):
		kind = "ledger"
	}
	sc, err := a.scope(storage.SourceRef{Kind: kind, Name: v.Register})
	if err != nil || sc == nil {
		return err
	}
	var cond storage.PlanExpr
	if kind == "ledger" {
		cond, err = ledgerVirtualFilter(v, sc)
	} else {
		cond, err = setsFilter(kind+":"+v.Register, v.CondAlias, v.Dims, sc)
	}
	if err != nil {
		return err
	}
	if v.Cond != nil {
		cond = logic("AND", v.Cond, cond)
	}
	v.Cond = cond
	return nil
}

func ledgerVirtualFilter(v *storage.PlanVirtual, sc *RowScope) (storage.PlanExpr, error) {
	accCols, suffixes := []string{"account"}, []string{""}
	if v.Kind == "ledger_turnover_drcr" {
		accCols, suffixes = []string{"debit_account", "credit_account"}, []string{"_dt", "_ct"}
	}
	uid := storage.ColType{Kind: storage.ValUUID}
	var alts []storage.PlanExpr
	for _, c := range accCols {
		alts = append(alts, inValues(&storage.PColumn{Alias: v.CondAlias, Column: c, T: uid}, sc.Accounts))
	}
	for _, c := range sc.Subconto {
		found := false
		for _, s := range v.Subconto {
			found = found || s.Name == c.Field
		}
		if !found { // hisob jami subcontosiz hisoblanadi: içida begona summa bölardi
			return nil, fmt.Errorf("Ledger.%s: rol çeklovi %s subcontosi böyiça, virtual jadvalda esa u yöq - argumentlarga %s qöşing (yoki işonçli skriptda query.privileged işlating)", v.Register, c.Field, c.Field)
		}
		for _, sfx := range suffixes {
			alts = append(alts, equals(&storage.PColumn{Alias: v.CondAlias, Column: c.Field + sfx, T: uid}, c.Value))
		}
	}
	return anyOf(alts), nil
}

// setsFilter - (a = x AND b = y) OR (c = z). Ustun topilmasa - xato: çeklovni jim taşlab bölmaydi.
func setsFilter(label, alias string, cols []storage.PlanColumn, sc *RowScope) (storage.PlanExpr, error) {
	var alts []storage.PlanExpr
	for _, set := range sc.Sets {
		var all storage.PlanExpr
		for _, c := range set {
			var col *storage.PColumn
			for _, pc := range cols {
				if strings.EqualFold(pc.Name, c.Field) {
					col = &storage.PColumn{Alias: alias, Column: pc.Name, T: pc.Type}
				}
			}
			if col == nil {
				return nil, fmt.Errorf("query: %s: qator çeklovidagi %q ustuni yöq", label, c.Field)
			}
			all = logic("AND", all, equals(col, c.Value))
		}
		if all == nil {
			return nil, fmt.Errorf("query: %s: qator çeklovi böş", label)
		}
		alts = append(alts, all)
	}
	return anyOf(alts), nil
}

func logic(op string, l, r storage.PlanExpr) storage.PlanExpr {
	if l == nil {
		return r
	}
	return &storage.PBinary{Op: op, L: l, R: r, T: storage.ColType{Kind: storage.ValBool}}
}

// anyOf - YOKI; böş röyxat - heç narsa (FALSE).
func anyOf(alts []storage.PlanExpr) storage.PlanExpr {
	var out storage.PlanExpr
	for _, a := range alts {
		if a != nil {
			out = logic("OR", out, a)
		}
	}
	if out == nil {
		return never()
	}
	return out
}

func never() storage.PlanExpr {
	return &storage.PLiteral{T: storage.ColType{Kind: storage.ValBool}, Text: "FALSE"}
}

func text(v string) storage.PlanExpr {
	return &storage.PLiteral{T: storage.ColType{Kind: storage.ValString}, Text: v}
}

// equals - ustun = qiymat. Havola ustunida qiymat UUID bölmasa (foydalanuvçi atributi notöğri töldirilgan) - heç narsa.
func equals(col storage.PlanExpr, v string) storage.PlanExpr {
	if col.Type().Kind == storage.ValUUID {
		id, err := uuid.Parse(v)
		if err != nil {
			return never()
		}
		v = id.String()
	}
	return &storage.PBinary{Op: "=", L: col, R: text(v), T: storage.ColType{Kind: storage.ValBool}}
}

func inValues(col storage.PlanExpr, vals []string) storage.PlanExpr {
	if len(vals) == 0 {
		return nil
	}
	list := make([]storage.PlanExpr, len(vals))
	for i, v := range vals {
		list[i] = text(v)
	}
	return &storage.PIn{X: col, List: list}
}
