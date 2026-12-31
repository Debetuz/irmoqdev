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
)

// GET /api/v1/documents/{name}/{id}/print/{form}.xlsx?lang=ru - Excel blank (B30) asosida to'ldirilgan
// bosma shakl. Ruxsat va qator cheklovi - hujjatni o'qish kabi; yashirin maydonlar bo'sh chiqadi.
func (s *Server) handlePrintXLSX(w http.ResponseWriter, r *http.Request) {
	o, pf, err := s.printForm(r, strings.TrimSuffix(r.PathValue("form"), ".xlsx"), "Excel blankli bosma shakl", func(p *metadata.PrintFormDef) bool { return p.TemplateData != nil })
	if err != nil {
		writeError(w, err)
		return
	}
	src, err := s.printSource(r, o, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writePrintXLSX(w, r, src, pf, s.printLang(r))
}

// writePrintXLSX - yozuv bilan töldirilgan blankni yuboradi.
func (s *Server) writePrintXLSX(w http.ResponseWriter, r *http.Request, src *printSource, pf *metadata.PrintFormDef, lang string) {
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
	for _, f := range src.owner.Fields {
		data.Scalars[f.Name] = value(f, src.fields[f.Name]) // yaşirin maydon - böş
	}
	if n := src.number(); n != "" {
		data.Scalars["number"] = xlsx.Value{Text: n}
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
	if d, ok := src.fields[metadata.DocumentDateColumn].(time.Time); ok { // hujjat sanasi (2026-12-06)
		data.Scalars[metadata.DocumentDateColumn] = xlsx.Value{Text: d.Format("02.01.2006")}
	}
	for sec, fields := range src.owner.Sections {
		rows := src.sections[sec]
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
		for k, v := range s.printExtras(r, src, lang, phs) {
			data.Scalars[k] = xlsx.Value{Text: v}
		}
	}
	outData, err := xlsx.Fill(pf.TemplateData, data)
	if err != nil {
		writeError(w, err)
		return
	}
	fileName := src.owner.Name + ".xlsx"
	if n := data.Scalars["number"].Text; n != "" {
		fileName = src.owner.Name + "-" + n + ".xlsx"
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(fileName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(outData)
}
