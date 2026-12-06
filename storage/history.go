package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// O'zgarishlar tarixi - to'liq versiyalar (2026-12-07, 1C BSP "Версионирование объектов"). `history: true`
// e'lon qilingan ma'lumotnoma yoki hujjatga tranzaksiya ichida yozilsa (sarlavha qatori, tabel qismi qatori,
// o'tkazish belgisi, holat ...), Commit'dan OLDIN shu tranzaksiyada obyektning to'liq holati o'qiladi va
// oxirgi versiyadan farq qilsa `sys_object_versions`ga yangi versiya yoziladi. Shunday qilib har qanday
// yozish yo'li (forma, REST, ishlov, HTTP servis, import, 1C sinxronlash, o'tkazish) qamrab olinadi va tarix
// o'zgarish bilan BIRGA saqlanadi yoki birga bekor bo'ladi. Jadval faqat qo'shiladi (`sys_` prefiksi -
// storage API orqali Update/DeleteWhere taqiqlangan).

// VersionsTable — versiyalar jadvali (sxema DDL'iga kirmaydi; history yoqilgan bo'lsa yaratiladi).
const VersionsTable = "sys_object_versions"

// HistorySection — versiyalanadigan hujjatning tabel qismi.
type HistorySection struct {
	Name  string
	Table string
	// JSONFields — ПВХ (kanonik JSON) ustunlari: backend matnini qayta kanonik shaklga keltirish uchun.
	JSONFields map[string]bool
}

// HistorySpec — versiyalanadigan obyekt turi.
type HistorySpec struct {
	Kind       string // catalog | document
	Object     string
	Table      string // sarlavha (element) jadvali
	Sections   []HistorySection
	JSONFields map[string]bool
	// Versioned — `history: true` (versiya yoziladi); Exchange — almashuv rejasi tarkibida (o'zgarishlar
	// jurnaliga `irmoq_changes` yoziladi, qarang changes.go). Ikkalasi ham bo'lishi mumkin.
	Versioned bool
	Exchange  bool
}

// ObjectVersion — bitta versiya. Data - obyektning to'liq holati (VersionData shakli).
type ObjectVersion struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Object   string          `json:"object"`
	ObjectID string          `json:"object_id"`
	Version  int64           `json:"version"`
	At       time.Time       `json:"at"`
	User     string          `json:"user"`
	Data     json.RawMessage `json:"data"`
}

// VersionReader — bitta obyekt versiyalari, eskisi birinchi.
type VersionReader interface {
	ListVersions(ctx context.Context, kind, object, objectID string) ([]ObjectVersion, error)
}

// VersionsTransfer — barcha versiyalarni o'qish va o'zgarishsiz qo'shish (SQLite -> PostgreSQL ko'chirish).
type VersionsTransfer interface {
	AllVersions(ctx context.Context) ([]ObjectVersion, error)
	AppendVersion(ctx context.Context, v ObjectVersion) error
}

// HistorySpecs — sxemadagi `history: true` ma'lumotnoma va hujjatlar (jadval nomlari backend funksiyalari bilan).
func HistorySpecs(reg *metadata.SchemaRegistry, catalogTable, documentTable func(string) string, sectionTable func(doc, sec string) string) []HistorySpec {
	var out []HistorySpec
	jsonOf := func(fields []metadata.FieldDef) map[string]bool {
		m := map[string]bool{}
		for _, f := range fields {
			if _, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
				m[f.Name] = true
			}
		}
		return m
	}
	ex := reg.ExchangeObjects()
	names := make([]string, 0, len(reg.Catalogs))
	for n := range reg.Catalogs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if c := reg.Catalogs[n]; c.History || ex["catalog"][c.Name] {
			out = append(out, HistorySpec{Kind: "catalog", Object: c.Name, Table: catalogTable(c.Name), JSONFields: jsonOf(c.Attributes),
				Versioned: c.History, Exchange: ex["catalog"][c.Name]})
		}
	}
	names = names[:0]
	for n := range reg.Documents {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		d := reg.Documents[n]
		if !d.History && !ex["document"][d.Name] {
			continue
		}
		sp := HistorySpec{Kind: "document", Object: d.Name, Table: documentTable(d.Name), JSONFields: jsonOf(d.HeaderFields),
			Versioned: d.History, Exchange: ex["document"][d.Name]}
		for _, sec := range d.TabularOrder {
			sp.Sections = append(sp.Sections, HistorySection{Name: sec, Table: sectionTable(d.Name, sec), JSONFields: jsonOf(d.TabularSections[sec])})
		}
		out = append(out, sp)
	}
	return out
}

// HistoryIndex — jadval nomi bo'yicha qidiruv (backend ConfigureTotals'da quradi).
type HistoryIndex struct {
	byTable   map[string]*HistorySpec // sarlavha jadvali -> spec
	bySection map[string]*HistorySpec // tabel qismi jadvali -> egasi
	versioned bool                    // kamida bitta obyekt versiyalanadi
	exchange  bool                    // kamida bitta obyekt almashuv rejasida
}

// Versioned — versiyalar jadvali kerakmi.
func (ix *HistoryIndex) Versioned() bool { return ix != nil && ix.versioned }

// Exchange — o'zgarishlar jurnali kerakmi.
func (ix *HistoryIndex) Exchange() bool { return ix != nil && ix.exchange }

// NewHistoryIndex — specs bo'sh bo'lsa nil (history hech qayerda yoqilmagan).
func NewHistoryIndex(specs []HistorySpec) *HistoryIndex {
	if len(specs) == 0 {
		return nil
	}
	ix := &HistoryIndex{byTable: map[string]*HistorySpec{}, bySection: map[string]*HistorySpec{}}
	for i := range specs {
		sp := &specs[i]
		ix.versioned = ix.versioned || sp.Versioned
		ix.exchange = ix.exchange || sp.Exchange
		ix.byTable[sp.Table] = sp
		for _, s := range sp.Sections {
			ix.bySection[s.Table] = sp
		}
	}
	return ix
}

