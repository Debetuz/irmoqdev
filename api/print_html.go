package api

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Muallif HTML shabloni (2026-12-07, 4b; metadata/htmltemplate.go):
//
//	GET /api/v1/documents/{name}/{id}/print.html?form=&lang=         -> bosma şakl (html:)
//	GET /api/v1/documents/{name}/{id}/form-html/{block}?lang=        -> forma bloki (form.html:)
//	GET /api/v1/catalogs/{name}/{id}/form-html/{block}?lang=
//
// Javob - to'liq HTML hujjat, qat'iy CSP bilan (skript, tarmoq so'rovi, forma yuborişi yo'q; faqat ichki uslub va
// data: rasmlar). Shablon html/template - qiymatlar avtomatik ekranlanadi. UI uni sandbox iframe ichida ko'rsatadi.

// htmlMetaCSP - hujjat ichidagi nusxa (srcdoc iframe'da sarlavha yo'q); frame-ancestors meta'da ishlamaydi.
const htmlMetaCSP = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; base-uri 'none'; form-action 'none'"

const htmlCSP = htmlMetaCSP + "; frame-ancestors 'self'"

// maxHTMLOutput - bitta shablon natijasi chegarasi.
const maxHTMLOutput = 8 << 20

type htmlData struct {
	Title    string
	Header   map[string]string
	Sections map[string][]map[string]string
}

func (s *Server) printLang(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); l != "" {
		return l
	}
	return s.DefaultLang
}

// maskDocumentHidden - yashirin maydonlarni (hidden_fields) olib tashlaydi.
func (s *Server) maskDocumentHidden(r *http.Request, doc *metadata.DocumentDef, header storage.Record, sections map[string][]map[string]any) {
	hidden := s.hiddenFor(r, metadata.PermDocuments, doc.Name)
	for k := range header.Fields {
		if hidden[k] {
			delete(header.Fields, k)
		}
	}
	for sec, rows := range sections {
		for _, row := range rows {
			for k := range row {
				if hidden[sec+"."+k] {
					delete(row, k)
				}
			}
		}
	}
}

// fieldText - qiymat bosma ko'rinişida: son til namunasida, havola nomi bilan, sana kun.oy.yil.
func (s *Server) fieldTextFunc(r *http.Request, lang string) func(f metadata.FieldDef, v any) string {
	labels := map[string]map[string]string{}
	return func(f metadata.FieldDef, v any) string {
		if v == nil {
			return ""
		}
		if f.Type == metadata.TypeDecimal || f.Type == metadata.TypeInt64 {
			return printNumber(f, v, lang)
		}
		return s.printText(r.Context(), f, v, lang, labels)
	}
}

// docPrintValues - hujjatning barcha sarlavha maydonlari va tabel qismlari matn ko'rinişida (+ number, date,
// so'ralgan qo'şimcha qiymatlar; qatorlarda n). Yashirin maydon - bo'sh matn (kalit bor).
func (s *Server) docPrintValues(r *http.Request, doc *metadata.DocumentDef, header storage.Record, sections map[string][]map[string]any, lang string, extras []string) (map[string]string, map[string][]map[string]string) {
	text := s.fieldTextFunc(r, lang)
	number, _ := header.Fields["number"].(string)
	hp := map[string]string{"number": number, "date": ""}
	if t, ok := header.Fields[metadata.DocumentDateColumn].(time.Time); ok {
		hp["date"] = t.UTC().Format("02.01.2006")
	}
	for _, f := range doc.HeaderFields {
		hp[f.Name] = text(f, header.Fields[f.Name])
	}
	if len(extras) > 0 {
		for k, v := range s.printExtras(r, doc, header.Fields, sections, lang, extras) {
			hp[k] = v
		}
		for _, k := range extras {
			if _, ok := hp[k]; !ok {
				hp[k] = "" // yashirin yoki bo'sh qiymat - shablon xato bermasin
			}
		}
	}
	sp := make(map[string][]map[string]string, len(doc.TabularSections))
	for name, cols := range doc.TabularSections {
		rows := make([]map[string]string, 0, len(sections[name]))
		for i, row := range sections[name] {
			m := make(map[string]string, len(cols)+1)
			for _, f := range cols {
				m[f.Name] = text(f, row[f.Name])
			}
			m["n"] = strconv.Itoa(i + 1)
			rows = append(rows, m)
		}
		sp[name] = rows
	}
	return hp, sp
}

// limitedBuffer - chegaradan oşsa yozişni to'xtatadi.
type limitedBuffer struct {
	bytes.Buffer
	max int
}

