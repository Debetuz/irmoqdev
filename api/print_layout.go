package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/printdoc"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Bosma shakl maketi (2026-12-07, B76; metadata/printlayout.go, internal/printdoc):
//
//	GET /api/v1/documents/{name}/{id}/print-sheet?form=&lang=  -> varaq (JSON; brauzer HTML jadval qilib chizadi)
//	GET /api/v1/documents/{name}/{id}/print.pdf?form=&lang=    -> PDF (server, o'rnatilgan shrift)
//
// Skriptsiz maketda qiymatlar shu yerda matnga aylanadi: havola - nomi, sana - kun.oy.yil, son - til namunasida
// (1 234,50). Yashirin maydonlar - bo'sh. Skript bo'lsa - parametrlarni skript beradi (fmt_num bilan).

func (s *Server) printLayoutForm(r *http.Request) (*metadata.DocumentDef, *metadata.PrintFormDef, error) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		return nil, nil, err
	}
	form := r.URL.Query().Get("form")
	for i := range doc.PrintForms {
		if doc.PrintForms[i].Name == form && doc.PrintForms[i].Layout != nil {
			return doc, &doc.PrintForms[i], nil
		}
	}
	return nil, nil, fmt.Errorf("%w: Document.%s: maketli bosma shakl %q yo'q", storage.ErrNotFound, doc.Name, form)
}

// printNumber — son til namunasida: minglar bo'sh joy, kasr vergul (en - nuqta), maydon shkalasi bilan.
func printNumber(f metadata.FieldDef, v any, lang string) string {
	d, err := decimal.NewFromString(fmt.Sprint(v))
	if err != nil || v == nil {
		return fmt.Sprint(v)
	}
	text := d.String()
	if f.Type == metadata.TypeDecimal {
		text = d.StringFixed(int32(f.Scale))
	}
	neg := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	intPart, frac, _ := strings.Cut(text, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(c)
	}
	out := b.String()
	if frac != "" {
		sep := ","
		if lang == "en" {
			sep = "."
		}
		out += sep + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

func (s *Server) printSheet(r *http.Request) (*metadata.DocumentDef, *printdoc.Sheet, string, error) {
	doc, pf, err := s.printLayoutForm(r)
	if err != nil {
		return nil, nil, "", err
	}
	id := r.PathValue("id")
	header, sections, err := s.fetchDocument(r.Context(), doc, id)
	if err != nil {
		return nil, nil, "", err
	}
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
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = s.DefaultLang
	}
	number, _ := header.Fields["number"].(string)
	l := pf.Layout
	var puts []printdoc.Put
	if l.Script != "" {
		consts, err := s.scriptConstants(r)
		if err != nil {
			return nil, nil, "", err
		}
		h := make(map[string]any, len(header.Fields)+1)
		for k, v := range header.Fields {
			h[k] = v
		}
		h["id"] = header.ID
		res, err := businesslogic.RunPrint(s.reg(), businesslogic.PrintContext{Layout: l, DocumentID: header.ID, Header: h, Sections: sections,
			Query: s.scriptQuery(r.Context()), Constants: consts})
		if err != nil {
			return nil, nil, "", err
		}
		for _, p := range res {
			puts = append(puts, printdoc.Put{Area: p.Area, Params: p.Params, NewPage: p.NewPage})
		}
	} else {
		labels := map[string]map[string]string{}
		text := func(f metadata.FieldDef, v any) string {
			if v == nil {
				return ""
			}
			if f.Type == metadata.TypeDecimal || f.Type == metadata.TypeInt64 {
				return printNumber(f, v, lang)
			}
			return s.printText(r.Context(), f, v, lang, labels)
		}
		hp := map[string]string{"number": number}
		if t, ok := header.Fields[metadata.DocumentDateColumn].(time.Time); ok {
			hp["date"] = t.UTC().Format("02.01.2006")
		}
		for _, f := range doc.HeaderFields {
			hp[f.Name] = text(f, header.Fields[f.Name])
		}
		var texts []string
		for _, a := range l.Areas {
			for _, row := range a.Rows {
				for _, c := range row.Cells {
					texts = append(texts, c.Text)
				}
			}
		}
		for k, v := range s.printExtras(r, doc, header.Fields, sections, lang, metadata.PrintPlaceholders(texts...)) {
			hp[k] = v
		}
		sp := map[string][]map[string]string{}
		for _, a := range l.Areas {
			if a.Each == "" || sp[a.Each] != nil {
				continue
			}
			cols := doc.TabularSections[a.Each]
			rows := make([]map[string]string, 0, len(sections[a.Each]))
			for _, row := range sections[a.Each] {
				m := make(map[string]string, len(cols))
				for _, f := range cols {
					m[f.Name] = text(f, row[f.Name])
				}
				rows = append(rows, m)
			}
			sp[a.Each] = rows
		}
		puts = printdoc.Declarative(l, hp, sp)
	}
	sheet, err := printdoc.Build(l, puts)
	if err != nil {
		return nil, nil, "", err
	}
	name := pf.Name
	if number != "" {
		name += "-" + number
	}
	return doc, sheet, name, nil
}

func (s *Server) handlePrintSheet(w http.ResponseWriter, r *http.Request) {
	_, sheet, _, err := s.printSheet(r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sheet)
}

func (s *Server) handlePrintPDF(w http.ResponseWriter, r *http.Request) {
	_, sheet, name, err := s.printSheet(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var buf bytes.Buffer
	if err := printdoc.PDF(sheet, &buf); err != nil {
		writeError(w, fmt.Errorf("PDF yaratilmadi: %w", err))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name+".pdf"))
	_, _ = w.Write(buf.Bytes())
}
