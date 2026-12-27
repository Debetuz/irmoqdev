package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Ro'yxatlarni Excel'ga yuklash (B21, 2026-12-01): ma'lumotnoma va hujjatlar ro'yxati
// `?format=xlsx` bilan — joriy filtr/qidiruv saqlanadi (`lang` — sarlavhalar tili). Sahifalash
// parametrlari UI tomonidan yuborilmaydi, shuning uchun butun filtrlangan ro'yxat chiqadi.
// Qiymatlar JSON ro'yxatidagidek: yashirin maydonlar (hidden_fields) ustun sifatida ham chiqmaydi,
// decimal — aniq matn (float emas), havola — nomi bilan.

// listExportRequest - `format`/`lang`/`columns` parametrlarini olib tashlaydi (applyListFilters ularni
// noma'lum parametr deb rad etmasin). `columns` (B25, 2026-12-01) - foydalanuvchi sozlagan ustunlar
// (vergul bilan, tartib bilan); faqat xlsx'da hisobga olinadi, JSON ro'yxatda e'tiborsiz. xlsx
// so'ralmagan va `columns` yo'q bo'lsa r o'zgarishsiz qaytadi.
func (s *Server) listExportRequest(r *http.Request) (*http.Request, string, bool, []string) {
	q := r.URL.Query()
	_, hasCols := q["columns"]
	if q.Get("format") != "xlsx" && !hasCols {
		return r, "", false, nil
	}
	var want []string
	for _, n := range strings.Split(q.Get("columns"), ",") {
		if n = strings.TrimSpace(n); n != "" {
			want = append(want, n)
		}
	}
	xl := q.Get("format") == "xlsx"
	lang := q.Get("lang")
	if lang == "" {
		lang = s.DefaultLang
	}
	if lang == "" {
		lang = "ru"
	}
	if xl {
		q.Del("format")
		q.Del("lang")
	}
	q.Del("columns")
	r2 := r.Clone(r.Context())
	r2.URL.RawQuery = q.Encode()
	return r2, lang, xl, want
}

