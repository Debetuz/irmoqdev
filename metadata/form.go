package metadata

import (
	"fmt"
	"strconv"
	"strings"
)

// FormDef — форма жойлашуви (2026-09-18, "Форма дизайнери"). Бу СОФ
// ТАҚДИМОТ (presentation) даражасидаги маълумот — storage'га ҳеч қандай
// таъсир қилмайди (янги устун, янги жадвал йўқ), фақат runtime UI ва
// Конфигуратор форма дизайнерига йўл-йўриқ беради. `form:` бўлими
// берилмаса (`Form == nil`) — UI аввалги каби, ясси (flat), эълон
// қилинган тартибдаги майдонлар рўйхатини автоматик чизади (pay-as-you-go,
// эски хулқ ўзгармайди).
//
// Скоп (2026-09-18, AskUserQuestion орқали танланган энг кичик қадам):
// фақат сарлавҳа майдонларини гуруҳларга (сарлавҳа билан, N устунли грид)
// жойлаштириш ва табел қисмларининг қайси устунлари кўринишини бошқариш.
// Гуруҳлар ва табел қисмлари орасидаги ЎЗАРО тартиб (масалан бир табел
// қисмини иккита гуруҳ орасига қўйиш) ҳали йўқ — гуруҳлар юқорида,
// TabularOrder бўйича барча табел қисмлари пастда чизилади.
type FormDef struct {
	Groups []FormGroupDef
	// Sections — табел қисми номи -> устун созлаш. Номи `Sections`да
	// БЎЛМАГАН табел қисми ўзгаришсиз, ҲАММА устуни билан кўрсатилади
	// (screenshot'даги "Состав не задан — показываются все колонки" хулқи).
	Sections map[string]FormSectionDef
	// HTML — formadagi HTML bloklar (2026-12-07, htmltemplate.go): saqlangan yozuv ma'lumoti bilan.
	HTML []FormHTMLDef
	// Layout — 0.31 elementlar daraxti (formlayout.go); bo'lsa Groups/Sections bo'sh.
	Layout []FormItem
	// Gap - bloklar orasi, px (hujjat formasi); nil - `ui.form_gap` yoki platforma standarti.
	Gap *int
}

// FormGroupDef — сарлавҳа майдонларининг битта гуруҳи (1C'даги "Группа").
type FormGroupDef struct {
	Title   string
	Fields  []string
	Columns int // 1..maxFormGroupColumns, парсингда стандарт (1) билан тўлдирилади
	// Page — forma sahifasi (vkladka, 2026-12-01): bir xil nomli guruhlar bitta sahifada; bo'sh —
	// birinchi ("Asosiy") sahifa. Hech bir guruhda bo'lmasa — sahifasiz (avvalgidek).
	Page string
}

// FormSectionDef — битта табел қисмининг устун кўриниши.
type FormSectionDef struct {
	// Columns — фақат шу устунлар, ШУ ТАРТИБДА кўрсатилади. Бўш бўлса
	// (лекин `Sections` картасида калит сифатида мавжуд бўлса) — ҳеч қандай
	// устун йўқ дегани эмас, парсингда БЎШ рўйхат рад этилади (маъносиз
	// ҳолат — унда умуман ёзилмаса бўлади).
	Columns []string
}

// maxFormGroupColumns — гуруҳдаги устунлар сони чегараси (амалий, UI
// торайиб кетмаслиги учун).
const maxFormGroupColumns = 4

