// Package schemarefs - obyekt qayerda işlatilganini konfiguratsiya matnidan topiş (2026-12-26): YAML havolalari
// (`ref: Catalog.Items`, `post_registers: [Stock]`, rol ruxsatlari), Tengo skriptlari (`movements.Stock`,
// `onec_ref("Items", ...)`) va sörov matnlari. Konfiguratorda "Qayerda işlatilgan", nomini özgartiriş va öçiriş
// oldidagi röyxat şundan quriladi.
//
// Har topilma ikki daraja: Sure - joylaşuvi havola ekanini bildiradi; aks holda "ehtimol" - matn nomga teng, lekin
// boşqa narsa bölişi mumkin (masalan skriptdagi "Sale" qiymati), uni odam tasdiqlaydi.
package schemarefs

import (
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Usage - bitta joy. Line va Column 1 dan, Column - belgilar böyiça (bayt emas).
type Usage struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Text   string `json:"text"` // qatorning körinadigan qismi (Excerpt)
	At     int    `json:"at"`   // topilmaning Text içidagi örni, 0 dan
	Sure   bool   `json:"sure"`
}

// kindInfo - tur nomining matndagi körinişlari.
type kindInfo struct {
	qualifiers []string // Catalog.Items (sörov va hisobot manbasidagi boşqa nomlari bilan)
	globals    []string // skriptda catalogs.Items
	groups     []string // YAML xarita kaliti yoki yöl qismi: permissions.catalogs, help/catalogs/Items
	calls      []string // birinçi argumenti nom bölgan funksiyalar
	bare       []string // qiymati tur nomisiz yoziladigan YAML kalitlari ("kalit." - "Nom.maydon" körinişida)
}

var kinds = map[string]kindInfo{
	"catalog":  {[]string{"Catalog"}, []string{"catalogs"}, []string{"catalogs"}, []string{"onec_ref", "migrate.ensure_catalog"}, []string{"owner"}},
	"document": {[]string{"Document"}, []string{"documents"}, []string{"documents", "from"}, nil, []string{"documents", "extends", "based_on.source"}},
	"register": {[]string{"Register", "RegisterTurnover"}, []string{"movements", "doc_movements", "balances", "registers"}, []string{"registers"}, nil,
		[]string{"post_registers", "register", "lock_order", "balance."}},
	"information_register": {[]string{"InformationRegister", "InfoRegister"}, []string{"records", "info_registers"}, []string{"info_registers", "information_registers"}, nil,
		[]string{"post_info_registers", "register"}},
	"accounting_register":  {[]string{"AccountingRegister", "Ledger"}, []string{"entries", "ledger_balances"}, []string{"accounting_registers"}, nil, []string{"post_ledgers"}},
	"calculation_register": {[]string{"CalculationRegister"}, []string{"calculations"}, []string{"calc_registers", "calculation_registers"}, nil, []string{"post_calc_registers"}},
	"chart_of_accounts": {[]string{"ChartOfAccounts", "Chart"}, nil, []string{"charts"}, nil,
		[]string{"source_chart", "target_chart", "accounting_register:chart"}},
	"chart_of_calculations":     {[]string{"ChartOfCalculations"}, nil, []string{"charts_of_calculations"}, nil, []string{"calculation_register:chart"}},
	"chart_of_characteristics":  {[]string{"ChartOfCharacteristics"}, nil, []string{"charts_of_characteristics"}, nil, nil},
	"chart_of_accounts_mapping": {[]string{"ChartOfAccountsMapping"}, []string{"mappings"}, []string{"mappings"}, nil, nil},
	"subconto_type":             {[]string{"SubcontoType"}, nil, []string{"subconto", "subconto_attr"}, nil, []string{"subconto", "required_subconto"}},
	"report":                    {[]string{"Report"}, []string{"reports"}, []string{"reports"}, []string{"open_report", "link.report"}, []string{"report"}},
	"dashboard":                 {[]string{"Dashboard"}, nil, []string{"dashboards"}, nil, []string{"dashboard", "home_dashboard"}},
	"task":                      {[]string{"Task"}, []string{"tasks"}, []string{"tasks"}, nil, nil},
	"processor":                 {[]string{"Processor"}, []string{"processors"}, []string{"processors"}, nil, []string{"processor"}},
	"role":                      {[]string{"Role"}, nil, []string{"roles"}, []string{"assert.role_can", "assert.role_cannot"}, []string{"role", "roles"}},
	"journal":                   {[]string{"Journal"}, nil, []string{"journals"}, nil, nil},
	"subsystem":                 {[]string{"Subsystem"}, nil, []string{"subsystems"}, nil, []string{"constants:section"}},
	"http_service":              {[]string{"HTTPService"}, nil, []string{"http_services"}, nil, nil},
	"dataset":                   {[]string{"Dataset"}, []string{"dataset"}, []string{"datasets"}, []string{"dataset.put"}, []string{"dataset"}},
	"chart":                     {[]string{"BIChart"}, nil, []string{"bi_charts"}, nil, []string{"dashboard:chart"}},
	"exchange_plan":             {[]string{"ExchangePlan"}, nil, []string{"exchange_plans"}, nil, nil},
	"scheduled_job":             {[]string{"ScheduledJob"}, nil, []string{"scheduled", "scheduled_jobs"}, nil, nil},
	"update_handler":            {[]string{"UpdateHandler"}, nil, []string{"updates", "update_handlers"}, nil, nil},
	"document_extension":        {[]string{"DocumentExtension"}, nil, []string{"extensions", "document_extensions"}, nil, nil},
}

