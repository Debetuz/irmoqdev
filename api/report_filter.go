package api

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Manbali hisobotda maydon şarti (O127): `maydon__ne=qiymat`. Manbada aynan `maydon__ne` degan maydon ham bölsa kalit
// öşa maydonniki, şart esa `maydon:ne` bilan yoziladi (nomda ikki nuqta bölmaydi). Böş qiymatli qator "teng emas" da ham çiqadi. Röyxat vergul bilan,
// matn maydonida har qatorda bitta qiymat (matnning özida vergul bölişi mumkin). Eski `maydon=qiymat` va `maydon__from/__to`
// avvalgi maʼnosida qoladi (saqlangan variantlar). `maydon__eq` ulardan farqli: havolada guruh tanlansa içidagilarning hammasi,
// sonda hisobotda körinadigan (çiqimda manfiy) qiymat.
const reportMaxValues = 1000

// reportCheck - bazada emas, öqilgan qatorda tekşiriladigan son şarti: registr resursi işorasini (çiqim - manfiy) öqilgandan keyin
// oladi, SQLite'da decimal esa matn bölib yotadi. Şunda ikkala baza bir xil javob beradi.
type reportCheck struct {
	field, op string
	vals      []decimal.Decimal
}

func (c reportCheck) ok(v any) bool {
	d, has := reportDecimal(v)
	equal := func() bool { return has && slices.ContainsFunc(c.vals, d.Equal) }
	switch c.op {
	case "empty":
		return !has
	case "filled":
		return has
	case "ne":
		return !equal()
	case "gt":
		return has && d.GreaterThan(c.vals[0])
	case "lt":
		return has && d.LessThan(c.vals[0])
	}
	return equal()
}

// reportFilter - hisobot sörovidan ajratilgan şartlar; rest - qolgan (eski köriniş) parametrlari.
type reportFilter struct {
	where  []storage.Condition
	checks []reportCheck
	rest   url.Values
}

func (f reportFilter) apply(recs []storage.Record) []storage.Record {
	if len(f.checks) == 0 {
		return recs
	}
	return slices.DeleteFunc(recs, func(r storage.Record) bool {
		return slices.ContainsFunc(f.checks, func(c reportCheck) bool { return !c.ok(r.Fields[c.field]) })
	})
}

// reportFilter - field: filtrga ruxsat etilgan maydonlar, signed: qiymati öqilgandan keyin özgaradigan resurslar.
func (s *Server) reportFilter(r *http.Request, rep *metadata.ReportDef, field func(string) (metadata.FieldDef, bool), signed map[string]bool) (reportFilter, error) {
	out := reportFilter{rest: url.Values{}}
	in := r.URL.Query()
	var hidden map[string]bool
	for _, key := range sortedKeys(in) {
		vals := in[key]
		name, op := key, ""
		f, known := field(key)
		if base, o, ok := metadata.SplitReportCond(key); !known && ok {
			name, op = base, o
			if f, known = field(name); !known {
				return out, fmt.Errorf("noma'lum query parametri %q", key)
			}
		}
		raw := ""
		if len(vals) > 0 {
			raw = vals[0]
		}
		if op == "" {
			out.rest[key] = vals
			continue
		}
		if hidden == nil {
			if hidden = s.featureState(r.Context()).reportHidden(rep); hidden == nil {
				hidden = map[string]bool{}
			}
		}
		if hidden[name] {
			return out, fmt.Errorf("query parametri %q: %q maydoni yaşirilgan, u böyiça tanlab bölmaydi", key, name)
		}
		cond, check, err := s.reportCondition(r, f, op, raw, signed[name])
		if err != nil {
			return out, fmt.Errorf("query parametri %q: %w", key, err)
		}
		if check != nil {
			out.checks = append(out.checks, *check)
		} else {
			out.where = append(out.where, cond)
		}
	}
	return out, nil
}

