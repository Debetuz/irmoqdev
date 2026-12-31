package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"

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

// printImage - katak rasmining mazmuni: maketning öz fayli yoki `format: image` maydonidagi id. Topilmasa nil (katak böş).
func (s *Server) printImage(r *http.Request, l *metadata.LayoutDef) func(string) []byte {
	return func(ref string) []byte {
		if data := l.Images[ref]; data != nil {
			return data
		}
		as, ok := s.Store.(storage.AttachmentStore)
		if !ok || !uuidRe.MatchString(ref) {
			return nil
		}
		a, data, err := as.GetAttachment(r.Context(), ref)
		if err != nil || a.Table != imagesTable || !allowedImageTypes[a.ContentType] {
			return nil
		}
		return data
	}
}

// buildSheet - yozuvni maketga joylaydi (varaq va fayl nomi).
func (s *Server) buildSheet(r *http.Request, src *printSource, pf *metadata.PrintFormDef, lang string) (*printdoc.Sheet, string, error) {
	l := pf.Layout
	var puts []printdoc.Put
	if l.Script != "" {
		consts, err := s.scriptConstants(r)
		if err != nil {
			return nil, "", err
		}
		h := make(map[string]any, len(src.fields)+1)
		for k, v := range src.fields {
			h[k] = v
		}
		h["id"] = src.id
		res, err := businesslogic.RunPrint(s.reg(), businesslogic.PrintContext{Layout: l, DocumentID: src.id, Header: h, Sections: src.sections,
			Query: s.scriptQuery(r.Context()), QueryPrivileged: s.scriptQueryPrivileged(r.Context()), Constants: consts})
		if err != nil {
			return nil, "", draftScriptError(src.blanks, err)
		}
		for _, p := range res {
			puts = append(puts, printdoc.Put{Area: p.Area, Params: p.Params, NewPage: p.NewPage})
		}
	} else {
		var texts []string
		for _, a := range l.Areas {
			for _, row := range a.Rows {
				for _, c := range row.Cells {
					texts = append(texts, c.Text, c.Image)
				}
			}
		}
		hp, sp := s.printValues(r, src, lang, metadata.PrintPlaceholders(texts...))
		puts = printdoc.Declarative(l, hp, sp)
	}
	sheet, err := printdoc.Build(l, puts, s.printImage(r, l))
	if err != nil {
		return nil, "", err
	}
	name := pf.Name
	if n := src.number(); n != "" {
		name += "-" + n
	}
	return sheet, name, nil
}

func (s *Server) printSheet(r *http.Request) (*printdoc.Sheet, string, error) {
	o, pf, err := s.printForm(r, r.URL.Query().Get("form"), "maketli bosma shakl", func(p *metadata.PrintFormDef) bool { return p.Layout != nil })
	if err != nil {
		return nil, "", err
	}
	src, err := s.printSource(r, o, r.PathValue("id"))
	if err != nil {
		return nil, "", err
	}
	return s.buildSheet(r, src, pf, s.printLang(r))
}

func (s *Server) handlePrintSheet(w http.ResponseWriter, r *http.Request) {
	sheet, _, err := s.printSheet(r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sheet)
}

func (s *Server) handlePrintPDF(w http.ResponseWriter, r *http.Request) {
	sheet, name, err := s.printSheet(r)
	if err != nil {
		writeError(w, err)
		return
	}
	writePDF(w, sheet, name)
}

func writePDF(w http.ResponseWriter, sheet *printdoc.Sheet, name string) {
	var buf bytes.Buffer
	if err := printdoc.PDF(sheet, &buf); err != nil {
		writeError(w, fmt.Errorf("PDF yaratilmadi: %w", err))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name+".pdf"))
	_, _ = w.Write(buf.Bytes())
}
