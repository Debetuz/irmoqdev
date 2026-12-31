package businesslogic

// `query` global'ining qisqa o'qish metodlari (2026-12-07, P1.5 va P2.7):
//
//	doc   := query.get("Document.Sale", id)               // sarlavha yoki undefined
//	lines := query.rows("Document.Sale.rows", id)          // tabel qismi qatorlari (line_no tartibida)
//	items := query.find("Catalog.Items", {code: "A-1"})   // shart bo'yicha qatorlar (ko'pi bilan 1000)
//	name  := query.title("Catalog.Counterparties", id)     // ko'rinadigan nom
//	price := query.slice_last("InfoRegister.Prices", {item: x}, period)  // 1C СрезПоследних
//	acc   := query.account("Catalog.ExpenseItems", id, "account", "acc_9431")  // 0.43, query_account.go
//
// Hammasi so'rov tili ustida quriladi (bir xil runner, faqat o'qish, parametrlar &p bilan — qiymat SQL
// matniga yozilmaydi); manba va ustun nomlari qat'iy identifikator shakliga tekshiriladi. query.run kabi
// TRANZAKSIYADAN OLDIN bajariladi va qulflanmaydi (qoldiq nazorati — balances.<R>.get).

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/d5/tengo/v2"
)

var (
	sourceRe = regexp.MustCompile(`^(Catalog|Document|Task|InfoRegister|Register|Chart|Ledger)\.[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)
	identRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

const queryFindLimit = 1000

// queryHelper — qo'shimcha metodlar (nil — bunday metod yo'q).
func (q *queryNamespace) queryHelper(name string) tengo.CallableFunc {
	switch name {
	case "get":
		return q.get
	case "rows":
		return q.rows
	case "find":
		return q.find
	case "title":
		return q.title
	case "slice_last":
		return q.sliceLast
	case "account":
		return q.account
	}
	return nil
}

func (q *queryNamespace) exec(fn, src string, params map[string]interface{}) (tengo.Object, error) {
	if q.runner == nil {
		return nil, fmt.Errorf("businesslogic: query.%s: bu ijroda so'rov bajarish imkoni yo'q", fn)
	}
	rows, err := q.runner(src, params)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: query.%s: %w", fn, err)
	}
	out := make([]tengo.Object, len(rows))
	for i, row := range rows {
		cells := make(map[string]tengo.Object, len(row))
		for k, v := range row {
			c, err := queryResultValue(v)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: query.%s: %q ustuni: %w", fn, k, err)
			}
			cells[k] = c
		}
		out[i] = &tengo.ImmutableMap{Value: cells}
	}
	return &tengo.ImmutableArray{Value: out}, nil
}

func sourceArg(o tengo.Object, fn string) (string, error) {
	s, err := strArg(o, "query."+fn, "manba")
	if err != nil {
		return "", err
	}
	if !sourceRe.MatchString(s) {
		return "", fmt.Errorf("businesslogic: query.%s: manba %q noto'g'ri (masalan \"Catalog.Items\", \"Document.Sale.rows\")", fn, s)
	}
	return s, nil
}

// whereFrom — {ustun: qiymat} dan "t.a = &p0 AND t.b IS NULL" (tartib — ustun nomi bo'yicha).
func whereFrom(filter map[string]tengo.Object, alias, fn string, params map[string]interface{}) (string, error) {
	keys := make([]string, 0, len(filter))
	for k := range filter {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var conds []string
	for i, k := range keys {
		if !identRe.MatchString(k) {
			return "", fmt.Errorf("businesslogic: query.%s: ustun nomi %q noto'g'ri", fn, k)
		}
		col := k
		if alias != "" {
			col = alias + "." + k
		}
		v := filter[k]
		if _, ok := v.(*tengo.Undefined); ok {
			conds = append(conds, col+" IS NULL")
			continue
		}
		gv, err := queryArgValue(tengo.ToInterface(v))
		if err != nil {
			return "", fmt.Errorf("businesslogic: query.%s: %s: %w", fn, k, err)
		}
		if _, isList := gv.([]interface{}); isList {
			return "", fmt.Errorf("businesslogic: query.%s: %s: massiv qabul qilinmaydi, query.run va `IN (&Royxat)` işlating", fn, k)
		}
		p := fmt.Sprintf("p%d", i)
		params[p] = gv
		conds = append(conds, col+" = &"+p)
	}
	return strings.Join(conds, " AND "), nil
}

func idArg(o tengo.Object, fn string) (string, bool, error) {
	if _, ok := o.(*tengo.Undefined); ok {
		return "", false, nil
	}
	s, err := strArg(o, "query."+fn, "id")
	if err != nil {
		return "", false, err
	}
	return s, s != "", nil
}

func firstOrUndefined(o tengo.Object) tengo.Object {
	if a, ok := o.(*tengo.ImmutableArray); ok && len(a.Value) > 0 {
		return a.Value[0]
	}
	return tengo.UndefinedValue
}

// get — query.get(manba, id): bitta qator yoki undefined.
func (q *queryNamespace) get(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("businesslogic: query.get(manba, id) 2 ta argument talab qiladi, %d ta berildi", len(args))
	}
	src, err := sourceArg(args[0], "get")
	if err != nil {
		return nil, err
	}
	id, ok, err := idArg(args[1], "get")
	if err != nil || !ok {
		return tengo.UndefinedValue, err
	}
	res, err := q.exec("get", "SELECT * FROM "+src+" AS t WHERE t.id = &id", map[string]interface{}{"id": id})
	if err != nil {
		return nil, err
	}
	return firstOrUndefined(res), nil
}

// rows — query.rows("Document.X.qism", hujjat_id): tabel qismi qatorlari.
func (q *queryNamespace) rows(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("businesslogic: query.rows(\"Document.X.qism\", hujjat_id) 2 ta argument talab qiladi, %d ta berildi", len(args))
	}
	src, err := sourceArg(args[0], "rows")
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(src, "Document.") || strings.Count(src, ".") != 2 {
		return nil, fmt.Errorf("businesslogic: query.rows: manba tabel qismi bo'lishi kerak (\"Document.Sale.rows\"), %q berildi", src)
	}
	id, ok, err := idArg(args[1], "rows")
	if err != nil {
		return nil, err
	}
	if !ok {
		return &tengo.ImmutableArray{}, nil
	}
	return q.exec("rows", "SELECT * FROM "+src+" AS t WHERE t.doc_id = &id ORDER BY t.line_no", map[string]interface{}{"id": id})
}

// find — query.find(manba, {ustun: qiymat}[, limit]): shartga mos qatorlar.
func (q *queryNamespace) find(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("businesslogic: query.find(manba, shart[, limit]) 2 yoki 3 ta argument talab qiladi, %d ta berildi", len(args))
	}
	src, err := sourceArg(args[0], "find")
	if err != nil {
		return nil, err
	}
	filter := mapElems(args[1])
	if filter == nil {
		return nil, fmt.Errorf("businesslogic: query.find: shart map bo'lishi kerak, %s berildi", args[1].TypeName())
	}
	limit := int64(queryFindLimit)
	if len(args) == 3 {
		if limit, err = intArg(args[2], "query.find", "limit"); err != nil {
			return nil, err
		}
		if limit < 1 || limit > queryFindLimit {
			return nil, fmt.Errorf("businesslogic: query.find: limit 1..%d bo'lishi kerak", queryFindLimit)
		}
	}
	params := map[string]interface{}{}
	where, err := whereFrom(filter, "t", "find", params)
	if err != nil {
		return nil, err
	}
	text := "SELECT * FROM " + src + " AS t"
	if where != "" {
		text += " WHERE " + where
	}
	return q.exec("find", text+fmt.Sprintf(" LIMIT %d", limit), params)
}

// titleColumns — ko'rinadigan nom uchun ustunlar tartibi (sxemada yo'q ustun e'tiborsiz).
var titleColumns = []string{"title", "name", "description", "number", "code"}

// title — query.title(manba, id): title/name/description/number/code dan birinchisi; topilmasa "".
func (q *queryNamespace) title(args ...tengo.Object) (tengo.Object, error) {
	row, err := q.get(args...)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	m := mapElems(row)
	if m == nil {
		return &tengo.String{Value: ""}, nil
	}
	for _, c := range titleColumns {
		if s, ok := m[c].(*tengo.String); ok && strings.TrimSpace(s.Value) != "" {
			return s, nil
		}
	}
	if s, ok := m["id"].(*tengo.String); ok {
		return s, nil
	}
	return &tengo.String{Value: ""}, nil
}

// sliceLast — query.slice_last("InfoRegister.X", {o'lchov: qiymat}[, sana]): 1C СрезПоследних. Sana
// berilmasa — eng so'nggi qiymat. Natija — massiv (har o'lchov kaliti bo'yicha bitta qator).
func (q *queryNamespace) sliceLast(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 1 || len(args) > 3 {
		return nil, fmt.Errorf("businesslogic: query.slice_last(manba[, shart[, sana]]) 1-3 ta argument talab qiladi, %d ta berildi", len(args))
	}
	src, err := sourceArg(args[0], "slice_last")
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(src, "InfoRegister.") || strings.Count(src, ".") != 1 {
		return nil, fmt.Errorf("businesslogic: query.slice_last: manba ma'lumot registri bo'lishi kerak (\"InfoRegister.Prices\")")
	}
	params := map[string]interface{}{}
	where := ""
	if len(args) >= 2 {
		if _, und := args[1].(*tengo.Undefined); !und {
			filter := mapElems(args[1])
			if filter == nil {
				return nil, fmt.Errorf("businesslogic: query.slice_last: shart map bo'lishi kerak, %s berildi", args[1].TypeName())
			}
			if where, err = whereFrom(filter, "", "slice_last", params); err != nil {
				return nil, err
			}
		}
	}
	asOf := "9999-12-31T23:59:59Z"
	if len(args) == 3 {
		if _, und := args[2].(*tengo.Undefined); !und {
			t, err := scriptTime(args[2], "query.slice_last")
			if err != nil {
				return nil, err
			}
			asOf = t.Format("2006-01-02T15:04:05.999999999Z07:00")
		}
	}
	params["asof"] = asOf
	vt := src + ".SliceLast(&asof"
	if where != "" {
		vt += ", " + where
	}
	return q.exec("slice_last", "SELECT * FROM "+vt+") AS t", params)
}
