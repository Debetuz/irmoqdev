package api

import (
	"bytes"
	"context"
	"encoding/json"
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
// {sum:rows.amount} - ustun yiğindisi, son til namunasida.
//
//	GET /api/v1/{documents|catalogs}/{name}/{id}/print-values?form=Invoice&lang=ru -> {"values": {"customer.tin": "...", ...}}
//
// Havola bo'ylab o'qishda har pog'onada ma'lumotnomani o'qish ruxsati, qator cheklovi va yashirin
// rekvizitlar tekshiriladi: ruxsat bo'lmasa qiymat bo'sh (xato emas - hujjatning o'zi o'qilgan).

func (s *Server) handlePrintValues(w http.ResponseWriter, r *http.Request) {
	o, pf, err := s.printForm(r, r.URL.Query().Get("form"), anyForm)
	if err != nil {
		writeError(w, err)
		return
	}
	src, err := s.printSource(r, o, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"values": s.textExtras(r, src, pf, s.printLang(r))})
}

// textExtras - sarlavha va quyi matndagi (hamma tilda) kengaytirilgan örinbosarlar qiymati.
func (s *Server) textExtras(r *http.Request, src *printSource, pf *metadata.PrintFormDef, lang string) map[string]string {
	texts := []string{pf.Heading, pf.Footer}
	for _, tr := range pf.Translations {
		texts = append(texts, tr.Heading, tr.Footer)
	}
	return s.printExtras(r, src, lang, metadata.PrintPlaceholders(texts...))
}

// printExtras — kengaytirilgan o'rinbosarlar qiymatlari (oddiylari kirmaydi).
func (s *Server) printExtras(r *http.Request, src *printSource, lang string, phs []string) map[string]string {
	out := map[string]string{}
	var consts map[string]any
	labels := map[string]map[string]string{}
	for _, ph := range phs {
		px, ok := metadata.ParsePrintExtra(src.owner, ph)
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
		case "sum":
			f, amount, blank := src.sum(px.Section, px.Field)
			switch {
			case src.hidden[px.Section+"."+px.Field]:
			case blank && src.incomplete:
				out[ph] = ""
			default:
				out[ph] = printNumber(f, amount, lang)
			}
		case "words":
			if (px.Section == "" && src.hidden[px.Field]) || (px.Section != "" && src.hidden[px.Section+"."+px.Field]) {
				continue
			}
			amount, blank := decimal.Zero, false
			if px.Section != "" {
				_, amount, blank = src.sum(px.Section, px.Field)
			} else if v := src.fields[px.Field]; v != nil {
				amount, _ = decimal.NewFromString(fmt.Sprint(v))
			} else {
				blank = true
			}
			if blank && src.incomplete { // yarimta qoralama: kiritilmagan summa "nol söm" emas
				out[ph] = ""
				continue
			}
			currency := px.Currency
			if strings.Contains(currency, ".") {
				path := strings.Split(currency, ".")
				if src.hidden[path[0]] {
					continue
				}
				code, readable := s.printRefPath(r, src.owner, src.fields[path[0]], path, lang, labels)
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
			if src.hidden[px.Path[0]] {
				continue
			}
			out[ph], _ = s.printRefPath(r, src.owner, src.fields[px.Path[0]], px.Path, lang, labels)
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

func (s *Server) printRefPath(r *http.Request, o *metadata.PrintOwner, id any, path []string, lang string, labels map[string]map[string]string) (value string, readable bool) {
	fields, cats, msg := metadata.RefPathFields(o, path)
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

// refTarget - havola nişoni: "catalog", "document" yoki "chart" va obyekt nomi; boşqa maydonda böş.
func refTarget(f metadata.FieldDef) (kind, name string) {
	if c, ok := f.RefCatalog(); ok {
		return "catalog", c.Name
	} else if d, ok := f.RefDocument(); ok {
		return "document", d.Name
	} else if c, ok := f.RefChartOfAccounts(); ok {
		return "chart", c.Name
	}
	return "", ""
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
		if ch, ok := f.RefChartOfCharacteristics(); ok {
			return s.charsText(ctx, ch, v, lang, labels)
		}
		if kind, name := refTarget(f); kind != "" {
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

// charsText - xususiyatlar matni: "Rangi: qizil, Vazni: 1,5" (brauzerdagi fmt bilan bir xil tartib va körinişda).
func (s *Server) charsText(ctx context.Context, ch *metadata.ChartOfCharacteristicsDef, v any, lang string, labels map[string]map[string]string) string {
	values, ok := v.(map[string]any)
	if !ok {
		raw, isBytes := v.([]byte)
		if !isBytes {
			raw = []byte(fmt.Sprint(v))
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&values) != nil {
			return string(raw)
		}
	}
	var parts []string
	for _, f := range ch.Characteristics {
		x := values[f.Name]
		if x == nil {
			continue
		}
		text := s.printText(ctx, f, x, lang, labels)
		if f.Type.IsNumeric() {
			if d, err := decimal.NewFromString(text); err == nil {
				text = printNumber(f, d, lang)
			}
		}
		parts = append(parts, pickSyn(f.Synonyms, lang, f.Name)+": "+text)
	}
	return strings.Join(parts, ", ")
}
