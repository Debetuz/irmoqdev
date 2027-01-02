package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Yozishdan oldingi tekshiruv (`before_write`) va o'tkazishdan oldingi savol (`post_question`), B67 - qarang
// businesslogic/hooks.go. `before_write` foydalanuvchi va integratsiyaning HAR yozuvida ishlaydi (UI, REST, Excel
// importi); sxema skriptlari (ishlov, HTTP servis) o'z yozuvlarini o'zi tekshiradi - u yerda chaqirilmaydi.
// `before_delete` va `before_unpost` ham faqat foydalanuvçi (UI, REST, sörov tilidagi DELETE) amalida: ötkazilgan hujjat
// tahriri, qayta ötkaziş, almaşuv, 1C sinxronlaşi va belgilanganlarni bazadan öçiriş ularni çaqirmaydi.

// errConfirmRequired — `post_question` savol berdi, foydalanuvchi javobi kerak (409 confirm_required).
type confirmError struct{ Question string }

func (e *confirmError) Error() string { return "tasdiq kerak: " + e.Question }

var errConfirmRequired = errors.New("confirm_required")

func (e *confirmError) Is(target error) bool { return target == errConfirmRequired }

// hookCall — bitta `before_write` chaqiruvi.
type hookCall struct {
	name        string // "Catalog.X" / "Document.X"
	script      string
	fields      []metadata.FieldDef
	object      map[string]any // yoziladigan yakuniy holat (tahrirda: bazadagi + yangi)
	sectionDefs map[string][]metadata.FieldDef
	sections    map[string][]map[string]any
	isNew       bool
	id          string
	confirmed   bool                   // post_question: foydalanuvçi rozi bölgan
	debug       businesslogic.Debugger // veb-otladchik (debugtarget.go)
}

type hookRunner func(*metadata.SchemaRegistry, string, businesslogic.HookContext) (*businesslogic.HookResult, error)

func (s *Server) runHook(r *http.Request, run hookRunner, c hookCall) (*businesslogic.HookResult, error) {
	consts, err := s.scriptConstants(r)
	if err != nil {
		return nil, err
	}
	hc := businesslogic.HookContext{
		Name: c.name, Fields: c.fields, Object: c.object, SectionDefs: c.sectionDefs, Sections: c.sections,
		IsNew: c.isNew, ID: c.id, User: principalName(r), Confirmed: c.confirmed, Constants: consts,
		Query: s.scriptQuery(r.Context()), QueryPrivileged: s.scriptQueryPrivileged(r.Context()),
	}
	hc.Ctx = context.WithoutCancel(r.Context()) // faqat xabar tili uçun: mijoz uzilsa ham skript oxirigaça yuradi
	if c.debug != nil {
		hc.Ctx, hc.Debug = r.Context(), c.debug
	}
	return run(s.reg(), c.script, hc)
}

// beforeWrite — skriptni bajaradi; `set` bilan berilgan qiymatlar API tekshiruvidan o'tkazilib qaytariladi
// (chaqiruvchi ularni yoziladigan maydonlarga qo'shadi). Skript yo'q bo'lsa nil, nil.
func (s *Server) beforeWrite(r *http.Request, c hookCall) (map[string]any, error) {
	if c.script == "" {
		return nil, nil
	}
	set, msgs, err := s.runBeforeWrite(r, c)
	addUserMessages(r.Context(), msgs)
	return set, err
}

func (s *Server) runBeforeWrite(r *http.Request, c hookCall) (set map[string]any, msgs []string, err error) {
	res, err := s.runHook(r, businesslogic.RunBeforeWrite, c)
	if err != nil {
		return nil, nil, err
	}
	if len(res.Set) > 0 {
		if set, err = coerceFields(fieldMap(c.fields), res.Set); err != nil {
			return nil, res.Messages, fmt.Errorf("%s: before_write set(): %w", c.name, err)
		}
	}
	return set, res.Messages, nil
}

// existingRecord — tahrirdan oldingi yozuv maydonlari (before_write `object` uchun).
func (s *Server) existingRecord(ctx context.Context, table, id string) (map[string]any, error) {
	recs, err := s.Store.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("%w: %s %s", storage.ErrNotFound, table, id)
	}
	return recs[0].Fields, nil
}

