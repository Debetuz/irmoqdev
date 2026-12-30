package metadata

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// Sinovda topilgan "jim qabul qilinadigan" qiymatlar (0.60.4): C-F38, F39, F40, F41, F42, F43, F44, F46, F48, F49.

func strictFS(files map[string]string) fstest.MapFS {
	fsys := minimalFS()
	for k, v := range files {
		fsys[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return fsys
}

func strictField(line string) map[string]string {
	return map[string]string{"catalogs/items.yaml": "kind: catalog\nname: Items\nattributes:\n  - {name: code, type: string, length: 20}\n  - " + line + "\n"}
}

func strictConst(line string) map[string]string {
	return map[string]string{"constants.yaml": "kind: constants\nconstants:\n  - " + line + "\n"}
}

// O11: `<<` bilan qöşilgan kasr ham oddiy yozuvdagidek xato; ustun kalit bekor qilgan qiymat esa tekşirilmaydi.
func TestStrictValues_MergedInt(t *testing.T) {
	const bad = "\"length\" butun son bölişi kerak: 5.5"
	numbering := func(body string) map[string]string {
		return map[string]string{"documents/y.yaml": "kind: document\nname: Y\nheader:\n  - {name: note, type: string, length: 20}\nnumbering:\n  prefix: A\n" + body}
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string // böş - xatosiz
		value int
	}{
		{"xarita", strictField("{name: a, type: string, <<: {length: 5.5}}"), "5-qator: " + bad, 0},
		{"röyxat, birinçisi kasr", strictField("{name: a, type: string, <<: [{length: 5.5}, {length: 7}]}"), "5-qator: " + bad, 0},
		{"içma-iç", strictField("{name: a, type: string, <<: {<<: {length: 5.5}}}"), "5-qator: " + bad, 0},
		{"langar", strictField("&f {name: a, type: string, length: 5.5}\n  - {<<: *f, name: b}"), "5-qator: " + bad, 0},
		{"boşqa böğin", numbering("  <<:\n    length: 5.5\n"), "8-qator: " + bad, 0},
		{"oçiq kalit keyin", strictField("{name: a, type: string, <<: {length: 5.5}, length: 9}"), "", 9},
		{"oçiq kalit oldin", strictField("{name: a, type: string, length: 9, <<: {length: 5.5}}"), "", 9},
		{"röyxat, birinçisi butun", strictField("{name: a, type: string, <<: [{length: 7}, {length: 5.5}]}"), "", 7},
		{"içma-iç, yaqini butun", strictField("{name: a, type: string, <<: {<<: {length: 5.5}, length: 7}}"), "", 7},
		{"butun qiymatli kasr yozuvi", strictField("{name: a, type: string, <<: {length: 5.0}}"), "", 5},
		{"özini özi qöşgan langar", strictField("&f {name: a, type: string, length: 5, <<: *f}"), "contains itself", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			reg, err := loadFiles(c.files)
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("%v, kutilgan %q", err, c.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			at := reg.Catalogs["Items"].Attributes
			if n := at[len(at)-1].Length; n != c.value {
				t.Errorf("length = %d, kutilgan %d", n, c.value)
			}
		})
	}
}

func TestStrictValues(t *testing.T) {
	doc := func(section string) map[string]string {
		return map[string]string{"documents/y.yaml": "kind: document\nname: Y\nheader:\n  - {name: note, type: string, length: 20}\ntabular_sections:\n  " + section + ":\n    - {name: n, type: int}\n"}
	}
	sub := func(body string) map[string]string {
		return map[string]string{"subsystems/s.yaml": "kind: subsystem\nname: S\ngroups:\n  - name: a\n    items: [Catalog.Items, Document.X]\n" + body}
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string // böş - xato bölmasligi kerak
	}{
		{"uzunlik juda katta", strictField("{name: a, type: string, length: 2000000000}"), "length juda katta"},
		{"uzunlik çegarada", strictField("{name: a, type: string, length: 10485760}"), ""},
		{"PostgreSQL tizim ustuni", strictField("{name: ctid, type: int}"), "tizim ustuni"},
		{"PostgreSQL tizim ustuni 2", strictField("{name: XMin, type: int}"), "tizim ustuni"},
		{"kasr uzunlik", strictField("{name: a, type: string, length: 5.5}"), "5-qator: \"length\" butun son bölişi kerak"},
		{"butun qiymatli kasr yozuvi", strictField("{name: a, type: string, length: 5.0}"), ""},
		{"kasr raqam uzunligi", map[string]string{"documents/y.yaml": "kind: document\nname: Y\nheader:\n  - {name: note, type: string, length: 20}\nnumbering:\n  prefix: A\n  length: 6.7\n"}, "7-qator: \"length\" butun son bölişi kerak"},
		{"langar yarim", strictField(`{name: a, type: string, length: 9, pattern: "^a|b$"}`), "har bir variant"},
		{"langar köp qatorli", strictField(`{name: a, type: string, length: 9, pattern: "(?m)^a$"}`), "har bir variant"},
		{"langar töliq", strictField(`{name: a, type: string, length: 9, pattern: "^(a|b)$"}`), ""},
		{"langar har variantda", strictField(`{name: a, type: string, length: 9, pattern: "^a$|^b$"}`), ""},
		{"bölim nomi notify", doc("notify"), "to'qnashadi"},
		{"bölim nomi link", doc("link"), "to'qnashadi"},
		{"bölim nomi outbox", doc("outbox"), "to'qnashadi"},
		{"bölim nomi allocate", doc("allocate"), "to'qnashadi"},
		{"bölim nomi rows", doc("rows"), ""},
		{"konstanta uzun matn", strictConst(`{name: a, type: string, length: 3, default: "abcd"}`), "juda uzun"},
		{"konstanta matn", strictConst(`{name: a, type: string, length: 3, default: "abc"}`), ""},
		{"konstanta format", strictConst(`{name: a, type: string, length: 9, pattern: "^[0-9]+$", default: "abc"}`), "formatga mos emas"},
		{"konstanta kasr xonasi", strictConst(`{name: a, type: decimal, precision: 5, scale: 2, default: "1.234"}`), "kasr xonasi"},
		{"konstanta sigʼmaydi", strictConst(`{name: a, type: decimal, precision: 5, scale: 2, default: "1234"}`), "sig'maydi"},
		{"konstanta son", strictConst(`{name: a, type: decimal, precision: 5, scale: 2, default: "123.450"}`), ""},
		{"ega aylanasi", map[string]string{
			"catalogs/a.yaml": "kind: catalog\nname: A\nowner: B\nattributes:\n  - {name: t, type: string, length: 9}\n",
			"catalogs/b.yaml": "kind: catalog\nname: B\nowner: C\nattributes:\n  - {name: t, type: string, length: 9}\n",
			"catalogs/c.yaml": "kind: catalog\nname: C\nowner: A\nattributes:\n  - {name: t, type: string, length: 9}\n"}, "A -> B -> C -> A"},
		{"ega zanjiri", map[string]string{
			"catalogs/a.yaml": "kind: catalog\nname: A\nowner: B\nattributes:\n  - {name: t, type: string, length: 9}\n",
			"catalogs/b.yaml": "kind: catalog\nname: B\nowner: Items\nattributes:\n  - {name: t, type: string, length: 9}\n"}, ""},
		{"takror band", sub("  - name: b\n    items: [Document.X, Document.X]\n"), "\"Document.X\" takrorlangan"},
		{"takror muhim band", sub("important: [Catalog.Items, Catalog.Items]\n"), "\"Catalog.Items\" takrorlangan"},
		{"boşqa guruhda ham", sub("  - name: b\n    items: [Document.X]\nimportant: [Catalog.Items]\n"), ""},
		{"nomaʼlum kind", map[string]string{"z.yaml": "kind: zzz\nname: Z\n"}, "journal | "},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadFS(strictFS(c.files), ".")
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("xato kutilmagan: %v", err)
			case c.want != "" && err == nil:
				t.Fatalf("xato kutilgan: %q", c.want)
			case c.want != "" && !strings.Contains(err.Error(), c.want):
				t.Fatalf("kutilgan %q, olindi: %v", c.want, err)
			}
		})
	}
}

