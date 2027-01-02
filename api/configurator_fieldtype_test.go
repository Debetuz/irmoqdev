package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tur almaşganda eski turga xos, muharrirda körinmaydigan kalitlar (pattern, value_synonyms, deadline_warn ...) ham ketadi:
// aks holda server saqlaşni rad etadi va foydalanuvçi sababini köra olmaydi. Umumiy kalitlar (id, synonyms) qoladi.
func TestConfiguratorFields_TypeChangeDropsOldKeys(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "catalogs", "zz_keys.yaml")
	const attrs = `kind: catalog
name: ZzKeys
attributes:
  - {name: title, type: string, length: 50}
  - {name: text, id: text_id, type: string, length: 20, optional: true, pattern: "^[0-9]+$", pattern_message: {ru: "Цифры"}, synonyms: {ru: "Код"}}
  - {name: long, type: string, multiline: true}
  - {name: pic, type: string, format: image}
  - {name: kind, type: enum, values: [a, b], value_synonyms: {a: {ru: "А"}, b: {ru: "Б"}}}
  - {name: due, type: timestamp, optional: true, deadline_warn: 3d}
  - {name: owner, type: ref, ref: Catalog.ZzKeys, optional: true, auto_single: true, choice_filter: [{field: title, value: x}]}
`
	if err := os.WriteFile(file, []byte(attrs), 0o644); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/configurator/fields/catalog/ZzKeys"
	put := func(types map[string]string) string {
		t.Helper()
		if err := os.WriteFile(file, []byte(attrs), 0o644); err != nil {
			t.Fatal(err)
		}
		_, b := doJSON(t, http.MethodGet, url, nil)
		fields, _ := b["fields"].([]any)
		if len(fields) != 7 {
			t.Fatalf("maydonlar: %v", b)
		}
		for _, x := range fields {
			f := x.(map[string]any)
			if n := types[f["name"].(string)]; n != "" {
				f["type"] = n
				for _, k := range []string{"length", "precision", "scale", "ref", "values"} {
					delete(f, k)
				}
			}
		}
		if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields}); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT: %d %v", resp.StatusCode, b)
		}
		after, _ := os.ReadFile(file)
		return string(after)
	}
	got := put(map[string]string{"text": "bool", "long": "int64", "pic": "int64", "kind": "string", "due": "bool", "owner": "string"})
	for _, k := range []string{"pattern", "multiline", "format", "value_synonyms", "deadline_warn", "auto_single", "choice_filter"} {
		if strings.Contains(got, k) {
			t.Errorf("%s qoldi:\n%s", k, got)
		}
	}
	for _, k := range []string{"text_id", "Код"} {
		if !strings.Contains(got, k) {
			t.Errorf("%s yöqoldi:\n%s", k, got)
		}
	}
	// Tur özgarmagan maydonning kalitlariga tegilmaydi.
	got = put(map[string]string{"long": "int64"})
	for _, k := range []string{"pattern_message", "format: image", "value_synonyms", "deadline_warn", "auto_single", "choice_filter"} {
		if !strings.Contains(got, k) {
			t.Errorf("tegilmagan maydondan %s yöqoldi:\n%s", k, got)
		}
	}
}

// Olib taşlanadigan kalit havola (`*p`), xuddi şu kalitning qiymati meros (`<<`) bölsa ham ikkalasi ketadi.
func TestConfiguratorFields_TypeChangeAliasKey(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "documents", "zz_linked.yaml")
	const doc = `kind: document
name: ZzLinked
synonyms: {en: &p formula}
header:
  - &base {name: a, type: int, formula: "1"}
  - <<: *base
    name: b
    *p : "2"
`
	if err := os.WriteFile(file, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/configurator/fields/document/ZzLinked"
	_, b := doJSON(t, http.MethodGet, url, nil)
	fields, _ := b["fields"].([]any)
	if len(fields) != 2 {
		t.Fatalf("maydonlar: %v", b)
	}
	fields[1].(map[string]any)["type"] = "bool"
	if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	got, _ := os.ReadFile(file)
	if strings.Count(string(got), `"1"`) != 1 || strings.Contains(string(got), `"2"`) {
		t.Errorf("birinçi maydon formulasi qolib, ikkinçisiniki ketişi kerak:\n%s", got)
	}
}