func mergeFields(base, patch map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(patch))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range patch {
		out[k] = v
	}
	return out
}

// errRowForbidden - skript `set` bilan yozuvni foydalanuvçi doirasidan (row_access) çiqarib yubormoqda.
var errRowForbidden = fmt.Errorf("%w: yozuv siz işlay oladigan qatorlar doirasidan çiqib ketadi", errForbidden)

// applySet - skript bergan qiymatlarni yoziladigan maydonlarga (patch) qöşadi. Çaqiruvçi qator doirasini skriptdan OLDIN
// tekşiradi, skript esa uni özgartirişi mumkin - şuning uçun yakuniy holat (object + set) yana tekşiriladi.
func (s *Server) applySet(r *http.Request, group, name string, object, patch, set map[string]any) error {
	if len(set) == 0 {
		return nil
	}
	if !s.rowWriteOK(r, group, name, object, set) {
		return errRowForbidden
	}
	for k, v := range set {
		patch[k] = v
	}
	return nil
}

// catalogBeforeWrite — ma'lumotnoma yozuvidan oldin; fields'ga `set` qiymatlari qo'shiladi.
func (s *Server) catalogBeforeWrite(r *http.Request, cat *metadata.CatalogDef, id string, isNew bool, fields map[string]any) error {
	if cat.BeforeWrite == "" {
		return nil
	}
	c, err := s.catalogWrite(r.Context(), cat, id, isNew, fields)
	if err != nil {
		return err
	}
	set, err := s.beforeWrite(r, c)
	if err != nil {
		return err
	}
	if err := s.applySet(r, metadata.PermCatalogs, cat.Name, c.object, fields, set); err != nil {
		return err
	}
	if _, ok := set[metadata.HierarchyParent]; ok { // skript qöygan guruh ham foydalanuvçi tanlagani kabi tekşiriladi
		return s.checkHierarchyParent(r, cat, id, fields)
	}
	return nil
}

func (s *Server) catalogWrite(ctx context.Context, cat *metadata.CatalogDef, id string, isNew bool, fields map[string]any) (hookCall, error) {
	c := hookCall{name: "Catalog." + cat.Name, script: cat.BeforeWrite, fields: cat.Attributes, object: fields, isNew: isNew, id: id}
	if !isNew {
		old, err := s.existingRecord(ctx, postgres.CatalogTable(cat.Name), id)
		if err != nil {
			return c, err
		}
		c.object = mergeFields(old, fields)
	}
	return c, nil
}

// documentBeforeWrite — hujjat yozuvidan oldin (sarlavha va tabel qismlari - yoziladigan yakuniy holat).
func (s *Server) documentBeforeWrite(r *http.Request, doc *metadata.DocumentDef, id string, isNew bool, header map[string]any, sections map[string][]map[string]any) error {
	if doc.BeforeWrite == "" {
		return nil
	}
	c, err := s.documentWrite(r.Context(), doc, id, isNew, header, sections)
	if err != nil {
		return err
	}
	set, err := s.beforeWrite(r, c)
	if err != nil {
		return err
	}
	return s.applySet(r, metadata.PermDocuments, doc.Name, c.object, header, set)
}

func (s *Server) documentWrite(ctx context.Context, doc *metadata.DocumentDef, id string, isNew bool, header map[string]any, sections map[string][]map[string]any) (hookCall, error) {
	c := hookCall{name: "Document." + doc.Name, script: doc.BeforeWrite, fields: doc.HeaderFields, object: header,
		sectionDefs: doc.TabularSections, sections: sections, isNew: isNew, id: id}
	if !isNew {
		oldHeader, oldSecs, err := s.fetchDocument(ctx, doc, id)
		if err != nil {
			return c, err
		}
		c.object = mergeFields(oldHeader.Fields, header)
		c.sections = maps.Clone(oldSecs)
		maps.Copy(c.sections, sections)
	}
	return c, nil
}

// postQuestion — `post_question`: savol bo'lsa *confirmError.
func (s *Server) postQuestion(r *http.Request, doc *metadata.DocumentDef, id string, confirmed bool, header map[string]any, sections map[string][]map[string]any) error {
	if doc.PostQuestion == "" {
		return nil
	}
	c := questionCall(doc, id, header, sections)
	c.confirmed = confirmed
	res, err := s.runHook(r, businesslogic.RunPostQuestion, c)
	if err != nil {
		return err
	}
	if res.Question != "" {
		return &confirmError{Question: res.Question}
	}
	return nil
}