// Röyxat LoadFS'dagi switch bilan bir xil bölsin: yangi tur qöşilsa xabar ham yangilanadi.
func TestKnownKindsMatchLoader(t *testing.T) {
	src, err := os.ReadFile("loader.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	from := strings.Index(text, "switch kind {")
	to := strings.Index(text, "unknownKindMsg+")
	if from < 0 || to < from {
		t.Fatal("LoadFS switch topilmadi")
	}
	listed := map[string]bool{}
	for _, k := range knownKinds {
		listed[k] = true
	}
	n := 0
	for _, m := range regexp.MustCompile(`(?m)^\t\tcase (".+"):`).FindAllStringSubmatch(text[from:to], -1) {
		for _, q := range strings.Split(m[1], ", ") {
			k := strings.Trim(q, `"`)
			if k == "" {
				continue
			}
			n++
			if !listed[k] {
				t.Errorf("%q knownKinds röyxatida yöq", k)
			}
		}
	}
	if n != len(knownKinds) {
		t.Errorf("switch'da %d tur, röyxatda %d", n, len(knownKinds))
	}
}

func TestPackageSynonyms(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) {
		if err := os.WriteFile(dir+"/package.yaml", []byte("kind: package\nname: p\nversion: 1.0.0\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("synonyms: {ru: \"Касса\", uz-Latn: \"Kassa\"}\n")
	p, err := findManifest(dir)
	if err != nil || p.Synonyms.Get("ru") != "Касса" {
		t.Fatalf("sinonim öqilmadi: %+v %v", p, err)
	}
	write("synonyms: {ru: \"\"}\n")
	if _, err = findManifest(dir); err == nil {
		t.Fatal("böş sinonim rad etilişi kerak")
	}
}

func TestYAMLMessagesAreTranslated(t *testing.T) {
	head := "kind: catalog\nname: Items\n"
	for body, want := range map[string]string{
		"attributes:\n  - {name: code, type: string, length: abc}\n": "4-qator: \"abc\" - butun son kerak",
		"attributes: abc\n":          "3-qator: \"abc\" - röyxat kerak",
		"attributes: {a: 1}\n":       "röyxat kerak",
		"history: maybe\n":           "\"maybe\" - true yoki false kerak",
		"name: B\n":                  "3-qator: \"name\" kaliti takrorlangan (avval 2-qatorda)",
		"history: true: false\n":     "3-qator: ikki nuqta",
		"attributes:\n\t- name: a\n": "tabulyatsiya",
	} {
		_, err := LoadFS(strictFS(map[string]string{"catalogs/items.yaml": head + body}), ".")
		if err == nil {
			t.Errorf("%q: xato kutilgan", body)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, want) {
			t.Errorf("%q: kutilgan %q, olindi %v", body, want, msg)
		}
		for _, raw := range []string{"cannot unmarshal", "!!str", "metadata.raw", "mapping", "yaml: line", "found character"} {
			if strings.Contains(msg, raw) {
				t.Errorf("%q: xom inglizça matn qoldi (%s): %v", body, raw, msg)
			}
		}
	}
}

func findManifest(dir string) (*PackageInfo, error) {
	data, err := os.ReadFile(dir + "/package.yaml")
	if err != nil {
		return nil, err
	}
	return parsePackageManifest("p", dir, data)
}
