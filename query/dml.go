package query

// So'rov tilida INSERT / UPDATE / DELETE (2026-12-07, foydalanuvchi qarori). XOM SQL'ga AYLANMAYDI: bu paket faqat
// matnni o'qiydi va tekshiradi, o'qish rejasini (SELECT) quradi; yozishni chaqiruvchi (api) platformaning ODDIY
// yozish yo'li bilan bajaradi - har yozuv uchun turlar, before_write, formula va required_when, versiya (optimistic
// concurrency), tarix, almashuv jurnali - hammasi bitta tranzaksiyada. Shunday qilib DML 1C'dagi "obyekt modeli
// orqali yozish" qoidasini buzmaydi (docs/sorov_tili_tahlil_2026-12-07.html, 4.7).
//
//	UPDATE Catalog.Items AS i SET price = i.price * 1.1 WHERE i.unit = &U
//	UPDATE Document.Sale SET memo = 'eski' WHERE date < &D          -- faqat o'tkazilmagan hujjatlar, sarlavha
//	INSERT INTO Catalog.Units (title) VALUES ('kg'), ('dona')
//	INSERT INTO Catalog.Items (title, unit, price) SELECT ... FROM ...
//	DELETE FROM Catalog.Items WHERE ...                              -- o'chirish belgisi (jismoniy o'chirish emas)
//
// Nishon: faqat Catalog.X va Document.X (INSERT - faqat Catalog). Registr, buxgalteriya, ma'lumot registri -
// rad etiladi: ularga yozish faqat hujjatni o'tkazish orqali. Tizim ustunlari (id, version, deleted, posted,
// number, date, created_at, updated_at) SET/INSERT'da taqiqlangan.