func questionCall(doc *metadata.DocumentDef, id string, header map[string]any, sections map[string][]map[string]any) hookCall {
	return hookCall{name: "Document." + doc.Name, script: doc.PostQuestion, fields: doc.HeaderFields, object: header,
		sectionDefs: doc.TabularSections, sections: sections, id: id}
}

// before - `before_delete` yoki `before_unpost` skripti: reject() amalni töxtatadi. Xabarlarni çaqiruvçi amal bajarilgaç
// körsatadi (addUserMessages).
func (s *Server) before(r *http.Request, c hookCall) ([]string, error) {
	if c.script == "" {
		return nil, nil
	}
	res, err := s.runHook(r, businesslogic.RunBefore, c)
	if err != nil {
		return nil, err
	}
	return res.Messages, nil
}

// catalogBeforeDelete - fields: belgilanadigan elementning bazadagi holati.
func (s *Server) catalogBeforeDelete(r *http.Request, cat *metadata.CatalogDef, id string, fields map[string]any) ([]string, error) {
	return s.before(r, catalogDelete(cat, id, fields))
}

func catalogDelete(cat *metadata.CatalogDef, id string, fields map[string]any) hookCall {
	return hookCall{name: "Catalog." + cat.Name, script: cat.BeforeDelete, fields: cat.Attributes, object: fields, id: id}
}

// documentBefore - script: hujjatning BeforeDelete yoki BeforeUnpost skripti; header - amal öqigan qator.
func (s *Server) documentBefore(r *http.Request, doc *metadata.DocumentDef, script, id string, header map[string]any) ([]string, error) {
	if script == "" {
		return nil, nil
	}
	secs, err := s.fetchSections(r.Context(), doc, id) // orada saqlansa amalning özi versiyada töxtaydi
	if err != nil {
		return nil, err
	}
	return s.before(r, storedDocCall(doc, script, id, header, secs))
}

func storedDocCall(doc *metadata.DocumentDef, script, id string, header map[string]any, sections map[string][]map[string]any) hookCall {
	return hookCall{name: "Document." + doc.Name, script: script, fields: storedDocFields(doc), object: header,
		sectionDefs: doc.TabularSections, sections: sections, id: id}
}

// withBefore - foydalanuvçi hujjatni bekor qilmoqda yoki belgilamoqda. Qaytgan funksiya amal bajarilgaç çaqiriladi.
func (s *Server) withBefore(ctx context.Context, r *http.Request, doc *metadata.DocumentDef, id string) (context.Context, func()) {
	var msgs []string
	run := func(script string) func(map[string]any) error {
		return func(fields map[string]any) error {
			m, err := s.documentBefore(r, doc, script, id, fields)
			msgs = append(msgs, m...)
			return err
		}
	}
	ctx = document.WithBefore(ctx, document.Before{Unpost: run(doc.BeforeUnpost), Delete: run(doc.BeforeDelete)})
	return ctx, func() { addUserMessages(ctx, msgs) }
}

// storedDocFields - bazadagi hujjat: sarlavha maydonlari va foydali tizim ustunlari (schemacheck.FieldsAt bilan bir xil).
func storedDocFields(doc *metadata.DocumentDef) []metadata.FieldDef {
	out := append(slices.Clone(doc.HeaderFields), metadata.FieldDef{Name: metadata.DocumentDateColumn, Type: metadata.TypeTimestamp},
		metadata.FieldDef{Name: "posted", Type: metadata.TypeBool})
	if doc.Numbering != nil {
		out = append(out, metadata.FieldDef{Name: "number", Type: metadata.TypeString})
	}
	if len(doc.States) > 0 {
		out = append(out, metadata.FieldDef{Name: "state", Type: metadata.TypeString})
	}
	return out
}

// hookMessage — import qatori xatosi: reject() bo'lsa skript muallifining matni (ctx - til).
func hookMessage(ctx context.Context, err error) string {
	var re *businesslogic.RejectError
	if errors.As(err, &re) {
		return re.In(ctx)
	}
	return err.Error()
}