// Known - tur qidiriş uçun maʼlummi.
func Known(kind string) bool { _, ok := kinds[kind]; return ok }

// freeText - qiymati oddiy matn bölgan kalitlar: nomga teng bölsa ham havola emas.
var freeText = map[string]bool{"name": true, "id": true, "title": true, "description": true, "text": true, "label": true, "heading": true, "help": true, "hint": true,
	"ru": true, "en": true, "uz-Cyrl": true, "uz-Latn": true, "type": true, "kind": true, "product": true, "vendor": true, "folder": true, "note": true}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}_]+`)
var qualRe = regexp.MustCompile(`([\p{L}\p{N}_]+)([./])$`)
var callRe = regexp.MustCompile(`([A-Za-z_][\w.]*)\(\s*["` + "`" + `]$`)

// Find - kind turidagi name obyekti işlatilgan joylar. def - obyektning öz fayli (undagi `name:` qaytarilmaydi).
// read - fayl matnini beradi (xato bölsa fayl ötkazib yuboriladi: yopiq naşr asosi).
func Find(files []string, read func(string) ([]byte, error), kind, name string) []Usage {
	out := []Usage{}
	k, ok := kinds[kind]
	if !ok || name == "" {
		return out
	}
	for _, rel := range files {
		data, err := read(rel)
		if err != nil {
			continue
		}
		out = append(out, findInFile(rel, string(data), kind, k, name)...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Sure != b.Sure {
			return a.Sure
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line || a.Line == b.Line && a.Column < b.Column
	})
	return out
}

func findInFile(rel, src, kind string, k kindInfo, name string) []Usage {
	ext := strings.ToLower(path.Ext(rel))
	isYAML := ext == ".yaml" || ext == ".yml"
	if !isYAML && ext != ".tengo" || !strings.Contains(strings.ToLower(src), strings.ToLower(name)) {
		return nil
	}
	var scalars map[[2]int]int // YAML qiymati nomga teng joylar -> isRef, isMaybe, notRef
	if isYAML {
		var doc yaml.Node
		if yaml.Unmarshal([]byte(src), &doc) == nil && len(doc.Content) > 0 {
			scalars = scalarRefs(doc.Content[0], kind, name)
		}
	}
	var out []Usage
	for i, line := range strings.Split(src, "\n") {
		line = strings.TrimSuffix(line, "\r")
		for _, m := range wordRe.FindAllStringIndex(line, -1) {
			word := line[m[0]:m[1]]
			if !strings.EqualFold(word, name) {
				continue
			}
			before, after := line[:m[0]], line[m[1]:]
			col := len([]rune(before)) + 1
			sure, found := false, false
			if q := qualRe.FindStringSubmatch(before); q != nil {
				sure = qualified(k, q[1], q[2], before[:len(before)-len(q[0])], word == name)
				found = sure
			} else if word == name {
				if v, ok := scalars[[2]int{i + 1, col}]; ok {
					sure, found = v == isRef, v != notRef
				} else if quoted(before, after) {
					// Skriptdagi matn: maʼlum funksiya argumenti - havola, boşqasi - ehtimol.
					v := argRef(kind, before)
					sure, found = v == isRef, v != notRef && !isKeyLine(scalars, line)
				}
			}
			if found {
				text, at := Excerpt(line, col)
				out = append(out, Usage{Path: rel, Line: i + 1, Column: col, Text: text, At: at, Sure: sure})
			}
		}
	}
	return out
}

// qualified - `Tur.Nom` (sörovlarda registrga sezgir emas), skript global'i (`movements.Nom`) yoki yöl (`documents/Nom`).
func qualified(k kindInfo, q, sep, before string, exact bool) bool {
	if sep == "/" {
		return exact && (contains(k.groups, q) || strings.EqualFold(q, k.qualifiers[0]))
	}
	for _, x := range k.qualifiers {
		if strings.EqualFold(strings.ReplaceAll(q, "_", ""), x) {
			return true
		}
	}
	return exact && contains(k.globals, q) && !strings.HasSuffix(before, ".")
}

func quoted(before, after string) bool {
	return strings.HasSuffix(before, `"`) && strings.HasPrefix(after, `"`) || strings.HasSuffix(before, "`") && strings.HasPrefix(after, "`")
}

// isKeyLine - YAML daraxti oçilgan faylda qöştirnoqli oddiy qiymat (`en: "Sale"`): u scalarRefs da körib çiqilgan.
func isKeyLine(scalars map[[2]int]int, line string) bool {
	return scalars != nil && yamlTextRe.MatchString(line)
}

var yamlTextRe = regexp.MustCompile(`^\s*(- )?(\{?\s*)?("?[\w-]+"?):\s+[^|>]`)

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

const (
	notRef  = -1 // boşqa turdagi obyekt yoki oddiy matn
	isMaybe = 0
	isRef   = 1
)

// refOf - joyni qaysi turlar taniydi (match): özimizniki - havola, faqat boşqasi - emas, heç kim - ehtimol.
func refOf(kind string, match func(kindInfo) bool) int {
	if match(kinds[kind]) {
		return isRef
	}
	for _, k := range kinds {
		if match(k) {
			return notRef
		}
	}
	return isMaybe
}

var groupArgRe = regexp.MustCompile(`"(\w+)",\s*"$`)

// argRef - skriptdagi "Nom" matni: onec_ref("Items", assert.role_can("Rol", "documents", "Sale"...
func argRef(kind, before string) int {
	if c := callRe.FindStringSubmatch(before); c != nil {
		return refOf(kind, func(k kindInfo) bool { return contains(k.calls, c[1]) })
	}
	if g := groupArgRe.FindStringSubmatch(before); g != nil && strings.Contains(before, "role_can") {
		return refOf(kind, func(k kindInfo) bool { return contains(k.groups, g[1]) })
	}
	return isMaybe
}

// scalarRefs - qiymati (yoki kaliti) nomga teng YAML skalyarlari: [qator, ustun] -> isRef, isMaybe, notRef.
func scalarRefs(root *yaml.Node, kind, name string) map[[2]int]int {
	out := map[[2]int]int{}
	fileKind := ""
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "kind" {
			fileKind = root.Content[i+1].Value
		}
	}
	mark := func(n *yaml.Node, v int) {
		col := n.Column
		if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			col++
		}
		out[[2]int{n.Line, col}] = v
	}
	var walk func(n *yaml.Node, keys []string)
	walk = func(n *yaml.Node, keys []string) {
		last, prev := "", ""
		if len(keys) > 0 {
			last = keys[len(keys)-1]
		}
		if len(keys) > 1 {
			prev = keys[len(keys)-2]
		}
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				key, val := n.Content[i], n.Content[i+1]
				if key.Value == name {
					mark(key, refOf(kind, func(k kindInfo) bool { return contains(k.groups, last) }))
				}
				walk(val, append(keys[:len(keys):len(keys)], key.Value))
			}
		case yaml.SequenceNode:
			for _, c := range n.Content {
				walk(c, keys)
			}
		case yaml.ScalarNode:
			dot := ""
			switch {
			case n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
				return
			case strings.HasPrefix(n.Value, name+"."):
				dot = "."
			case n.Value != name:
				return
			}
			if freeText[last] {
				mark(n, notRef)
				return
			}
			v := refOf(kind, func(k kindInfo) bool {
				return contains(k.bare, last+dot) || contains(k.bare, prev+"."+last+dot) || contains(k.bare, fileKind+":"+last+dot)
			})
			if dot != "" && v == isMaybe {
				return // "Nom.maydon" nomaʼlum kalitda - oddiy matn
			}
			mark(n, v)
		}
	}
	walk(root, nil)
	return out
}