// Formula, konstantadan standart qiymat va şartlar ham turga boğliq: yangi turga töğri kelmasa saqlaşga xalaqit bermaydi, töğri
// kelsa joyida qoladi. Nima olib taşlangani javobda aytiladi. "datetime" va "timestamp" - bitta tur.
func TestConfiguratorFields_TypeChangeDependencies(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("constants/zz.yaml", "kind: constants\nconstants:\n  - {name: zz_city, type: string, length: 20, default: Urganç}\n  - {name: zz_days, type: int, default: 3}\n")
	write("catalogs/zz_titled.yaml", "kind: catalog\nname: ZzTitled\nattributes:\n  - {name: title, type: string, length: 20}\n")
	write("catalogs/zz_plain.yaml", "kind: catalog\nname: ZzPlain\nattributes:\n  - {name: code2, type: string, length: 20}\n")
	const doc = `kind: document
name: ZzDoc
header:
  - {name: kind, type: enum, values: [a, b]}
  - {name: count, type: int}
  - {name: calc, type: int, formula: "count * 2", visible_when: [{field: kind, empty: false}]}
  - {name: flag, type: bool, visible_when: [{field: kind, not_equals: a}]}
  - {name: city, type: string, length: 20, default_constant: zz_city}
  - {name: days, type: int, default_constant: zz_days}
  - {name: note, type: string, length: 20, optional: true, visible_when: [{field: kind, equals: a}], required_when: [{field: kind, equals: a}], readonly_when: [{field: kind, equals: b}]}
  - {name: due, type: datetime, optional: true, deadline_warn: 3d}
  - {name: unit, type: ref, ref: Catalog.Units, optional: true, auto_single: true, choice_filter: [{field: title, value: x}]}
tabular_sections:
  rows:
    - {name: qty, type: decimal, precision: 15, scale: 3}
    - {name: price, type: decimal, precision: 15, scale: 2}
    - {name: total, type: decimal, precision: 18, scale: 2, formula: "qty * price"}
`
	file := filepath.Join(dir, "documents", "zz_doc.yaml")
	put := func(section string, set map[string]map[string]any) (text, note string) {
		t.Helper()
		write("documents/zz_doc.yaml", doc)
		url := ts.URL + "/api/v1/configurator/fields/document/ZzDoc" + section
		_, b := doJSON(t, http.MethodGet, url, nil)
		fields, _ := b["fields"].([]any)
		if len(fields) == 0 {
			t.Fatalf("GET: %v", b)
		}
		for i, x := range fields {
			f := x.(map[string]any)
			if f["name"] == "due" && f["type"] != "timestamp" {
				t.Errorf("tur nomi muharrir röyxatidagidek emas: %v", f["type"])
			}
			if n := set[f["name"].(string)]; n != nil {
				n["name"] = f["name"]
				fields[i] = n
			}
		}
		resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT %v: %d %v", set, resp.StatusCode, b)
		}
		after, _ := os.ReadFile(file)
		return string(after), b["note"].(string)
	}
	for _, c := range []struct {
		section    string
		set        map[string]map[string]any
		gone, kept string // böş joy bilan ajratilgan kalitlar
	}{
		{"?section=rows", map[string]map[string]any{"total": {"type": "string", "length": 20}}, `"qty`, `"count`},
		{"?section=rows", map[string]map[string]any{"total": {"type": "int"}}, "", `"qty`},
		{"", map[string]map[string]any{"city": {"type": "int"}}, "zz_city", "zz_days"},
		{"", map[string]map[string]any{"days": {"type": "decimal", "precision": 5}}, "zz_days", "zz_city"},
		{"", map[string]map[string]any{"note": {"type": "bool"}}, "required_when", "visible_when readonly_when"},
		{"", map[string]map[string]any{"note": {"type": "int"}}, "", "required_when visible_when readonly_when"},
		{"", map[string]map[string]any{"due": {"type": "datetime"}, "city": {"type": "string", "length": 30}}, "", "deadline_warn zz_city"},
		{"", map[string]map[string]any{"due": {"type": "timestamp"}}, "", "deadline_warn"},
		{"", map[string]map[string]any{"unit": {"type": "ref", "ref": "ChartOfAccounts.Main"}}, "auto_single choice_filter", ""},
		// Yangi maʼlumotnomada ham şunday rekvizit bor - tanlov şarti qoladi; yöq bölsa faqat u ketadi.
		{"", map[string]map[string]any{"unit": {"type": "ref", "ref": "Catalog.ZzTitled"}}, "", "auto_single choice_filter"},
		{"", map[string]map[string]any{"unit": {"type": "ref", "ref": "Catalog.ZzPlain"}}, "choice_filter", "auto_single"},
		// Majburiy maydon şart bilan yaşirilgan (qiymatini formula beradi yoki bayroqça): yangi turda bunday bölmaydi.
		{"", map[string]map[string]any{"calc": {"type": "string", "length": 20}}, `"count empty:`, "not_equals:"},
		{"", map[string]map[string]any{"flag": {"type": "string", "length": 20}}, "not_equals:", `"count empty:`},
	} {
		text, note := put(c.section, c.set)
		for _, k := range strings.Fields(c.gone) {
			if strings.Contains(text, k) {
				t.Errorf("%v: %s qoldi:\n%s", c.set, k, text)
			}
		}
		for _, k := range strings.Fields(c.kept) {
			if !strings.Contains(text, k) {
				t.Errorf("%v: %s yöqoldi:\n%s", c.set, k, text)
			}
		}
		if (c.gone != "") != strings.Contains(note, "olib taşlandi") {
			t.Errorf("%v: javob: %s", c.set, note)
		}
	}
}

