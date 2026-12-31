package api

import (
	"fmt"
	"net/http"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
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
	p := &printSource{owner: o, id: id, hidden: s.hiddenFor(r, o.Group, o.Name)}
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
	if err := rowReadable(r, o.Group, o.Name, header.Fields); err != nil {
		return nil, err
	}
	p.id, p.fields, p.sections = header.ID, header.Fields, sections
	p.blanks, p.incomplete = draftBlanks(doc, header.Fields, sections), doc.IncompleteDrafts
	maskMap(p.fields, p.hidden)
	return p, nil
}

// printForm - marşrutdagi hujjat va sörovdagi şakl; ok - şakl turi mosmi (maket, HTML, blank).
func (s *Server) printForm(r *http.Request, name, what string, ok func(*metadata.PrintFormDef) bool) (*metadata.PrintOwner, *metadata.PrintFormDef, error) {
	o, err := s.printOwner("document", r.PathValue("name"))
	if err != nil {
		return nil, nil, err
	}
	pf := o.Form(name)
	if pf == nil || !ok(pf) {
		return nil, nil, fmt.Errorf("%w: %s: %s %q yo'q", storage.ErrNotFound, o.Label, what, name)
	}
	return o, pf, nil
}