// Excerpt - röyxatda körsatiladigan qism: çekinişsiz, topilma (col, 1 dan) boşidan uzoq bölsa undan oldingi matn
// qisqartiriladi. at - topilmaning şu qismdagi örni.
func Excerpt(line string, col int) (text string, at int) {
	const before, limit = 40, 300
	r := []rune(line)
	start := len(r) - len([]rune(strings.TrimLeft(line, " \t")))
	cut := ""
	if col-1-start > 2*before {
		start, cut = col-1-before, "…"
	}
	end, tail := len([]rune(strings.TrimRight(line, " \t\r"))), ""
	if end-start > limit {
		end, tail = start+limit, "…"
	}
	return cut + string(r[start:end]) + tail, col - 1 - start + len([]rune(cut))
}

// Replace - usages joylaridagi eski nomni yangisiga almaştiradi (path -> yangi matn).
func Replace(read func(string) ([]byte, error), usages []Usage, oldName, newName string) (map[string][]byte, error) {
	byPath := map[string][]Usage{}
	for _, u := range usages {
		byPath[u.Path] = append(byPath[u.Path], u)
	}
	out := map[string][]byte{}
	for p, list := range byPath {
		data, err := read(p)
		if err != nil {
			return nil, err
		}
		lines := strings.Split(string(data), "\n")
		sort.Slice(list, func(i, j int) bool {
			return list[i].Line > list[j].Line || list[i].Line == list[j].Line && list[i].Column > list[j].Column
		})
		for _, u := range list {
			if u.Line < 1 || u.Line > len(lines) {
				continue
			}
			r := []rune(lines[u.Line-1])
			from, to := u.Column-1, u.Column-1+len([]rune(oldName))
			if from < 0 || to > len(r) || !strings.EqualFold(string(r[from:to]), oldName) {
				continue
			}
			lines[u.Line-1] = string(r[:from]) + newName + string(r[to:])
		}
		out[p] = []byte(strings.Join(lines, "\n"))
	}
	return out, nil
}

// SetName - fayldagi yuqori darajali `name:` qiymatini almaştiradi; matnning qolgani özgarmaydi.
func SetName(src []byte, newName string) ([]byte, bool) {
	var doc yaml.Node
	if yaml.Unmarshal(src, &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, false
	}
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != "name" {
			continue
		}
		v := m.Content[i+1]
		lines := strings.Split(string(src), "\n")
		r := []rune(lines[v.Line-1])
		from := v.Column - 1
		if v.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			from++
		}
		to := from + len([]rune(v.Value))
		if to > len(r) || string(r[from:to]) != v.Value {
			return nil, false
		}
		lines[v.Line-1] = string(r[:from]) + newName + string(r[to:])
		return []byte(strings.Join(lines, "\n")), true
	}
	return nil, false
}

// Files - fsys dagi YAML va Tengo fayllari (yaşirin papkalarsiz), tartiblangan.
func Files(fsys fs.FS, exts ...string) []string {
	if len(exts) == 0 {
		exts = []string{".yaml", ".yml", ".tengo"}
	}
	out := []string{}
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() && contains(exts, strings.ToLower(path.Ext(p))) {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out
}