import (
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// DMLStatement — o'qilgan DML (sxemaga bog'lanmagan).
type DMLStatement struct {
	node
	Kind    string // "INSERT", "UPDATE", "DELETE"
	Target  []string
	Alias   string
	Set     []DMLSet
	Where   Expr
	Columns []string
	Values  [][]Expr
	Select  *Query
}

// DMLSet — `ustun = ifoda`.
type DMLSet struct {
	node
	Column string
	Expr   Expr
}

// IsDML — matn INSERT/UPDATE/DELETE bilan boshlanadimi (izohlar o'tkazib yuboriladi).
func IsDML(src string) bool {
	toks, err := lex(src)
	if err != nil || len(toks) == 0 || toks[0].kind != tIdent {
		return false
	}
	switch strings.ToUpper(toks[0].text) {
	case "INSERT", "UPDATE", "DELETE":
		return true
	}
	return false
}

func (p *parser) isWord(w string) bool {
	t := p.peek()
	return t.kind == tIdent && strings.EqualFold(t.text, w)
}

func (p *parser) expectWord(w string) error {
	if !p.isWord(w) {
		t := p.peek()
		return p.errf(t.pos, "%s kutilgan edi, %s topildi", w, p.describe(t))
	}
	p.next()
	return nil
}

// parseDMLTarget — `Catalog.Items [AS i]` (taxallus faqat AS bilan yoki SET/WHERE/( bo'lmagan so'z).
func (p *parser) parseDMLTarget(st *DMLStatement) error {
	first, err := p.expectIdent("jadval nomi")
	if err != nil {
		return err
	}
	st.Target = []string{first.text}
	for p.isPunct(".") && p.peekN(1).kind == tIdent {
		p.next()
		st.Target = append(st.Target, p.next().text)
	}
	if p.acceptKw("AS") {
		a, err := p.expectIdent("taxallus")
		if err != nil {
			return err
		}
		st.Alias = a.text
	} else if t := p.peek(); t.kind == tIdent && !strings.EqualFold(t.text, "SET") && !strings.EqualFold(t.text, "VALUES") {
		st.Alias = p.next().text
	}
	return nil
}

// ParseDML — DML matnini AST'ga aylantiradi.
func ParseDML(src string) (*DMLStatement, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	start := p.peek()
	st := &DMLStatement{node: node{start.pos}}
	switch {
	case p.isWord("UPDATE"):
		p.next()
		st.Kind = "UPDATE"
		if err := p.parseDMLTarget(st); err != nil {
			return nil, err
		}
		if err := p.expectWord("SET"); err != nil {
			return nil, err
		}
		for {
			col, err := p.expectIdent("ustun nomi")
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct("="); err != nil {
				return nil, err
			}
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			st.Set = append(st.Set, DMLSet{node: node{col.pos}, Column: col.text, Expr: e})
			if !p.acceptPunct(",") {
				break
			}
		}
		if p.acceptKw("WHERE") {
			if st.Where, err = p.parseExpr(); err != nil {
				return nil, err
			}
		}
	case p.isWord("DELETE"):
		p.next()
		st.Kind = "DELETE"
		if err := p.expectKw("FROM"); err != nil {
			return nil, err
		}
		if err := p.parseDMLTarget(st); err != nil {
			return nil, err
		}
		if p.acceptKw("WHERE") {
			if st.Where, err = p.parseExpr(); err != nil {
				return nil, err
			}
		}
	case p.isWord("INSERT"):
		p.next()
		st.Kind = "INSERT"
		if err := p.expectWord("INTO"); err != nil {
			return nil, err
		}
		first, err := p.expectIdent("jadval nomi")
		if err != nil {
			return nil, err
		}
		st.Target = []string{first.text}
		for p.isPunct(".") && p.peekN(1).kind == tIdent {
			p.next()
			st.Target = append(st.Target, p.next().text)
		}
		if err := p.expectPunct("("); err != nil {
			return nil, err
		}
		for {
			c, err := p.expectIdent("ustun nomi")
			if err != nil {
				return nil, err
			}
			st.Columns = append(st.Columns, c.text)
			if !p.acceptPunct(",") {
				break
			}
		}
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		if p.isWord("VALUES") {
			p.next()
			for {
				if err := p.expectPunct("("); err != nil {
					return nil, err
				}
				var row []Expr
				for {
					e, err := p.parseExpr()
					if err != nil {
						return nil, err
					}
					row = append(row, e)
					if !p.acceptPunct(",") {
						break
					}
				}
				if err := p.expectPunct(")"); err != nil {
					return nil, err
				}
				st.Values = append(st.Values, row)
				if !p.acceptPunct(",") {
					break
				}
			}
		} else {
			q, err := p.parseQuery(false)
			if err != nil {
				return nil, err
			}
			st.Select = q
		}
	default:
		return nil, p.errf(start.pos, "INSERT, UPDATE yoki DELETE kutilgan edi")
	}
	p.acceptPunct(";")
	if t := p.peek(); t.kind != tEOF {
		return nil, p.errf(t.pos, "kutilmagan %s — so'rov tugashi kutilgan edi", p.describe(t))
	}
	return st, nil
}

// DMLPlan — tekshirilgan DML: qaysi obyekt, qaysi ustunlar, o'qish rejasi yoki VALUES.
type DMLPlan struct {
	Kind    string // INSERT | UPDATE | DELETE
	Group   string // "catalog" | "document"
	Object  string
	Columns []string // SET yoki INSERT ustunlari (tartibda)
	// Read — UPDATE/DELETE: SELECT __id, __version[, __posted], __s0.. (SET qiymatlari); INSERT ... SELECT: foydalanuvchi so'rovi.
	Read *storage.PlanQuery
	// Values — INSERT ... VALUES: har katak literal matni (nil - NULL) yoki parametr nomi.
	Values [][]DMLValue
}

// DMLValue — VALUES katagi.
type DMLValue struct {
	Param string // bo'sh emas - &parametr
	Text  string
	Null  bool
}

// DMLSystemColumns — SET/INSERT'da taqiqlangan tizim ustunlari.
var DMLSystemColumns = map[string]bool{"id": true, "version": true, "deleted": true, "posted": true, "number": true,
	"date": true, "created_at": true, "updated_at": true, "state": true}

// PrepareDML — DML matnini o'qib, sxemaga tekshiradi.
func PrepareDML(src string, reg *metadata.SchemaRegistry) (*DMLPlan, error) {
	st, err := ParseDML(src)
	if err != nil {
		return nil, err
	}
	pl := &DMLPlan{Kind: st.Kind}
	if len(st.Target) != 2 {
		return nil, errAt(st.P, "nishon Catalog.X yoki Document.X bo'lishi kerak")
	}
	var fields []metadata.FieldDef
	switch strings.ToLower(st.Target[0]) {
	case "catalog":
		c, ok := reg.Catalog(st.Target[1])
		if !ok {
			return nil, errAt(st.P, "Catalog.%s sxemada yo'q", st.Target[1])
		}
		pl.Group, pl.Object, fields = "catalog", c.Name, c.Attributes
	case "document":
		d, ok := reg.Document(st.Target[1])
		if !ok {
			return nil, errAt(st.P, "Document.%s sxemada yo'q", st.Target[1])
		}
		if st.Kind == "INSERT" {
			return nil, errAt(st.P, "INSERT faqat Catalog'ga; hujjat jadval qismlari bilan - ishlovda documents.%s.add(...)", d.Name)
		}
		pl.Group, pl.Object, fields = "document", d.Name, d.HeaderFields
	default:
		return nil, errAt(st.P, "%s'ga DML yo'q: faqat Catalog va Document; registr va buxgalteriya yozuvlari faqat hujjatni o'tkazish orqali", st.Target[0])
	}
	known := map[string]metadata.FieldDef{}
	for _, f := range fields {
		known[strings.ToLower(f.Name)] = f
	}
	column := func(name string, pos Pos) (string, error) {
		if DMLSystemColumns[strings.ToLower(name)] {
			return "", errAt(pos, "%q tizim ustuni - uni DML bilan o'zgartirib bo'lmaydi", name)
		}
		f, ok := known[strings.ToLower(name)]
		if !ok {
			return "", errAt(pos, "%s.%s'da %q maydoni yo'q", st.Target[0], pl.Object, name)
		}
		return f.Name, nil
	}
	target := &TableSource{node: node{st.P}, Path: st.Target, Alias: st.Alias}
	switch st.Kind {
	case "UPDATE", "DELETE":
		idPath := func(c string) Expr {
			if st.Alias != "" {
				return &Path{node: node{st.P}, Parts: []string{st.Alias, c}}
			}
			return &Path{node: node{st.P}, Parts: []string{c}}
		}
		sel := &Select{node: node{st.P}, From: target, Where: st.Where, Items: []SelectItem{
			{node: node{st.P}, Expr: idPath("id"), Alias: "__id"},
			{node: node{st.P}, Expr: idPath("version"), Alias: "__version"},
		}}
		if pl.Group == "document" {
			sel.Items = append(sel.Items, SelectItem{node: node{st.P}, Expr: idPath("posted"), Alias: "__posted"})
		}
		seen := map[string]bool{}
		for i, s := range st.Set {
			c, err := column(s.Column, s.P)
			if err != nil {
				return nil, err
			}
			if seen[c] {
				return nil, errAt(s.P, "%q ikki marta berilgan", c)
			}
			seen[c] = true
			pl.Columns = append(pl.Columns, c)
			sel.Items = append(sel.Items, SelectItem{node: node{s.P}, Expr: s.Expr, Alias: fmt.Sprintf("__s%d", i)})
		}
		// `SET maydon = &P`: &P turi maydon turidan (aks holda "turi aniqlanmadi").
		var hints map[string]storage.ColType
		var probe []SelectItem
		var probeParams []string
		for i, s := range st.Set {
			if p, ok := s.Expr.(*Param); ok {
				probe = append(probe, SelectItem{node: node{s.P}, Expr: idPath(pl.Columns[i])})
				probeParams = append(probeParams, p.Name)
			}
		}
		if len(probe) > 0 {
			pp, err := Resolve(&Query{node: node{st.P}, Selects: []*Select{{node: node{st.P}, From: target, Items: probe}}}, reg)
			if err != nil {
				return nil, err
			}
			hints = map[string]storage.ColType{}
			for i, name := range probeParams {
				if prev, ok := hints[name]; ok && prev != pp.Columns[i].Type {
					return nil, errAt(st.P, "&%s parametri turli turdagi maydonlarga berilgan", name)
				}
				hints[name] = pp.Columns[i].Type
			}
		}
		pq, err := resolveWithParams(&Query{node: node{st.P}, Selects: []*Select{sel}}, reg, hints, nil)
		if err != nil {
			return nil, err
		}
		base := len(sel.Items) - len(st.Set)
		for i, c := range pl.Columns {
			if msg := dmlAssignable(known[strings.ToLower(c)], pq.Columns[base+i]); msg != "" {
				return nil, errAt(st.Set[i].P, "%s: %s", c, msg)
			}
		}
		pl.Read = pq
	case "INSERT":
		seen := map[string]bool{}
		for _, c := range st.Columns {
			name, err := column(c, st.P)
			if err != nil {
				return nil, err
			}
			if seen[name] {
				return nil, errAt(st.P, "%q ikki marta berilgan", name)
			}
			seen[name] = true
			pl.Columns = append(pl.Columns, name)
		}
		if st.Select != nil {
			pq, err := Resolve(st.Select, reg)
			if err != nil {
				return nil, err
			}
			if len(pq.Columns) != len(pl.Columns) {
				return nil, errAt(st.P, "SELECT %d ta ustun beradi, INSERT %d ta ustun kutadi", len(pq.Columns), len(pl.Columns))
			}
			for i, c := range pl.Columns {
				if msg := dmlAssignable(known[strings.ToLower(c)], pq.Columns[i]); msg != "" {
					return nil, errAt(st.P, "%s: %s", c, msg)
				}
			}
			pl.Read = pq
			break
		}
		for _, row := range st.Values {
			if len(row) != len(pl.Columns) {
				return nil, errAt(st.P, "VALUES qatorida %d ta qiymat, ustunlar %d ta", len(row), len(pl.Columns))
			}
			out := make([]DMLValue, len(row))
			for i, e := range row {
				v, ok := dmlValue(e)
				if !ok {
					return nil, errAt(e.Position(), "VALUES'da faqat literal yoki &parametr (ifoda uchun INSERT ... SELECT)")
				}
				out[i] = v
			}
			pl.Values = append(pl.Values, out)
		}
	}
	return pl, nil
}

func dmlValue(e Expr) (DMLValue, bool) {
	switch x := e.(type) {
	case *Param:
		return DMLValue{Param: x.Name}, true
	case *Literal:
		if x.Kind == LitNull {
			return DMLValue{Null: true}, true
		}
		if x.Kind == LitBool {
			return DMLValue{Text: strings.ToLower(x.Text)}, true
		}
		return DMLValue{Text: x.Text}, true
	case *Unary:
		if l, ok := x.X.(*Literal); ok && x.Op == "-" && (l.Kind == LitInt || l.Kind == LitDecimal) {
			return DMLValue{Text: "-" + l.Text}, true
		}
	}
	return DMLValue{}, false
}

// dmlAssignable — SET/INSERT qiymati turi maydonga mosmi (aniq tekshiruv yozishda - API coerceFields).
func dmlAssignable(f metadata.FieldDef, c storage.PlanColumn) string {
	k := c.Type.Kind
	if k == storage.ValNull {
		return ""
	}
	ok := false
	switch f.Type {
	case metadata.TypeDecimal:
		ok = k == storage.ValDecimal || k == storage.ValInt
	case metadata.TypeInt64:
		ok = k == storage.ValInt
	case metadata.TypeString, metadata.TypeEnum:
		ok = k == storage.ValString
	case metadata.TypeBool:
		ok = k == storage.ValBool
	case metadata.TypeTimestamp:
		ok = k == storage.ValTimestamp
	case metadata.TypeRef:
		ok = k == storage.ValUUID || k == storage.ValString
	default:
		ok = true
	}
	if !ok {
		return fmt.Sprintf("qiymat turi %s maydon turiga (%s) mos emas", c.Type, f.Type)
	}
	return ""
}
