package api

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// GET /api/v1/documents/{name}/{id}/print/{form}.xlsx?lang=ru - Excel blank (B30) asosida to'ldirilgan
// bosma shakl. Ruxsat va qator cheklovi - hujjatni o'qish kabi; yashirin maydonlar bo'sh chiqadi.
func (s *Server) handlePrintXLSX(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	formName := strings.TrimSuffix(r.PathValue("form"), ".xlsx")
	var pf *metadata.PrintFormDef
	for i := range doc.PrintForms {
		if doc.PrintForms[i].Name == formName {
			pf = &doc.PrintForms[i]
		}
	}
	if pf == nil || pf.TemplateData == nil {
		writeError(w, fmt.Errorf("%w: Document.%s: Excel blankli bosma shakl %q yo'q", storage.ErrNotFound, doc.Name, formName))
		return
	}
	header, sections, err := s.fetchDocument(r.Context(), doc, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = s.DefaultLang
	}
	hidden := s.hiddenFor(r, metadata.PermDocuments, doc.Name)
	labels := map[string]map[string]string{}
	value := func(f metadata.FieldDef, v any) xlsx.Value {
		if v == nil {
			return xlsx.Value{}
		}
		switch f.Type {
		case metadata.TypeDecimal, metadata.TypeInt64:
			return xlsx.Value{Text: fmt.Sprint(v), Num: true}
		case metadata.TypeBool:
			if b, _ := v.(bool); b {
				return xlsx.Value{Text: "✓"}
			}
			return xlsx.Value{}
		case metadata.TypeEnum:
			if syn, ok := f.ValueSynonyms[fmt.Sprint(v)]; ok {
				return xlsx.Value{Text: pickSyn(syn, lang, fmt.Sprint(v))}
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
					labels[key] = s.refLabelMap(r.Context(), kind, name)
				}
				id := fmt.Sprint(v)
				if l, ok := labels[key][id]; ok {
					return xlsx.Value{Text: l}
				}
				if l, ok := labels[key][strings.ToLower(id)]; ok {
					return xlsx.Value{Text: l}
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
			t = t.UTC() // "devor soati"
			if t.Hour() == 0 && t.Minute() == 0 {
				return xlsx.Value{Text: t.Format("02.01.2006")}
			}
			return xlsx.Value{Text: t.Format("02.01.2006 15:04")}
		}
		return xlsx.Value{Text: fmt.Sprint(v)}
	}

	data := xlsx.TemplateData{Scalars: map[string]xlsx.Value{}, Sections: map[string][]map[string]xlsx.Value{}}
	for _, f := range doc.HeaderFields {
		if !hidden[f.Name] {
			data.Scalars[f.Name] = value(f, header.Fields[f.Name])
		}
	}
	if n, ok := header.Fields["number"]; ok && n != nil {
		data.Scalars["number"] = xlsx.Value{Text: fmt.Sprint(n)}
	}
	data.Scalars["today"] = xlsx.Value{Text: s.now().Format("02.01.2006")}
	// {const:<nom>} - konstanta qiymati (2026-12-27 sinovi): namunaviy hisob-faktura şablonida sotuvçi nomi
	// «FINSOFT XK» deb qotirilgan edi va şu şablondan yasalgan har dasturda begona firma nomi çop etilardi. Endi
	// şablon `{const:company_name}` yozadi. Havola va boşqa murakkab konstantalar böş çiqadi (identifikator emas).
	if consts, cerr := s.scriptConstants(r); cerr == nil {
		for _, c := range s.reg().Constants {
			text := ""
			switch c.Field.Type {
			case metadata.TypeString, metadata.TypeDecimal, metadata.TypeInt64:
				if v := consts[c.Field.Name]; v != nil {
					text = fmt.Sprint(v)
				}
			}
			data.Scalars["const:"+c.Field.Name] = xlsx.Value{Text: text}
		}
	}
	if d, ok := header.Fields[metadata.DocumentDateColumn].(time.Time); ok { // hujjat sanasi (2026-12-06)
		data.Scalars[metadata.DocumentDateColumn] = xlsx.Value{Text: d.Format("02.01.2006")}
	}
	for sec, fields := range doc.TabularSections {
		rows := sections[sec]
		out := make([]map[string]xlsx.Value, 0, len(rows))
		sums := map[string]decimal.Decimal{}
		for _, row := range rows {
			m := map[string]xlsx.Value{}
			for _, f := range fields {
				m[f.Name] = value(f, row[f.Name])
				if f.Type.IsNumeric() && row[f.Name] != nil {
					if d, err := decimal.NewFromString(fmt.Sprint(row[f.Name])); err == nil {
						sums[f.Name] = sums[f.Name].Add(d)
					}
				}
			}
			out = append(out, m)
		}
		data.Sections[sec] = out
		for _, f := range fields {
			if f.Type.IsNumeric() {
				data.Scalars["sum:"+sec+"."+f.Name] = xlsx.Value{Text: sums[f.Name].StringFixed(int32(f.Scale)), Num: true}
			}
		}
	}
	// Kengaytirilgan o'rinbosarlar (2026-12-07): {customer.tin}, {const.x}, {words:total}.
	if phs, err := xlsx.Placeholders(pf.TemplateData); err == nil {
		for k, v := range s.printExtras(r, doc, header.Fields, sections, lang, phs) {
			data.Scalars[k] = xlsx.Value{Text: v}
		}
	}
	outData, err := xlsx.Fill(pf.TemplateData, data)
	if err != nil {
		writeError(w, err)
		return
	}
	fileName := doc.Name + ".xlsx"
	if n := data.Scalars["number"].Text; n != "" {
		fileName = doc.Name + "-" + n + ".xlsx"
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(fileName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(outData)
}