// YAML langari (`&nom`, `<<: *nom`): boşqa joydan olingan kalitlar ham maydonniki. Bitta maydonni özgartiriş langarga ulangan
// boşqa maydonlarni özgartirmaydi.
func TestConfiguratorFields_YAMLAnchors(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "documents", "zz_anchor.yaml")
	const doc = `kind: document
name: ZzAnchor
header:
  - &code {name: code, type: string, length: 20, optional: true, pattern: "^[0-9]+$", synonyms: {ru: "Код"}}
  - {<<: *code, name: other}
  - {<<: [*code], name: third, length: 30}
tabular_sections:
  rows:
    - {<<: *code, name: line}
  extra: &cols
    - {name: a, type: string, length: 5, pattern: "^x$"}
  copy: *cols
`
	type field = map[string]any
	put := func(section string, edit func(fields []any) []any) {
		t.Helper()
		if err := os.WriteFile(file, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		url := ts.URL + "/api/v1/configurator/fields/document/ZzAnchor" + section
		_, b := doJSON(t, http.MethodGet, url, nil)
		if b["fields"] == nil {
			t.Fatalf("GET%s: %v", section, b)
		}
		if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": edit(b["fields"].([]any))}); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT%s: %d %v", section, resp.StatusCode, b)
		}
	}
	check := func(what string, want map[string]string) {
		t.Helper()
		reg, err := metadata.LoadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		d := reg.Documents["ZzAnchor"]
		got := map[string]string{}
		add := func(prefix string, list []metadata.FieldDef) {
			for _, f := range list {
				got[prefix+f.Name] = fmt.Sprintf("%s %d %s %s", f.Type, f.Length, f.Pattern, f.Synonyms["ru"])
			}
		}
		add("", d.HeaderFields)
		for sec, cols := range d.TabularSections {
			add(sec+".", cols)
		}
		full := map[string]string{"code": "string 20 ^[0-9]+$ Код", "other": "string 20 ^[0-9]+$ Код", "third": "string 30 ^[0-9]+$ Код",
			"rows.line": "string 20 ^[0-9]+$ Код", "extra.a": "string 5 ^x$ ", "copy.a": "string 5 ^x$ "}
		for k, v := range want {
			full[k] = v
		}
		if fmt.Sprint(got) != fmt.Sprint(full) {
			text, _ := os.ReadFile(file)
			t.Errorf("%s:\n%v\nkutilgan\n%v\n%s", what, got, full, text)
		}
	}
	toInt := func(i int) func([]any) []any {
		return func(l []any) []any {
			l[i] = field{"name": l[i].(field)["name"], "type": "int"}
			return l
		}
	}
	put("", func(l []any) []any { return l })
	check("özgarişsiz", nil)
	if text, _ := os.ReadFile(file); !strings.Contains(string(text), "&code") || strings.Count(string(text), "*code") != 3 {
		t.Errorf("özgarmagan röyxatda langar buzildi:\n%s", text)
	}
	put("", toInt(1))
	check("ulangan maydon", map[string]string{"other": "int 0  Код"})
	put("", toInt(0))
	check("langarning özi", map[string]string{"code": "int 0  Код"})
	put("", func(l []any) []any { return []any{l[2], l[1], l[0]} })
	check("tartib", nil)
	put("?section=rows", toInt(0))
	check("tabel qismi", map[string]string{"rows.line": "int 0  Код"})
	if text, _ := os.ReadFile(file); !strings.Contains(string(text), "&code") {
		t.Errorf("boşqa röyxatdagi langar yöqoldi:\n%s", text)
	}
	put("?section=copy", toInt(0))
	check("nusxa röyxat", map[string]string{"copy.a": "int 0  "})
	put("?section=extra", toInt(0))
	check("asl röyxat", map[string]string{"extra.a": "int 0  "})
	// Tegilmagan maydonning langari va unga ulanganlar joyida qoladi.
	put("", toInt(2))
	check("faqat bittasi", map[string]string{"third": "int 0  Код"})
	if text, _ := os.ReadFile(file); !strings.Contains(string(text), "&code") || strings.Count(string(text), "*code") != 2 {
		t.Errorf("tegilmagan maydonlarning langari uzildi:\n%s", text)
	}
}