// pickListCols - eksport ustunlarini foydalanuvchi tanlovi bo'yicha saralaydi (B25): faqat
// nomlari ro'yxatda bor ustunlar, ro'yxat tartibida; noma'lum nomlar va takrorlar e'tiborsiz.
// want bo'sh bo'lsa (yoki birortasi ham mos kelmasa) ustunlar o'zgarishsiz qaytadi.
func pickListCols(cols []listCol, want []string) []listCol {
	if len(want) == 0 {
		return cols
	}
	byName := make(map[string]listCol, len(cols))
	for _, c := range cols {
		byName[c.name] = c
	}
	var out []listCol
	seen := map[string]bool{}
	for _, n := range want {
		if c, ok := byName[n]; ok && !seen[n] {
			seen[n] = true
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return cols
	}
	return out
}

// listCol — eksport ustuni.
type listCol struct {
	name  string
	label string
	f     metadata.FieldDef
}

var (
	xlsxNumberWord  = map[string]string{"ru": "Номер", "en": "Number", "uz-Latn": "Raqam", "uz-Cyrl": "Рақам"}
	xlsxCreatedWord = map[string]string{"ru": "Дата", "en": "Date", "uz-Latn": "Sana", "uz-Cyrl": "Сана"}
	xlsxPostedWord  = map[string]string{"ru": "Проведен", "en": "Posted", "uz-Latn": "Ötkazilgan", "uz-Cyrl": "Ўтказилган"}
	xlsxStateWord   = map[string]string{"ru": "Состояние", "en": "State", "uz-Latn": "Bosqiç", "uz-Cyrl": "Босқич"}
	xlsxGroupWord   = map[string]string{"ru": "Группа", "en": "Group", "uz-Latn": "Guruh", "uz-Cyrl": "Гуруҳ"}
	xlsxParentWord  = map[string]string{"ru": "Родитель", "en": "Parent", "uz-Latn": "Yuqori guruh", "uz-Cyrl": "Юқори гуруҳ"}
)

func word(m map[string]string, lang string) string {
	if v := m[lang]; v != "" {
		return v
	}
	return m["en"]
}

// fieldCols — sxema maydonlaridan ustunlar (ПВХ JSON maydonlari va yashirinlari tashqarida).
func fieldCols(fields []metadata.FieldDef, hidden map[string]bool, lang string) []listCol {
	var out []listCol
	for _, f := range fields {
		if hidden[f.Name] {
			continue
		}
		if _, ok := f.RefChartOfCharacteristics(); ok {
			continue
		}
		label := pickSyn(f.Synonyms, lang, f.Name)
		switch f.Name {
		case metadata.HierarchyIsGroup:
			label = word(xlsxGroupWord, lang)
		case metadata.HierarchyParent:
			label = word(xlsxParentWord, lang)
		}
		out = append(out, listCol{name: f.Name, label: label, f: f})
	}
	return out
}

// writeListXLSX — ro'yxatni bitta varaqli xlsx sifatida yozadi.
func (s *Server) writeListXLSX(w http.ResponseWriter, r *http.Request, fileName, title, lang string, cols []listCol, rows []map[string]any) {
	labels := map[string]map[string]string{}
	refKey := func(f metadata.FieldDef) (string, string) {
		if c, ok := f.RefCatalog(); ok {
			return "catalog", c.Name
		}
		if d, ok := f.RefDocument(); ok {
			return "document", d.Name
		}
		if c, ok := f.RefChartOfAccounts(); ok {
			return "chart", c.Name
		}
		return "", ""
	}
	header := make([]string, len(cols))
	for i, c := range cols {
		header[i] = c.label
		if c.f.Type == metadata.TypeRef {
			if k, n := refKey(c.f); k != "" && labels[k+"/"+n] == nil {
				labels[k+"/"+n] = s.refLabelMap(r.Context(), k, n)
			}
		}
	}
	cell := func(c listCol, v any) xlsx.Cell {
		if v == nil {
			return xlsx.Cell{}
		}
		switch c.f.Type {
		case metadata.TypeDecimal:
			return xlsx.Cell{Text: fmt.Sprint(v), Num: true, Scale: c.f.Scale}
		case metadata.TypeInt64:
			return xlsx.Cell{Text: fmt.Sprint(v), Num: true}
		case metadata.TypeBool:
			if b, _ := v.(bool); b {
				return xlsx.Cell{Text: "✓"}
			}
			return xlsx.Cell{}
		case metadata.TypeEnum:
			if syn, ok := c.f.ValueSynonyms[fmt.Sprint(v)]; ok {
				return xlsx.Cell{Text: pickSyn(syn, lang, fmt.Sprint(v))}
			}
		case metadata.TypeRef:
			k, n := refKey(c.f)
			id := fmt.Sprint(v)
			if l, ok := labels[k+"/"+n][id]; ok {
				return xlsx.Cell{Text: closedRefText(l, id)}
			}
			if k == "chart" {
				if l, ok := labels[k+"/"+n][strings.ToLower(id)]; ok {
					return xlsx.Cell{Text: closedRefText(l, id)}
				}
			}
		case metadata.TypeTimestamp:
			t, ok := v.(time.Time)
			if !ok {
				var err error
				if t, err = time.Parse(time.RFC3339Nano, fmt.Sprint(v)); err != nil {
					break
				}
				ok = true
			}
			if c.name == "created_at" {
				// Yaratilgan vaqt - haqiqiy lahza: UI kabi mahalliy vaqtda (B0). Biznes sanalari - "devor soati" (UTC).
				return xlsx.Cell{Text: t.Local().Format("2006-01-02 15:04")}
			}
			f := "2006-01-02 15:04"
			if t.UTC().Hour() == 0 && t.UTC().Minute() == 0 {
				f = "2006-01-02"
			}
			return xlsx.Cell{Text: t.UTC().Format(f)}
		}
		return xlsx.Cell{Text: fmt.Sprint(v)}
	}
	out := make([][]xlsx.Cell, 0, len(rows))
	for _, row := range rows {
		line := make([]xlsx.Cell, len(cols))
		for i, c := range cols {
			line[i] = cell(c, row[c.name])
		}
		out = append(out, line)
	}
	if title == "" {
		title = fileName
	}
	var buf bytes.Buffer
	if err := xlsx.Write(&buf, title, header, out); err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.xlsx"; filename*=UTF-8''%s.xlsx`, fileName, url.PathEscape(title)))
	_, _ = w.Write(buf.Bytes())
}