func (s *Server) reportCondition(r *http.Request, f metadata.FieldDef, op, raw string, signed bool) (cond storage.Condition, check *reportCheck, err error) {
	if _, chars := f.RefChartOfCharacteristics(); chars {
		return cond, nil, fmt.Errorf("xususiyatlar maydonida şart qöllanmaydi (?%s.xususiyat=qiymat)", f.Name)
	}
	if op == "empty" || op == "filled" {
		if raw != "true" && raw != "1" {
			return cond, nil, fmt.Errorf("qiymati true bölişi kerak")
		}
	}
	vals := []string{raw}
	if op == "in" {
		sep := ","
		if f.Type == metadata.TypeString {
			sep = "\n"
		}
		vals = vals[:0]
		for _, v := range strings.Split(raw, sep) {
			if v = strings.TrimSpace(v); v != "" {
				vals = append(vals, v)
			}
		}
		if len(vals) > reportMaxValues {
			return cond, nil, fmt.Errorf("köpi bilan %d ta qiymat", reportMaxValues)
		}
	}
	blank := storage.Condition{Column: f.Name, Op: storage.OpIsNull}
	if f.Type == metadata.TypeString || f.Type == metadata.TypeEnum {
		blank = storage.Condition{Op: storage.OpAnyOf, Value: []storage.Condition{blank, {Column: f.Name, Op: storage.OpEq, Value: ""}}}
	}
	not := func(c storage.Condition) storage.Condition {
		return storage.Condition{Op: storage.OpNot, Value: []storage.Condition{c}}
	}
	number := f.Type == metadata.TypeDecimal || (signed && f.Type == metadata.TypeInt64)
	if number && op != "has" {
		check = &reportCheck{field: f.Name, op: op}
		if op == "empty" || op == "filled" {
			return cond, check, nil
		}
		for _, v := range vals {
			if _, err := parseQueryValue(f, v); err != nil {
				return cond, nil, err
			}
			d, err := decimal.NewFromString(v)
			if err != nil {
				return cond, nil, err
			}
			check.vals = append(check.vals, d)
		}
		return cond, check, nil
	}
	switch op {
	case "empty":
		return blank, nil, nil
	case "filled":
		return not(blank), nil, nil
	case "has":
		if f.Type != metadata.TypeString {
			return cond, nil, fmt.Errorf("«içida bor» faqat matn maydoni uçun (turi: %s)", f.Type)
		}
		return storage.Condition{Column: f.Name, Op: storage.OpContains, Value: raw}, nil, nil
	case "gt", "lt":
		if f.Type != metadata.TypeInt64 && f.Type != metadata.TypeTimestamp {
			return cond, nil, fmt.Errorf("katta/kiçik faqat son va sana maydoni uçun (turi: %s)", f.Type)
		}
		v, err := parseQueryValue(f, raw)
		if err != nil {
			return cond, nil, err
		}
		cmp := storage.OpGt
		if op == "lt" {
			cmp = storage.OpLt
		}
		return storage.Condition{Column: f.Name, Op: cmp, Value: v}, nil, nil
	}
	if cond, err = s.oneOf(r, f, vals); err != nil {
		return cond, nil, err
	}
	if op == "ne" {
		cond = not(cond)
	}
	return cond, nil, nil
}

// oneOf - maydon qiymati vals dan biri (havolada guruh bölsa - içidagilar ham).
func (s *Server) oneOf(r *http.Request, f metadata.FieldDef, vals []string) (storage.Condition, error) {
	cond := storage.Condition{Column: f.Name, Op: storage.OpIn}
	switch f.Type {
	case metadata.TypeRef, metadata.TypeUUID:
		ids := make([]string, 0, len(vals))
		for _, v := range vals {
			u, err := uuid.Parse(v)
			if err != nil {
				return cond, fmt.Errorf("%q UUID emas", v)
			}
			ids = append(ids, u.String())
		}
		cond.Value = ids
		if tree, ok := s.refTree(r, f); ok {
			tree.IDs = ids
			cond.Op, cond.Value = storage.OpInTree, tree
		}
	case metadata.TypeInt64:
		ns := make([]int64, 0, len(vals))
		for _, v := range vals {
			n, err := parseQueryValue(f, v)
			if err != nil {
				return cond, err
			}
			ns = append(ns, n.(int64))
		}
		cond.Value = ns
	case metadata.TypeString, metadata.TypeEnum:
		for _, v := range vals {
			if _, err := parseQueryValue(f, v); err != nil {
				return cond, err
			}
		}
		cond.Value = append([]string{}, vals...)
	default: // bool, timestamp: röyxat emas, bitta qiymat
		if len(vals) != 1 {
			return cond, fmt.Errorf("röyxat bu maydon uçun qöllanmaydi (turi: %s)", f.Type)
		}
		v, err := parseQueryValue(f, vals[0])
		if err != nil {
			return cond, err
		}
		cond.Op, cond.Value = storage.OpEq, v
	}
	return cond, nil
}

// refTree - havola maydoni daraxti, foydalanuvçi köra oladigan qismi. Maʼlumotnoma yoki hisoblar rejasini öqiş huquqi bölmasa,
// `parent` roldan yaşirilgan yoki qator çeklovi heç narsa bermasa daraxt oçilmaydi (ok=false, qiymatning özi solişturiladi): aks
// holda element qaysi guruhda ekanini şu filtr bilan bilib olsa bölardi.
func (s *Server) refTree(r *http.Request, f metadata.FieldDef) (tree storage.Tree, ok bool) {
	if f.Type != metadata.TypeRef {
		return tree, false
	}
	p := principalOf(r)
	if c, is := f.RefCatalog(); is {
		if !c.Hierarchical || !p.can(metadata.PermCatalogs, c.Name, metadata.ActionRead) || p.hiddenSet(metadata.PermCatalogs, c.Name)["parent"] {
			return tree, false
		}
		conds, deny, err := p.scope(metadata.PermCatalogs, c.Name, metadata.ActionRead).conditions()
		return storage.Tree{Table: postgres.CatalogTable(c.Name), Parent: "parent", Where: conds}, err == nil && !deny
	}
	if c, is := f.RefChartOfAccounts(); is {
		return storage.Tree{Table: postgres.ChartTable(c.Name), Parent: "parent_id"}, p.can(metadata.PermCharts, c.Name, metadata.ActionRead)
	}
	return tree, false
}