// Langarli tugun içidagi boşqa langar (synonyms: &labels) ham yöqolmaydi: unga ulangan maydonlar bor.
func TestConfiguratorFields_NestedAnchors(t *testing.T) {
	const doc = `kind: document
name: ZzNested
header:
  - &base {name: code, type: string, length: 20}
  - {<<: *base, name: other, synonyms: &labels {ru: Код}}
  - {name: third, type: int, synonyms: *labels}
tabular_sections:
  rows:
    - {name: line, type: int, synonyms: *labels}
`
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "documents", "zz_nested.yaml")
	url := ts.URL + "/api/v1/configurator/fields/document/ZzNested"
	for i, name := range []string{"code", "other", "third"} {
		if err := os.WriteFile(file, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		_, b := doJSON(t, http.MethodGet, url, nil)
		fields := b["fields"].([]any)
		fields[i] = map[string]any{"name": name, "type": "string", "length": 33}
		if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", name, resp.StatusCode, b)
		}
		reg, err := metadata.LoadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		d, text := reg.Documents["ZzNested"], readText(t, file)
		for _, f := range append(d.HeaderFields[:3:3], d.TabularSections["rows"]...) {
			if want := map[bool]string{true: "Код"}[f.Name != "code"]; f.Synonyms["ru"] != want {
				t.Errorf("%s özgardi, %s nomi: %q\n%s", name, f.Name, f.Synonyms["ru"], text)
			}
			if (f.Name == name) != (f.Length == 33) {
				t.Errorf("%s özgardi, %s uzunligi: %d\n%s", name, f.Name, f.Length, text)
			}
		}
		if !strings.Contains(text, "&labels") || !strings.Contains(text, "*labels") {
			t.Errorf("%s: umumiy nom langari uzildi:\n%s", name, text)
		}
	}
}