// parseForm — `form:` бўлимини ўқийди. `nil` қайтса, форма жойлашуви йўқ.
// Header/tabular номлари АЛЛАҚАЧОН парс қилинган (FieldDef рўйхати) бўлиши
// шарт — cross-kind Link боскичи керак эмас, фақат ШУ объект ичидаги ном
// текшируви (parseNumbering'га ўхшаш наqш).
func parseForm(el errorList, objKind, objName string, rf *rawForm, headerFields []FieldDef, tabularSections map[string][]FieldDef, sys []FieldDef) *FormDef {
	if rf == nil {
		return nil
	}
	f := &FormDef{Gap: rf.Gap}
	switch {
	case rf.Gap == nil:
	case objKind != "Document":
		el.addf("form.gap", "%s.%s: form.gap faqat hujjat formasida işlaydi", objKind, objName)
	case !oneOf(strconv.Itoa(*rf.Gap), AppFormGaps):
		el.addf("form.gap", "%s.%s: form.gap %d - %s dan biri bölişi kerak", objKind, objName, *rf.Gap, strings.Join(AppFormGaps, ", "))
	}

	headerSet := make(map[string]bool, len(headerFields))
	for _, hf := range headerFields {
		if hf.Name != "" {
			headerSet[hf.Name] = true
		}
	}

	if len(rf.Layout) > 0 {
		if len(rf.Groups) > 0 || len(rf.Sections) > 0 {
			el.addf("form.layout", "%s.%s: form.layout bilan form.groups/sections birga yozilmaydi (layout ularning o'rnini bosadi)", objKind, objName)
		}
		f.Layout = parseFormLayout(el, objKind, objName, rf.Layout, headerFields, tabularSections, sys)
	}

	placed := make(map[string]bool)
	for gi, rg := range rf.Groups {
		p := fmt.Sprintf("form.groups[%d]", gi)
		g := FormGroupDef{Title: rg.Title, Columns: rg.Columns, Page: rg.Page}
		if g.Columns == 0 {
			g.Columns = 1
		}
		if g.Columns < 1 || g.Columns > maxFormGroupColumns {
			el.addf(p+".columns", "%s.%s: form.groups[%d].columns %d — ruxsat etilgan oraliq 1..%d",
				objKind, objName, gi, rg.Columns, maxFormGroupColumns)
		}
		if len(rg.Fields) == 0 {
			el.addf(p+".fields", "%s.%s: form.groups[%d] maydonlari bo'sh", objKind, objName, gi)
		}
		for fi, name := range rg.Fields {
			fp := fmt.Sprintf("%s.fields[%d]", p, fi)
			switch {
			case !headerSet[name]:
				el.addf(fp, "%s.%s: form.groups[%d] %q — bunday sarlavha maydoni yo'q (yoki bu tabel qismi maydoni — tabel qismlar guruhga qo'yilmaydi)",
					objKind, objName, gi, name)
			case placed[name]:
				el.addf(fp, "%s.%s: %q maydoni bir nechta form.groups'da takrorlangan", objKind, objName, name)
			default:
				placed[name] = true
			}
		}
		g.Fields = rg.Fields
		f.Groups = append(f.Groups, g)
	}

	if len(rf.Sections) > 0 {
		f.Sections = make(map[string]FormSectionDef, len(rf.Sections))
	}
	for _, secName := range sortedKeys(rf.Sections) {
		p := "form.sections." + secName
		fields, ok := tabularSections[secName]
		if !ok {
			el.addf(p, "%s.%s: form.sections'da %q — bunday tabel qismi yo'q", objKind, objName, secName)
			continue
		}
		colSet := make(map[string]bool, len(fields))
		for _, cf := range fields {
			if cf.Name != "" {
				colSet[cf.Name] = true
			}
		}
		rs := rf.Sections[secName]
		if len(rs.Columns) == 0 {
			el.addf(p+".columns", "%s.%s: form.sections.%s.columns bo'sh (butunlay ko'rsatmaslik uchun sections'dan olib tashlang)",
				objKind, objName, secName)
			continue
		}
		seen := make(map[string]bool, len(rs.Columns))
		for ci, col := range rs.Columns {
			cp := fmt.Sprintf("%s.columns[%d]", p, ci)
			switch {
			case !colSet[col]:
				el.addf(cp, "%s.%s: form.sections.%s — %q bunday ustun yo'q", objKind, objName, secName, col)
			case seen[col]:
				el.addf(cp, "%s.%s: form.sections.%s — %q takrorlangan", objKind, objName, secName, col)
			default:
				seen[col] = true
			}
		}
		f.Sections[secName] = FormSectionDef{Columns: rs.Columns}
	}

	seenHTML := map[string]bool{}
	for i, rh := range rf.HTML {
		p := fmt.Sprintf("form.html[%d]", i)
		switch {
		case !identRe.MatchString(rh.Name):
			el.addf(p+".name", "%s.%s: form.html[%d] nomi %q - lotin harf/raqam/_ bo'lsin", objKind, objName, i, rh.Name)
			continue
		case seenHTML[strings.ToLower(rh.Name)]:
			el.addf(p+".name", "%s.%s: form.html %q takrorlangan", objKind, objName, rh.Name)
			continue
		}
		seenHTML[strings.ToLower(rh.Name)] = true
		f.HTML = append(f.HTML, FormHTMLDef{Name: rh.Name, Title: rh.Title, src: rh.Template})
	}

	return f
}