// Header — jadval versiyalanadigan obyektning sarlavha jadvalimi.
func (ix *HistoryIndex) Header(table string) bool {
	return ix != nil && ix.byTable[table] != nil
}

// Touches — jadval (sarlavha yoki tabel qismi) versiyalanadigan obyektga tegishlimi.
func (ix *HistoryIndex) Touches(table string) bool {
	return ix != nil && (ix.byTable[table] != nil || ix.bySection[table] != nil)
}

// HistoryDirty — tranzaksiya ichida o'zgargan obyektlar (sarlavha jadvali -> id'lar).
type HistoryDirty struct {
	ix *HistoryIndex
	m  map[string]map[string]bool
}

// NewHistoryDirty — ix nil bo'lsa nil qaytaradi (barcha metodlar nil'da ham xavfsiz).
func NewHistoryDirty(ix *HistoryIndex) *HistoryDirty {
	if ix == nil {
		return nil
	}
	return &HistoryDirty{ix: ix, m: map[string]map[string]bool{}}
}

func (d *HistoryDirty) mark(table, id string) {
	if id == "" {
		return
	}
	if d.m[table] == nil {
		d.m[table] = map[string]bool{}
	}
	d.m[table][id] = true
}

// OnInsert — yangi qatorlar: sarlavha - o'z id'si, tabel qismi - doc_id.
func (d *HistoryDirty) OnInsert(table string, recs []Record) {
	if d == nil {
		return
	}
	if sp := d.ix.byTable[table]; sp != nil {
		for _, r := range recs {
			d.mark(table, r.ID)
		}
		return
	}
	if sp := d.ix.bySection[table]; sp != nil {
		for _, r := range recs {
			if id, ok := r.Fields["doc_id"].(string); ok {
				d.mark(sp.Table, id)
			}
		}
	}
}

// OnUpdate — sarlavha qatori o'zgardi.
func (d *HistoryDirty) OnUpdate(table, id string) {
	if d == nil || d.ix.byTable[table] == nil {
		return
	}
	d.mark(table, id)
}

// OnDelete — tabel qismi qatorlari doc_id bo'yicha o'chirildi (hujjatni tahrirlash). Sarlavhaning o'zi
// o'chirilsa (savatdan butunlay o'chirish) versiya yozilmaydi - Commit'da qator topilmaydi.
func (d *HistoryDirty) OnDelete(table string, where []Condition) {
	if d == nil {
		return
	}
	sp := d.ix.bySection[table]
	if sp == nil {
		return
	}
	for _, c := range where {
		if c.Column == "doc_id" && c.Op == OpEq {
			if id, ok := c.Value.(string); ok {
				d.mark(sp.Table, id)
			}
		}
	}
}

// Each — o'zgargan obyektlar (jadval va id bo'yicha tartiblangan - deterministik).
func (d *HistoryDirty) Each(fn func(sp *HistorySpec, id string) error) error {
	if d == nil {
		return nil
	}
	tables := make([]string, 0, len(d.m))
	for t := range d.m {
		tables = append(tables, t)
	}
	sort.Strings(tables)
	for _, t := range tables {
		ids := make([]string, 0, len(d.m[t]))
		for id := range d.m[t] {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			if err := fn(d.ix.byTable[t], id); err != nil {
				return err
			}
		}
	}
	return nil
}

// versionSkip — versiyaga kirmaydigan texnik ustunlar (har yozuvda o'zgaradi, mazmun emas).
var versionSkip = map[string]bool{"version": true, "updated_at": true}

// VersionData — obyektning kanonik holati: {"fields": {...}, "sections": {"qism": [{...}, ...]}}.
// Kalitlar alifbo tartibida, vaqt - RFC3339Nano UTC, ПВХ ustunlari kanonik JSON. Ikki holat bir xil bo'lsa
// matn ham bir xil - yangi versiya faqat haqiqiy o'zgarishda yoziladi.
func VersionData(sp *HistorySpec, header Record, sections map[string][]Record) ([]byte, error) {
	fields, err := versionFields(header.Fields, sp.JSONFields, nil)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"fields": fields}
	if len(sp.Sections) > 0 {
		secs := map[string]any{}
		for _, s := range sp.Sections {
			rows := make([]map[string]any, 0, len(sections[s.Name]))
			for _, r := range sections[s.Name] {
				f, err := versionFields(r.Fields, s.JSONFields, map[string]bool{"doc_id": true})
				if err != nil {
					return nil, err
				}
				rows = append(rows, f)
			}
			secs[s.Name] = rows
		}
		out["sections"] = secs
	}
	return json.Marshal(out)
}

func versionFields(src map[string]any, jsonFields, skip map[string]bool) (map[string]any, error) {
	out := make(map[string]any, len(src))
	for k, v := range src {
		if versionSkip[k] || skip[k] {
			continue
		}
		switch x := v.(type) {
		case time.Time:
			out[k] = x.UTC().Format(time.RFC3339Nano)
		case []byte:
			out[k] = string(x)
		case string:
			if jsonFields[k] && x != "" {
				var j any
				if err := json.Unmarshal([]byte(x), &j); err != nil {
					return nil, fmt.Errorf("storage: versiya: %s: JSON emas: %w", k, err)
				}
				out[k] = j
				continue
			}
			out[k] = x
		default:
			out[k] = v
		}
	}
	return out, nil
}