var errHTMLTooLarge = errors.New("HTML natija juda katta")

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.max {
		return 0, errHTMLTooLarge
	}
	return b.Buffer.Write(p)
}

func renderHTMLTemplate(w http.ResponseWriter, t *metadata.HTMLTemplate, title, lang string, data htmlData) {
	buf := &limitedBuffer{max: maxHTMLOutput}
	if err := t.T.Execute(buf, data); err != nil {
		writeError(w, fmt.Errorf("HTML shablon: %w", err))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", htmlCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	var out bytes.Buffer
	out.WriteString("<!DOCTYPE html>\n<html lang=\"" + html.EscapeString(lang) + "\"><head><meta charset=\"utf-8\">")
	out.WriteString("<meta http-equiv=\"Content-Security-Policy\" content=\"" + html.EscapeString(htmlMetaCSP) + "\">")
	out.WriteString("<title>" + html.EscapeString(title) + "</title>")
	out.WriteString("<style>body{font-family:'Segoe UI',Arial,sans-serif;font-size:13px;color:#111;margin:12px}table{border-collapse:collapse}@media print{body{margin:0}}</style>")
	out.WriteString("</head><body>")
	out.Write(buf.Bytes())
	out.WriteString("</body></html>\n")
	_, _ = w.Write(out.Bytes())
}

func (s *Server) handlePrintHTML(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	form := r.URL.Query().Get("form")
	var pf *metadata.PrintFormDef
	for i := range doc.PrintForms {
		if doc.PrintForms[i].Name == form && doc.PrintForms[i].HTML != nil {
			pf = &doc.PrintForms[i]
		}
	}
	if pf == nil {
		writeError(w, fmt.Errorf("%w: Document.%s: HTML bosma şakl %q yo'q", storage.ErrNotFound, doc.Name, form))
		return
	}
	header, sections, err := s.fetchDocument(r.Context(), doc, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.maskDocumentHidden(r, doc, header, sections)
	lang := s.printLang(r)
	hp, sp := s.docPrintValues(r, doc, header, sections, lang, pf.HTML.Extras)
	title := pf.Title
	if tr, ok := pf.Translations[lang]; ok && tr.Title != "" {
		title = tr.Title
	}
	if title == "" {
		title = pf.Name
	}
	renderHTMLTemplate(w, pf.HTML, title, lang, htmlData{Title: title, Header: hp, Sections: sp})
}

func (s *Server) handleDocumentFormHTML(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	b := doc.Form.FormHTMLBlock(r.PathValue("block"))
	if b == nil || b.HTML == nil {
		writeError(w, fmt.Errorf("%w: Document.%s: forma bloki %q yo'q", storage.ErrNotFound, doc.Name, r.PathValue("block")))
		return
	}
	header, sections, err := s.fetchDocument(r.Context(), doc, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.maskDocumentHidden(r, doc, header, sections)
	lang := s.printLang(r)
	hp, sp := s.docPrintValues(r, doc, header, sections, lang, b.HTML.Extras)
	renderHTMLTemplate(w, b.HTML, b.Title, lang, htmlData{Title: b.Title, Header: hp, Sections: sp})
}

func (s *Server) handleCatalogFormHTML(w http.ResponseWriter, r *http.Request) {
	cat, err := s.lookupCatalog(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	b := cat.Form.FormHTMLBlock(r.PathValue("block"))
	if b == nil || b.HTML == nil {
		writeError(w, fmt.Errorf("%w: Catalog.%s: forma bloki %q yo'q", storage.ErrNotFound, cat.Name, r.PathValue("block")))
		return
	}
	id := r.PathValue("id")
	recs, err := s.Store.Find(r.Context(), storage.Query{
		Table: postgres.CatalogTable(cat.Name),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil {
		writeError(w, fmt.Errorf("catalog %q: o'qishda xato: %w", cat.Name, err))
		return
	}
	if len(recs) == 0 {
		writeError(w, fmt.Errorf("%w: catalog %q, id=%s", storage.ErrNotFound, cat.Name, id))
		return
	}
	hidden := s.hiddenFor(r, metadata.PermCatalogs, cat.Name)
	lang := s.printLang(r)
	text := s.fieldTextFunc(r, lang)
	hp := make(map[string]string, len(cat.Attributes))
	for _, f := range cat.Attributes {
		if hidden[f.Name] {
			hp[f.Name] = ""
			continue
		}
		hp[f.Name] = text(f, recs[0].Fields[f.Name])
	}
	renderHTMLTemplate(w, b.HTML, b.Title, lang, htmlData{Title: b.Title, Header: hp, Sections: map[string][]map[string]string{}})
}
