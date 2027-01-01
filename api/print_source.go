package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// printSource - çop etiladigan yozuv: qiymatlar foydalanuvçidan yaşirin maydonlarsiz (hidden_fields). Hamma bosma şakl
// turi (maket, HTML, Excel) va Konfiguratordagi «Köriş» yozuvni faqat şu yerdan oladi.
type printSource struct {
	owner    *metadata.PrintOwner
	id       string
	fields   map[string]any
	sections map[string][]map[string]any
	hidden   map[string]bool

	blanks     *document.IncompleteError // yarimta qoralamaning böş joylari
	incomplete bool                      // böş summa "nol söm" emas
}

// number - hujjat raqami ("" - yöq).
func (p *printSource) number() string {
	n, _ := p.fields["number"].(string)
	return n
}

// record - oddiy şakl uçun yozuvning özi (GET javobidagi körinişda): jami va qatorlar bitta öqilgan holatdan.
func (p *printSource) record() map[string]any {
	header := recordJSON(storage.Record{ID: p.id, Fields: p.fields})
	sections := p.sections
	if sections == nil {
		sections = map[string][]map[string]any{}
	}
	return map[string]any{"header": expandChars(header, charFieldNames(p.owner.Fields)), "sections": sections}
}

// sum - jadval qismi ustunining yiğindisi; blank - qatorlar bor, ammo birortasida qiymat yöq.
func (p *printSource) sum(section, field string) (f metadata.FieldDef, total decimal.Decimal, blank bool) {
	for _, x := range p.owner.Sections[section] {
		if x.Name == field {
			f = x
		}
	}
	blank = len(p.sections[section]) > 0
	for _, row := range p.sections[section] {
		if row[field] == nil {
			continue
		}
		if d, err := decimal.NewFromString(fmt.Sprint(row[field])); err == nil {
			total, blank = total.Add(d), false
		}
	}
	return f, total, blank
}

// printOwner - bosma şakl egasi; kind - Konfiguratordagi tur nomi.
func (s *Server) printOwner(kind, name string) (*metadata.PrintOwner, error) {
	switch kind {
	case "document":
		doc, err := s.lookupDocument(name)
		if err != nil {
			return nil, err
		}
		return doc.PrintOwner(), nil
	case "catalog":
		cat, err := s.lookupCatalog(name)
		if err != nil {
			return nil, err
		}
		return cat.PrintOwner(), nil
	}
	return nil, fmt.Errorf("%w: %s turida bosma şakl yöq", storage.ErrNotFound, kind)
}

// rowReadable - qator doirasi (row_access) aynan çiqariladigan maydonlarda: withAuth yozuvni undan oldin öqigan, orada u boşqa
// doiraga ötgan bölişi mumkin.
func rowReadable(r *http.Request, group, name string, fields map[string]any) error {
	if !principalOf(r).scope(group, name, metadata.ActionRead).matches(fields) {
		return errRowClosed
	}
	return nil
}

// printSource - yozuvni öqiydi. Öqiş huquqini çaqiruvçi tekşiradi (withAuth, köriş), qator doirasi - şu yerda ham.
func (s *Server) printSource(r *http.Request, o *metadata.PrintOwner, id string) (*printSource, error) {
	p, err := s.readPrintSource(r, o, id)
	if err != nil {
		return nil, err
	}
	if err := rowReadable(r, o.Group, o.Name, p.fields); err != nil {
		return nil, err
	}
	maskMap(p.fields, p.hidden)
	return p, nil
}

// readPrintSource - yozuvning özi: yaşirin maydonlar hali olib taşlanmagan.
func (s *Server) readPrintSource(r *http.Request, o *metadata.PrintOwner, id string) (*printSource, error) {
	p := &printSource{owner: o, id: id, hidden: s.hiddenFor(r, o.Group, o.Name)}
	if o.Group == metadata.PermCatalogs {
		recs, err := s.Store.Find(r.Context(), storage.Query{
			Table: postgres.CatalogTable(o.Name),
			Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
		})
		if err != nil {
			return nil, fmt.Errorf("%s: o'qishda xato: %w", o.Label, err)
		}
		if len(recs) == 0 {
			return nil, fmt.Errorf("%w: %s, id=%s", storage.ErrNotFound, o.Label, id)
		}
		p.id, p.fields = recs[0].ID, recs[0].Fields
		return p, nil
	}
	doc, err := s.lookupDocument(o.Name)
	if err != nil {
		return nil, err
	}
	var header storage.Record
	var sections map[string][]map[string]any
	err = s.docs.read(r.Context(), id, func() (err error) { // sarlavha va qatorlar bitta holatdan
		header, sections, err = s.fetchOneState(r.Context(), doc, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	p.id, p.fields, p.sections = header.ID, header.Fields, sections
	p.blanks, p.incomplete = draftBlanks(doc, header.Fields, sections), doc.IncompleteDrafts
	return p, nil
}

// printKind - marşrutdagi egasi turi: /catalogs/... yoki /documents/...
func printKind(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/api/v1/catalogs/") {
		return "catalog"
	}
	return "document"
}

// printFormKind - marşrut kutgan şakl turi; what - xato matni uçun.
type printFormKind struct {
	what string
	ok   func(*metadata.PrintFormDef) bool
}

var (
	anyForm    = printFormKind{"bosma shakl", func(*metadata.PrintFormDef) bool { return true }}
	layoutForm = printFormKind{"maketli bosma shakl", func(p *metadata.PrintFormDef) bool { return p.Layout != nil }}
	htmlForm   = printFormKind{"HTML bosma şakl", func(p *metadata.PrintFormDef) bool { return p.HTML != nil }}
	excelForm  = printFormKind{"Excel blankli bosma shakl", func(p *metadata.PrintFormDef) bool { return p.TemplateData != nil }}
)

func findPrintForm(o *metadata.PrintOwner, name string, k printFormKind) (*metadata.PrintFormDef, error) {
	if pf := o.Form(name); pf != nil && k.ok(pf) {
		return pf, nil
	}
	return nil, fmt.Errorf("%w: %s: %s %q yo'q", storage.ErrNotFound, o.Label, k.what, name)
}

// printForm - marşrutdagi obyekt va sörovdagi şakl.
func (s *Server) printForm(r *http.Request, name string, k printFormKind) (*metadata.PrintOwner, *metadata.PrintFormDef, error) {
	o, err := s.printOwner(printKind(r), r.PathValue("name"))
	if err != nil {
		return nil, nil, err
	}
	pf, err := findPrintForm(o, name, k)
	return o, pf, err
}