func readText(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Röyxat yoki tabel qismlari hujjatning özida emas, `<<` orqali olingan bölsa ham körinadi; qöşilgan maydon ularni öçirmaydi.
// Böş yozilgan röyxatga (params: null) ham maydon qöşiladi.
func TestConfiguratorFields_InheritedAndEmptyLists(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	for _, c := range []struct{ path, text, url, want string }{
		{"documents/zz_inh.yaml", "kind: document\nname: ZzInh\n<<: {header: [{name: qty, type: int}]}\n", "document/ZzInh", "qty extra"},
		{"documents/zz_inh.yaml", "kind: document\nname: ZzInh\nheader: [{name: h, type: int}]\n<<: {tabular_sections: {rows: [{name: qty, type: int}], more: [{name: m, type: int}]}}\n", "document/ZzInh?section=rows", "qty extra"},
		{"documents/zz_inh.yaml", "kind: document\nname: ZzInh\nheader: [{name: h, type: int}]\ntabular_sections:\n  <<: {rows: [{name: qty, type: int}]}\n  more: [{name: m, type: int}]\n", "document/ZzInh?section=rows", "qty extra"},
		{"documents/zz_inh.yaml", "kind: document\nname: ZzInh\nheader: [{name: h, type: int}]\ntabular_sections: null\n", "document/ZzInh?section=rows", "extra"},
		{"processors/zz_empty.yaml", "kind: processor\nname: ZzEmpty\nparams: null\nscript_inline: log(1)\n", "processor/ZzEmpty", "extra"},
	} {
		file := filepath.Join(dir, filepath.FromSlash(c.path))
		if err := os.WriteFile(file, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		url := ts.URL + "/api/v1/configurator/fields/" + c.url
		names := func() (out []string, all map[string]any) {
			_, b := doJSON(t, http.MethodGet, url, nil)
			list, _ := b["fields"].([]any)
			for _, f := range list {
				out = append(out, f.(map[string]any)["name"].(string))
			}
			return out, b
		}
		before, b := names()
		fields, _ := b["fields"].([]any)
		fields = append(fields, map[string]any{"name": "extra", "type": "int"})
		if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s (%v): %d %v", c.text, before, resp.StatusCode, b)
		}
		after, b := names()
		if got := strings.Join(after, " "); got != c.want {
			t.Errorf("%s\nmaydonlar: %q, kutilgan %q\n%s", c.text, got, c.want, readText(t, file))
		}
		if strings.Contains(c.text, "more") && !strings.Contains(fmt.Sprint(b["sections"]), "more") {
			t.Errorf("boşqa tabel qismi yöqoldi: %v\n%s", b["sections"], readText(t, file))
		}
		if _, err := metadata.LoadDir(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
}

// Boşqa maydonning formulasi şu maydonga tayansa, uning turi özgarmaydi: xato aytiladi, fayl eski holida qoladi. Sxemadagi
// boşqa faylning qoralamasi hisobga olinadi: konstanta turi bilan birga maydon turi ham almaşsa, boğlanişi uzilmaydi.
func TestConfiguratorFields_TypeChangeWholeDraft(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	doc := filepath.Join(dir, "documents", "zz_draft.yaml")
	constants := filepath.Join(dir, "constants", "zz_draft.yaml")
	write := func(file, text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const text = "kind: document\nname: ZzDraft\nheader:\n  - {name: qty, type: int}\n  - {name: total, type: int, formula: \"qty * 2\"}\n  - {name: city, type: string, length: 20, default_constant: zz_draft}\n"
	write(constants, "kind: constants\nconstants:\n  - {name: zz_draft, type: string, length: 20, default: a}\n")
	write(doc, text)
	url := ts.URL + "/api/v1/configurator/fields/document/ZzDraft"
	put := func(i int, f map[string]any) (int, string) {
		t.Helper()
		_, b := doJSON(t, http.MethodGet, url, nil)
		fields, _ := b["fields"].([]any)
		if len(fields) == 0 { // sxema hozir buzuq: ochilgan muharrirdagi röyxat
			fields = []any{map[string]any{"name": "qty", "type": "int"}, map[string]any{"name": "total", "type": "int"}, map[string]any{"name": "city", "type": "string", "length": 20}}
		}
		fields[i] = f
		resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields})
		return resp.StatusCode, fmt.Sprint(b)
	}
	if code, msg := put(0, map[string]any{"name": "qty", "type": "string", "length": 5}); code < 400 || !strings.Contains(msg, "header[1].formula") {
		t.Errorf("boğliq formula: %d %s", code, msg)
	}
	if got := readText(t, doc); got != text {
		t.Errorf("rad etilgan saqlaş faylni özgartirdi:\n%s", got)
	}
	write(constants, "kind: constants\nconstants:\n  - {name: zz_draft, type: int, default: 3}\n")
	if code, msg := put(2, map[string]any{"name": "city", "type": "int"}); code != http.StatusOK || strings.Contains(msg, "olib taşlandi") {
		t.Errorf("konstanta bilan birga: %d %s", code, msg)
	}
	if got := readText(t, doc); !strings.Contains(got, "default_constant: zz_draft") {
		t.Errorf("mos konstanta uzildi:\n%s", got)
	}
}

// Paket şartnomasi yozilgan holat böyiça emas, taklif etilgan maydonlar böyiça tekşiriladi: buzadigan özgariş yozilmaydi
// (aks holda dastur keyingi işga tuşişda oçilmaydi), buzilganini tuzatadigani esa yoziladi.
func TestConfiguratorFields_PackageContract(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	write := func(rel, text string) {
		t.Helper()
		file := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	packages := t.TempDir()
	t.Setenv("IRMOQ_PACKAGES", packages)
	write("app.yaml", "kind: app\npackages: [zz_pack]\n")
	if err := os.MkdirAll(filepath.Join(packages, "zz_pack"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packages, "zz_pack", "package.yaml"),
		[]byte("kind: package\nname: zz_pack\nversion: 1.0.0\ncontract:\n  catalogs: {ZzGoods: [title, code]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const full = "kind: catalog\nname: ZzGoods\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: code, type: string, length: 20}\n"
	write("catalogs/zz_goods.yaml", full)
	url := ts.URL + "/api/v1/configurator/fields/catalog/ZzGoods"
	title := map[string]any{"name": "title", "type": "string", "length": 50}
	code := map[string]any{"name": "code", "type": "string", "length": 20}
	put := func(fields ...any) (int, string) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields})
		return resp.StatusCode, fmt.Sprint(b)
	}
	if status, b := put(title); status == http.StatusOK || !strings.Contains(b, "zz_pack") {
		t.Errorf("paket kutgan maydon öçdi: %d %s", status, b)
	}
	if got := readText(t, filepath.Join(dir, "catalogs", "zz_goods.yaml")); got != full {
		t.Errorf("rad etilgan özgariş yozilgan:\n%s", got)
	}
	if status, b := put(title, code, map[string]any{"name": "extra", "type": "int"}); status != http.StatusOK {
		t.Errorf("şartnomaga mos özgariş: %d %s", status, b)
	}
	write("catalogs/zz_goods.yaml", "kind: catalog\nname: ZzGoods\nattributes:\n  - {name: title, type: string, length: 50}\n")
	if status, b := put(title, code); status != http.StatusOK {
		t.Errorf("yetişmagan maydonni qöşiş: %d %s", status, b)
	}
	if _, err := metadata.LoadDir(dir); err != nil {
		t.Error(err)
	}
	// Saqlanmagan app.yaml ham: paket röyxatdan olib taşlansa, uning şartnomasi söralmaydi, qöşilsa - söraladi.
	write("catalogs/zz_goods.yaml", "kind: catalog\nname: ZzGoods\nattributes:\n  - {name: title, type: string, length: 50}\n")
	check := func(text string) string {
		t.Helper()
		_, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/check", map[string]any{"files": []any{map[string]any{"path": "app.yaml", "content": text}}})
		return fmt.Sprint(b["problems"])
	}
	if got := check("kind: app\n"); strings.Contains(got, "zz_pack") {
		t.Errorf("olib taşlangan paket: %s", got)
	}
	if got := check("kind: app\npackages: [zz_pack]\n"); !strings.Contains(got, "zz_pack") {
		t.Errorf("qöşilgan paket: %s", got)
	}
}

// Diskdagi qiymat buzuq bölsa ham muharrir uni tuzatadi: eski maydonni taniş uçun nomi yetarli.
func TestConfiguratorFields_RepairsBrokenValue(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "catalogs", "zz_broken.yaml")
	url := ts.URL + "/api/v1/configurator/fields/catalog/ZzBroken"
	good := map[string]any{"name": "good", "type": "string", "length": 50}
	for name, c := range map[string]struct {
		line   string
		fields []any
	}{
		"uzunlik":               {`{name: title, id: t1, type: string, length: bogus, multiline: true}`, []any{good, map[string]any{"name": "title", "type": "string", "length": 20}}},
		"uzunlik olib taşlandi": {`{name: title, id: t1, type: int, length: bogus}`, []any{good, map[string]any{"name": "title", "type": "int"}}},
		"qiymatlar":             {`{name: title, id: t1, type: enum, values: {a: 1}}`, []any{good, map[string]any{"name": "title", "type": "enum", "values": []string{"a"}}}},
		"nomsiz qator":          {`just text`, []any{good}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(file, []byte("kind: catalog\nname: ZzBroken\nattributes:\n  - {name: good, type: string, length: 50}\n  - "+c.line+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": c.fields})
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("PUT: %d %v", resp.StatusCode, b)
			}
			got := strings.ReplaceAll(strings.ReplaceAll(readText(t, file), "\n        - ", "["), "\n", " ")
			if c.line != "just text" && !strings.Contains(got, "id: t1") {
				t.Errorf("maydon yangisi bilan almaşdi: %s", got)
			}
			if strings.Contains(got, "bogus") || strings.Contains(got, "a: 1") || strings.Contains(got, "just text") {
				t.Errorf("buzuq qiymat qoldi: %s", got)
			}
			if strings.Contains(c.line, "multiline") && !strings.Contains(got, "multiline") {
				t.Errorf("multiline yöqoldi: %s", got)
			}
		})
	}
}

