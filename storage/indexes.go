package storage

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// E'lon qilingan indekslar (B66, `indexes:`) va standart tartib (B65, `order_by:`) uchun neytral turlar.

// OrderKey — standart tartibning bitta ustuni: Query.OrderBy'dan OLDIN qo'llanadi. Bo'sh qiymatlar (NULL yoki
// bo'sh matn) har doim OXIRIDA — "tartib berilmagan" birinchi degani emas.
type OrderKey struct {
	Column string
	Desc   bool
}

// IndexPrefixUnique / IndexPrefixPlain — e'lon qilingan indekslar nomining boshi (boshqa indekslardan ajratish uchun).
const (
	IndexPrefixUnique = "uq_"
	IndexPrefixPlain  = "dix_"
)

// DeclaredIndex — sxemada e'lon qilingan bitta indeks, jadval va ustun nomlari backend'niki.
type DeclaredIndex struct {
	Name    string
	Table   string
	Object  string   // "Catalog.Counterparties"
	Fields  []string // maydon nomlari (xabar uchun)
	Columns []string // jadvaldagi ustun nomlari
	Unique  bool
	NonText []bool // true — ustun matn emas (bo'sh matn sharti qo'yilmaydi)
}

// Where — qisman indeks sharti: noyoblikda bo'sh matn qiymatlari hisobga olinmaydi (ixtiyoriy rekvizit "" saqlanadi).
func (d DeclaredIndex) Where() string {
	if !d.Unique {
		return ""
	}
	var parts []string
	for i, c := range d.Columns {
		if !d.NonText[i] {
			parts = append(parts, c+" <> ''")
		}
	}
	return strings.Join(parts, " AND ")
}

// SQL — CREATE INDEX operatori (ikkala backend sintaksisi bir xil).
func (d DeclaredIndex) SQL() string {
	kind := "INDEX"
	if d.Unique {
		kind = "UNIQUE INDEX"
	}
	s := fmt.Sprintf("CREATE %s %s ON %s (%s)", kind, d.Name, d.Table, strings.Join(d.Columns, ", "))
	if w := d.Where(); w != "" {
		s += " WHERE " + w
	}
	return s + ";"
}

// IndexedTables - sxemadagi, `indexes:` eʼlon qilişi mumkin bölgan jadvallar: ulardagi ortiqça indeks öçiriladi.
func IndexedTables(reg *metadata.SchemaRegistry, n IndexNaming) map[string]bool {
	out := map[string]bool{}
	for name := range reg.Catalogs {
		out[n.CatalogTable(name)] = true
	}
	for name, d := range reg.Documents {
		out[n.DocumentTable(name)] = true
		for _, sec := range d.TabularOrder {
			out[n.SectionTable(name, sec)] = true
		}
	}
	return out
}

// IndexNaming — backend'ning jadval, ustun va indeks nomlash qoidalari.
type IndexNaming struct {
	CatalogTable, DocumentTable func(name string) string
	SectionTable                func(doc, section string) string
	Column                      func(field string) string
	Ident                       func(parts ...string) string
}

// DeclaredIndexes — sxemadagi barcha e'lon qilingan indekslar (tartib barqaror).
func DeclaredIndexes(reg *metadata.SchemaRegistry, n IndexNaming) []DeclaredIndex {
	var out []DeclaredIndex
	add := func(object, table string, fields []metadata.FieldDef, defs []metadata.IndexDef) {
		types := map[string]metadata.FieldDef{}
		for _, f := range fields {
			types[f.Name] = f
		}
		for _, def := range defs {
			prefix := IndexPrefixPlain
			if def.Unique {
				prefix = IndexPrefixUnique
			}
			d := DeclaredIndex{Table: table, Object: object, Fields: def.Fields, Unique: def.Unique}
			for _, name := range def.Fields {
				t := types[name].Type
				d.Columns = append(d.Columns, n.Column(name))
				d.NonText = append(d.NonText, t != metadata.TypeString && t != metadata.TypeEnum)
			}
			d.Name = n.Ident(append([]string{strings.TrimSuffix(prefix, "_"), table}, def.Fields...)...)
			out = append(out, d)
		}
	}
	for _, name := range sortedNames(reg.Catalogs) {
		c := reg.Catalogs[name]
		add("Catalog."+name, n.CatalogTable(name), c.Attributes, c.Indexes)
	}
	for _, name := range sortedNames(reg.Documents) {
		d := reg.Documents[name]
		var header []metadata.IndexDef
		sections := map[string][]metadata.IndexDef{}
		for _, ix := range d.Indexes {
			if ix.Section == "" {
				header = append(header, ix)
			} else {
				sections[ix.Section] = append(sections[ix.Section], ix)
			}
		}
		date := metadata.FieldDef{Name: metadata.DocumentDateColumn, Type: metadata.TypeTimestamp}
		add("Document."+name, n.DocumentTable(name), append(slices.Clip(d.HeaderFields), date), header)
		for _, sec := range d.TabularOrder {
			add("Document."+name+"."+sec, n.SectionTable(name, sec), d.TabularSections[sec], sections[sec])
		}
	}
	return out
}

// IndexProblem — noyob indeksni yaratib bo'lmadi: bazada takrorlangan qiymatlar bor. Indekssiz dastur ishlayveradi.
type IndexProblem struct {
	Index   DeclaredIndex
	Samples []string // "qiymat (N ta)"
}

// String — administrator uchun matn.
func (p IndexProblem) String() string {
	return fmt.Sprintf("%s: %s bo'yicha noyoblik yoqilmadi - takrorlangan qiymatlar bor: %s. Avval takrorlarni tuzating, keyin dasturni qayta ishga tushiring",
		p.Index.Object, strings.Join(p.Index.Fields, ", "), strings.Join(p.Samples, "; "))
}

// IndexSyncer — Engine'ning ixtiyoriy imkoniyati: bazadagi e'lon qilingan indekslarni sxemaga moslashtiradi
// (yo'qlarini yaratadi, olib tashlanganlarini o'chiradi). keepExtra - sxema to'liq emas (qatlam yuklanmagan):
// ortiqcha indekslar o'chirilmaydi. Takrorlar tufayli yaratilmagan noyob indekslar qaytariladi.
type IndexSyncer interface {
	SyncIndexes(ctx context.Context, reg *metadata.SchemaRegistry, keepExtra bool) ([]IndexProblem, error)
}

// UniqueError — noyoblik buzildi. Declared - bu sxemadagi `indexes:` noyobligi (UI maydon nomini ko'rsatadi).
type UniqueError struct {
	Table    string
	Columns  []string
	Values   []string
	Declared bool
	Err      error
}

func (e *UniqueError) Error() string {
	if !e.Declared {
		return fmt.Sprintf("%v: %v", ErrDuplicate, e.Err)
	}
	var parts []string
	for i, c := range e.Columns {
		c = strings.Trim(c, `"`)
		if i < len(e.Values) {
			c += " = " + e.Values[i]
		}
		parts = append(parts, c)
	}
	return "qiymat boshqa yozuvda band: " + strings.Join(parts, ", ")
}

// Is — errors.Is(err, ErrDuplicate) ham to'g'ri.
func (e *UniqueError) Is(target error) bool { return target == ErrDuplicate }

func sortedNames[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j-1] > out[j]; j-- {
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}
