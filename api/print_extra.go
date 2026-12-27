package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Bosma shaklning kengaytirilgan o'rinbosarlari (2026-12-07, P2; metadata/printextra.go):
// {customer.tin}, {const.company_name}, {words:total}, {words:sum:rows.amount:USD}.
//
//	GET /api/v1/documents/{name}/{id}/print-values?form=Invoice&lang=ru -> {"values": {"customer.tin": "...", ...}}
//
// Havola bo'ylab o'qishda har pog'onada ma'lumotnomani o'qish ruxsati, qator cheklovi va yashirin
// rekvizitlar tekshiriladi: ruxsat bo'lmasa qiymat bo'sh (xato emas - hujjatning o'zi o'qilgan).

func (s *Server) handlePrintValues(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	formName := r.URL.Query().Get("form")
	var pf *metadata.PrintFormDef
	for i := range doc.PrintForms {
		if doc.PrintForms[i].Name == formName {
			pf = &doc.PrintForms[i]
		}
	}
	if pf == nil {
		writeError(w, fmt.Errorf("%w: Document.%s: bosma shakl %q yo'q", storage.ErrNotFound, doc.Name, formName))
		return
	}
	header, sections, err := s.fetchDocument(r.Context(), doc, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	texts := []string{pf.Heading, pf.Footer}
	for _, tr := range pf.Translations {
		texts = append(texts, tr.Heading, tr.Footer)
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = s.DefaultLang
	}
	vals := s.printExtras(r, doc, header.Fields, sections, lang, metadata.PrintPlaceholders(texts...))
	writeJSON(w, http.StatusOK, map[string]any{"values": vals})
}

// printExtras — kengaytirilgan o'rinbosarlar qiymatlari (oddiylari kirmaydi).
func (s *Server) printExtras(r *http.Request, doc *metadata.DocumentDef, header map[string]any, sections map[string][]map[string]any, lang string, phs []string) map[string]string {
	out := map[string]string{}
	hiddenDoc := s.hiddenFor(r, metadata.PermDocuments, doc.Name)
	var consts map[string]any
	labels := map[string]map[string]string{}
	for _, ph := range phs {
		px, ok := metadata.ParsePrintExtra(doc, ph)
		if !ok {
			continue
		}
		switch px.Kind {
		case "const":
			if consts == nil {
				c, err := posting.LoadConstants(r.Context(), s.reg(), s.Store)
				if err != nil {
					c = map[string]any{}
				}
				consts = c
			}
			if cd, ok := s.reg().Constant(px.Path[0]); ok {
				out[ph] = s.printText(r.Context(), cd.Field, consts[px.Path[0]], lang, labels)
			}
		case "words":
			if (px.Section == "" && hiddenDoc[px.Field]) || (px.Section != "" && hiddenDoc[px.Section+"."+px.Field]) {
				continue
			}
			amount, blank := decimal.Zero, false
			if px.Section != "" {
				blank = len(sections[px.Section]) > 0
				for _, row := range sections[px.Section] {
					if d, err := decimal.NewFromString(fmt.Sprint(row[px.Field])); err == nil && row[px.Field] != nil {
						amount, blank = amount.Add(d), false
					}
				}
			} else if v := header[px.Field]; v != nil {
				amount, _ = decimal.NewFromString(fmt.Sprint(v))
			} else {
				blank = true
			}
			if blank && doc.IncompleteDrafts { // yarimta qoralama: kiritilmagan summa "nol söm" emas
				out[ph] = ""
				continue
			}
			currency := px.Currency
			if strings.Contains(currency, ".") {
				path := strings.Split(currency, ".")
				if hiddenDoc[path[0]] {
					continue
				}
				code, readable := s.printRefPath(r, doc, header[path[0]], path, lang, labels)
				if !readable {
					continue // ruxsat yöq: valyutani taxmin qilib bölmaydi
				}
				if currency = code; currency == "" {
					currency = "UZS"
				}
			}
			if text, err := businesslogic.AmountInWords(amount, wordsLang(lang), strings.ToUpper(currency)); err == nil {
				out[ph] = text
			} else if strings.Contains(px.Currency, ".") {
				out[ph] = amount.String() + " " + currency // söz bilan yozilmaydigan valyuta (EUR): son va kod
			}
		case "ref":
			if hiddenDoc[px.Path[0]] {
				continue
			}
			out[ph], _ = s.printRefPath(r, doc, header[px.Path[0]], px.Path, lang, labels)
		}
	}
	return out
}

// wordsLang — summa so'z bilan qo'llab-quvvatlaydigan til (boshqasi - ruscha).
func wordsLang(lang string) string {
	switch lang {
	case "ru", "uz-Latn", "uz-Cyrl", "en":
		return lang
	}
	return "ru"
}

func (s *Server) printRefPath(r *http.Request, doc *metadata.DocumentDef, id any, path []string, lang string, labels map[string]map[string]string) (value string, readable bool) {
	fields, cats, msg := metadata.RefPathFields(doc, path)
	if msg != "" {
		return "", false
	}
	p := principalOf(r)
	for i := 1; i < len(path); i++ {
		if id == nil || fmt.Sprint(id) == "" {
			return "", true
		}
		cat := cats[i-1]
		if p != nil && !p.can(metadata.PermCatalogs, cat.Name, metadata.ActionRead) {
			return "", false
		}
		if s.hiddenFor(r, metadata.PermCatalogs, cat.Name)[path[i]] {
			return "", false
		}
		recs, err := s.Store.Find(r.Context(), storage.Query{
			Table: postgres.CatalogTable(cat.Name),
			Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: fmt.Sprint(id)}},
		})
		if err != nil || len(recs) == 0 {
			return "", false
		}
		if sc := p.scope(metadata.PermCatalogs, cat.Name, metadata.ActionRead); !sc.unrestricted && !sc.matches(recs[0].Fields) {
			return "", false
		}
		id = recs[0].Fields[path[i]]
		if i == len(path)-1 {
			return s.printText(r.Context(), fields[i], id, lang, labels), true
		}
	}
	return "", false
}

// printText — qiymatning bosma matni (decimal - xom aniq matn, havola - nomi, sana - kun.oy.yil).
func (s *Server) printText(ctx context.Context, f metadata.FieldDef, v any, lang string, labels map[string]map[string]string) string {
	if v == nil {
		return ""
	}
	switch f.Type {
	case metadata.TypeBool:
		if b, _ := v.(bool); b {
			return "✓"
		}
		return ""
	case metadata.TypeEnum:
		if syn, ok := f.ValueSynonyms[fmt.Sprint(v)]; ok {
			return pickSyn(syn, lang, fmt.Sprint(v))
		}
	case metadata.TypeRef:
		kind, name := "", ""
		if c, ok := f.RefCatalog(); ok {
			kind, name = "catalog", c.Name
		} else if d, ok := f.RefDocument(); ok {
			kind, name = "document", d.Name
		} else if c, ok := f.RefChartOfAccounts(); ok {
			kind, name = "chart", c.Name
		}
		if kind != "" {
			key := kind + "/" + name
			if labels[key] == nil {
				labels[key] = s.refLabelMap(ctx, kind, name)
			}
			if l, ok := labels[key][fmt.Sprint(v)]; ok {
				return l
			}
		}
	case metadata.TypeTimestamp:
		t, ok := v.(time.Time)
		if !ok {
			var err error
			if t, err = time.Parse(time.RFC3339Nano, fmt.Sprint(v)); err != nil {
				break
			}
		}
		return t.UTC().Format("02.01.2006")
	}
	return fmt.Sprint(v)
}