// Tur almaşişini sinab köriş (yaşirin sozlamalar vaqtinça olib qöyiladi) boşqa maydonning şu sozlamaga ulangan havolasini
// uzib qöymaydi.
func TestConfiguratorFields_TrialKeepsAliases(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "catalogs", "zz_alias.yaml")
	if err := os.WriteFile(file, []byte("kind: catalog\nname: ZzAlias\nattributes:\n  - {name: title, type: string, length: 50}\n"+
		"  - {name: code, type: string, length: 20, optional: &opt true, pattern: \"^[0-9]+$\"}\n  - {name: note, type: string, length: 20, optional: *opt}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/fields/catalog/ZzAlias", map[string]any{"fields": []any{
		map[string]any{"name": "title", "type": "string", "length": 50}, map[string]any{"name": "code", "type": "int"},
		map[string]any{"name": "note", "type": "string", "length": 20},
	}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	if got := readText(t, file); !strings.Contains(got, "&opt true") || !strings.Contains(got, "*opt") || strings.Contains(got, "pattern") {
		t.Errorf("havola uzildi:\n%s", got)
	}
}

// Ikki kişi bir vaqtda saqlasa ham har biri boşqasi yozgan sxema bilan tekşiriladi: biri B.sku ga tayanadigan havola, ikkinçisi
// B.sku ni öçiriş - alohida ikkalasi ham töğri, birga esa dastur keyingi işga tuşişda oçilmasdi.
func TestConfiguratorFields_ConcurrentSaves(t *testing.T) {
	var srv *Server
	ts, dir := testConfiguratorServerWith(t, func(s *Server) { srv = s })
	for name, attrs := range map[string]string{
		"ZzB": "  - {name: title, type: string, length: 50}\n  - {name: sku, type: string, length: 20}\n",
		"ZzC": "  - {name: title, type: string, length: 50}\n  - {name: sku, type: string, length: 20}\n",
		"ZzA": "  - {name: title, type: string, length: 50}\n  - {name: item, type: ref, ref: Catalog.ZzC, optional: true, choice_filter: [{field: sku, value: x}]}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "catalogs", name+".yaml"), []byte("kind: catalog\nname: "+name+"\nattributes:\n"+attrs), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	title := map[string]any{"name": "title", "type": "string", "length": 50}
	codes := make(chan int, 2)
	put := func(name string, fields ...any) {
		resp, _ := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/fields/catalog/"+name, map[string]any{"fields": fields})
		codes <- resp.StatusCode
	}
	srv.schemaMu.Lock()
	go put("ZzA", title, map[string]any{"name": "item", "type": "ref", "ref": "Catalog.ZzB"})
	go put("ZzB", title)
	select {
	case <-codes:
		t.Error("sxema band payt saqlaş navbatda turmadi")
		codes <- 0
	case <-time.After(300 * time.Millisecond):
	}
	srv.schemaMu.Unlock()
	if a, b := <-codes, <-codes; a != http.StatusOK && b != http.StatusOK {
		t.Errorf("javoblar: %d %d, kutilgani - birinçisi yoziladi", a, b)
	}
	if _, err := metadata.LoadDir(dir); err != nil {
		t.Error(err)
	}
}

// stuckWriter - javobni olmay turgan mijoz: yoziş `go` yopilguncha qaytmaydi.
type stuckWriter struct {
	*httptest.ResponseRecorder
	stuck, go_ chan struct{}
	once       sync.Once
}

func (w *stuckWriter) Write(b []byte) (int, error) {
	w.once.Do(func() { close(w.stuck) })
	<-w.go_
	return w.ResponseRecorder.Write(b)
}

// Javobni sekin olayotgan mijoz navbatni uşlab turmaydi: uning özgarişi yozilgan, boşqalar davom etadi. Javobning özi
// (kodi, sarlavhasi, xabarlari) özgarmaydi.
func TestSchemaWrite_SlowReaderFreesQueue(t *testing.T) {
	srv := NewServer(nil, nil)
	h := srv.schemaWrite(func(w http.ResponseWriter, r *http.Request) {
		addUserMessages(r.Context(), []string{"xabar"})
		w.Header().Set("X-Sinov", "bor")
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
	})
	slow := &stuckWriter{ResponseRecorder: httptest.NewRecorder(), stuck: make(chan struct{}), go_: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h(slow, httptest.NewRequest(http.MethodPut, "/", strings.NewReader("{}")))
	}()
	<-slow.stuck
	if srv.schemaMu.TryLock() {
		srv.schemaMu.Unlock()
	} else {
		t.Error("javob yuborilayotganda navbat band")
	}
	close(slow.go_)
	<-done
	if slow.Code != http.StatusAccepted || slow.Header().Get("X-Sinov") != "bor" || slow.Header().Get(userMessagesHeader) == "" || !strings.Contains(slow.Body.String(), `"ok":true`) {
		t.Errorf("javob özgardi: %d %v %s", slow.Code, slow.Header(), slow.Body)
	}
}

// Sxema fayllarini yozadigan yoki qayta yuklaydigan har bir marşrut bitta navbatda (schemaWrite). Yangisi qöşilsa şu yerda yoki
// navbatda böladi.
func TestConfigurator_WritersAreSerialized(t *testing.T) {
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]bool{
		"POST configurator/pack": true, "POST configurator/format": true, "POST configurator/query": true, "POST configurator/ai": true,
		"POST configurator/check": true, "POST configurator/tests/{name}/run": true, "POST configurator/journals/{name}/preview": true,
		"POST configurator/reports/{name}/preview": true,
		"POST configurator/debug":                  true, "POST configurator/debug/{sid}/command": true, "POST configurator/debug/{sid}/eval": true,
		"POST configurator/print-layout/{kind}/{name}": true, "POST configurator/print-preview/{kind}/{name}/{id}": true,
	}
	routes := regexp.MustCompile(`"(POST|PUT|DELETE) /api/v1/((?:configurator|ext-files|bi/objects/\{kind\}/\{name\}/publish)[^"]*)", s\.(\w+)\(`).FindAllStringSubmatch(string(src), -1)
	if len(routes) < 35 {
		t.Fatalf("marşrutlar topilmadi: %d", len(routes))
	}
	for _, m := range routes {
		if name := m[1] + " " + m[2]; (m[3] == "schemaWrite") == reads[name] {
			t.Errorf("%s: %s", name, m[3])
		}
	}
}

// Röyxat örnida matn turgan fayl ham (attributes: bogus) muharrirdan tuzatiladi.
func TestConfiguratorFields_RepairsBrokenList(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	title := map[string]any{"name": "title", "type": "string", "length": 20}
	for _, c := range []struct {
		path, text, url string
		fields          []any
	}{
		{"catalogs/zz_list.yaml", "kind: catalog\nname: ZzList\nattributes: bogus\n", "catalog/ZzList", []any{title}},
		{"documents/zz_list.yaml", "kind: document\nname: ZzList\nheader: [{name: h, type: int}]\ntabular_sections: {rows: {a: 1}}\n", "document/ZzList?section=rows", []any{title}},
		{"processors/zz_list.yaml", "kind: processor\nname: ZzList\nparams: bogus\nscript_inline: log(1)\n", "processor/ZzList", []any{}},
	} {
		file := filepath.Join(dir, filepath.FromSlash(c.path))
		if err := os.WriteFile(file, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		url := ts.URL + "/api/v1/configurator/fields/" + c.url
		resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": c.fields})
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: %d %v", c.url, resp.StatusCode, b)
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if _, err := metadata.LoadDir(dir); err != nil {
			t.Errorf("%s: %v\n%s", c.url, err, readText(t, file))
		}
	}
}

// Maydonning öz kaliti özgarsa `<<` orqali olingan sozlamalari meros bölib qolaveradi. Meros qiymatning özi olib taşlansa yoki
// yangi turga töğri kelmasa - maydon langardan ajraladi.
func TestConfiguratorFields_KeepsMerge(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "catalogs", "zz_merge.yaml")
	const head = "kind: catalog\nname: ZzMerge\nattributes:\n  - {name: title, type: string, length: 50}\n"
	const all = "  - &base {name: base, type: string, length: 20, optional: true, pattern: \"^[0-9]+$\"}\n  - {<<: *base, name: note, length: 30}\n"
	const some = "  - &base {name: base, type: int, optional: true}\n  - {<<: *base, name: note, type: string, length: 30, pattern: \"^[0-9]+$\"}\n"
	const both = "  - &base {name: base, type: string, length: 20, optional: true, pattern: \"^[a-z]+$\"}\n  - {<<: *base, name: note, length: 30, pattern: \"^[0-9]+$\"}\n"
	str, num := map[string]any{"name": "base", "type": "string", "length": 20}, map[string]any{"name": "base", "type": "int"}
	url := ts.URL + "/api/v1/configurator/fields/catalog/ZzMerge"
	for _, c := range []struct {
		what  string
		doc   string
		base  map[string]any
		note  map[string]any
		merge bool
		want  string
	}{
		{"öz uzunligi", all, str, map[string]any{"type": "string", "length": 40}, true, "string 40 ^[0-9]+$"},
		{"meros turi, öz uzunligisiz", all, str, map[string]any{"type": "int"}, false, "int 0 "},
		{"meros uzunlik olib taşlandi", all, str, map[string]any{"type": "string"}, false, "string 0 ^[0-9]+$"},
		{"meros uzunlik qaytdi", all, str, map[string]any{"type": "string", "length": 20}, true, "string 20 ^[0-9]+$"},
		{"yangi turga faqat öz sozlamasi töğri kelmadi", some, num, map[string]any{"type": "decimal", "precision": 10, "scale": 2}, true, "decimal 0 "},
		{"öz sozlamasi tagida merosi ham bor", both, str, map[string]any{"type": "int"}, false, "int 0 "},
	} {
		if err := os.WriteFile(file, []byte(head+c.doc), 0o644); err != nil {
			t.Fatal(err)
		}
		c.note["name"] = "note"
		resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": []any{map[string]any{"name": "title", "type": "string", "length": 50}, c.base, c.note}})
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: %d %v", c.what, resp.StatusCode, b)
			continue
		}
		reg, err := metadata.LoadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		f, text := reg.Catalogs["ZzMerge"].Attributes[2], readText(t, file)
		if got := fmt.Sprintf("%s %d %s", f.Type, f.Length, f.Pattern); got != c.want || !f.Optional {
			t.Errorf("%s: %s (optional %v), kutilgan %s\n%s", c.what, got, f.Optional, c.want, text)
		}
		if strings.Contains(text, "<<: *base") != c.merge {
			t.Errorf("%s: meros %v kutilgan\n%s", c.what, c.merge, text)
		}
	}
}
