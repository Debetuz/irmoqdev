package metadata

import (
	_ "embed"
	"fmt"
	"io/fs"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"github.com/Debetuz/irmoqdev/version"
	"gopkg.in/yaml.v3"
)

// Konfiguratsiya va platforma versiyasi mosligi (2026-12-22). Hodisa: GishtZavod 1.2.0 jurnallarida 0.55 da
// qöşilgan `where:` bor edi, app.yaml'da esa min_platform "0.48" turardi. 0.54 da u "field where not found in type
// metadata.rawJournal" degan xato bilan oçilmadi - foydalanuvçi platformani yangilaş kerakligini bilmadi.
//
//  1. newerPlatformError: min_platform fayllar töliq öqilişidan OLDIN tekşiriladi - bitta aniq xabar çiqadi,
//     yangi kalitlar haqidagi önlab xato emas.
//  2. platformHint: min_platform past yozilgan bölsa ham nomaʼlum kalit yoki kind xatosi yoniga sabab qöşiladi.
//  3. NeededPlatform: işlatilgan kalitlar va skriptdagi yangi nomlar (scriptNames) talab qiladigan eng past versiya;
//     `irmoq check` min_platform undan past bölsa ogohlantiradi (xato manbasida tuzatiladi).

// newerPlatformError - app.yaml / app_edition / package.yaml joriy IRMOQ'dan yangisini talab qilsa xato, aks holda nil.
// Fayl ataylab yumşoq öqiladi: undagi boşqa kalitlar şu platformaga nomaʼlum bölişi mumkin.
func newerPlatformError(file string, data []byte) *SchemaError {
	var head struct {
		Kind        string `yaml:"kind"`
		Name        string `yaml:"name"`
		MinPlatform string `yaml:"min_platform"`
	}
	if yaml.Unmarshal(data, &head) != nil || !appVersionRe.MatchString(head.MinPlatform) || version.Compare(version.Version, head.MinPlatform) >= 0 {
		return nil
	}
	what := "bu konfiguratsiya"
	switch head.Kind {
	case "app", "app_edition":
	case "package":
		what = "paket " + head.Name
	default:
		return nil
	}
	return &SchemaError{File: file, Path: "min_platform", Msg: fmt.Sprintf("%s IRMOQ %s yoki yangiroq platformani talab qiladi, joriy platforma %s - platformani yangilang", what, head.MinPlatform, version.Version)}
}

func checkNewerPlatform(fsys fs.FS, files []schemaFile) error {
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f.full)
		if err != nil {
			continue // öqiş xatosini Parse bosqiçi beradi
		}
		if e := newerPlatformError(f.rel, data); e != nil {
			return SchemaErrors{*e}
		}
	}
	return nil
}

const (
	unknownKeyMsg  = "noma'lum kalit"
	unknownKindMsg = "noma'lum kind"
)

var yamlUnknownRe = regexp.MustCompile(`line (\d+): field (\S+) not found in type \S+`)

// platformHint - nomaʼlum kalit yoki kind bölsa, xatolar boşiga mumkin bölgan sababni qöşadi.
func platformHint(es SchemaErrors) SchemaErrors {
	for _, e := range es {
		if strings.Contains(e.Msg, unknownKeyMsg) || strings.HasPrefix(e.Msg, unknownKindMsg) {
			return append(SchemaErrors{{Msg: fmt.Sprintf("noma'lum kalit yoki kind topildi: yozuvi töğri bölsa, konfiguratsiya joriy IRMOQ %s dan yangiroq platforma uçun yozilgan - platformani yangilang", version.Version)}}, es...)
		}
	}
	return es
}

// ---------------------------------------------------------------------------
// Işlatilgan kalitlar talab qiladigan versiya
// ---------------------------------------------------------------------------

// schemaKeysTxt - har YAML kaliti (xom struct nomi va kalit) qaysi versiyada paydo bölgani; git teglaridan olingan.
// Nomsiz içki struct kaliti tutaşgan yöl bilan ("rawApp.backup.every"). Kalit eski, lekin qiymati yangi bölsa -
// "kalit=qiymat" qatori ("rawRolePerms.documents=post_only"). Yangi kalit yoki rol amali qöşilganda qator qöşiş şart -
// TestSchemaKeys_Complete, TestSchemaKeys_RoleActions.
//
//go:embed schema_keys.txt
var schemaKeysTxt string

var schemaKeys = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(schemaKeysTxt, "\n") {
		if p := strings.Fields(l); len(p) == 2 {
			out[p[0]] = p[1]
		}
	}
	return out
})

// PlatformNeed - konfiguratsiya işlatgan eng yangi kalit va u paydo bölgan versiya.
type PlatformNeed struct {
	Version string // "0.55.0"; böş - aniqlanmagan
	Key     string // "where"
	File    string
}

func (n *PlatformNeed) scan(file string, data []byte, out any) {
	var doc yaml.Node
	if n == nil || yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return
	}
	n.walk(file, "", doc.Content[0], reflect.TypeOf(out))
}

// nodeShapes - qiymati qölda oçiladigan (yaml.Node yoki UnmarshalYAML) kalitlarning xarita körinişi.
var nodeShapes = map[string]reflect.Type{
	"rawJournal.columns":  reflect.TypeOf([]rawJournalColumnMap(nil)),
	"rawOneCSync.fields":  reflect.TypeOf(map[string]rawOneCFieldMap(nil)),
	"rawDataset.measures": reflect.TypeOf(map[string]rawMeasure(nil)),
}

// scriptNames - skriptda işlatiladigan, yangi versiyada qöşilgan nomlar. YAML kaliti emas, şuning uçun schema_keys.txt da
// yöq: eski platformada konfiguratsiya oçiladi, skript esa işlayotganda yiqiladi. Yangi nom qöşilganda qator qöşiladi.
var scriptNames = []struct {
	name, version string
	re            *regexp.Regexp
	with, unless  *regexp.Regexp // skriptda bu ham bölsa / bölmasa (nil - şartsiz)
}{
	{name: "reject({til: matn})", version: "0.71.0", re: regexp.MustCompile(`\b(reject|user_message|ask)\s*\(\s*\{`)},
	// message - bot xabari; skript şu nomda öz özgaruvçisini oçgan bölsa, u boşqa narsa.
	{name: "message.lang", version: "0.70.0", re: regexp.MustCompile(`\bmessage\s*\.\s*lang(uages|_buttons)?\b`), unless: regexp.MustCompile(`\bmessage\s*:=`)},
	{name: "xabar {text: {til: matn}}", version: "0.70.0", re: regexp.MustCompile(`\b(text|contact_button)\s*:\s*\{`),
		with: regexp.MustCompile(`\breply\s*\(|\btelegram\s*\.\s*(send|broadcast)\b`)},
	{name: "stop_timer", version: "0.67.0", re: regexp.MustCompile(`\bstop_timer\b`)},
	{name: "query.privileged", version: "0.61.0", re: regexp.MustCompile(`\bquery\s*\.\s*privileged\b`)},
}

// scriptValues - qiymati Tengo matni bölgan kalitlar. `script:` köp joyda fayl yöli (faylning özini yuklovçi beradi),
// forma buyruği va çop maketida esa matn. Boşqa qiymatlar (tarjima, izoh) skript emas.
var scriptValues = map[string]bool{
	"rawAccountMapping.script_inline":    true,
	"rawBasedOn.script_inline":           true,
	"rawCalculationType.script_inline":   true,
	"rawCatalog.before_delete":           true,
	"rawCatalog.before_write":            true,
	"rawDocument.before_delete":          true,
	"rawDocument.before_unpost":          true,
	"rawDocument.before_write":           true,
	"rawDocument.on_change":              true,
	"rawDocument.on_open":                true,
	"rawDocument.post_question":          true,
	"rawDocument.script_inline":          true,
	"rawDocumentExtension.script_inline": true,
	"rawFormCommand.script":              true,
	"rawHTTPHandler.script_inline":       true,
	"rawLayout.script":                   true,
	"rawPostExternal.finish":             true,
	"rawPostExternal.prepare":            true,
	"rawProcessor.script_inline":         true,
}

// scriptNoise - izoh va matn literallari: ulardagi nom işlatilgan hisoblanmaydi.
var scriptNoise = regexp.MustCompile("(?s)//[^\n]*|/\\*.*?\\*/|\"(?:\\\\.|[^\"\\\\\n])*\"|`[^`]*`")

// scriptIndex - `message["lang"]` ham `message.lang` bilan bir narsa.
var scriptIndex = regexp.MustCompile(`\[\s*"([A-Za-z_]\w*)"\s*\]`)

// scriptCode - solişturiş uçun skript matni: izoh va matn literallarisiz, indeksdagi nom nuqta bilan.
func scriptCode(src string) string {
	src = scriptNoise.ReplaceAllStringFunc(src, func(m string) string {
		if m[0] == '/' {
			return " "
		}
		return m
	})
	return scriptNoise.ReplaceAllString(scriptIndex.ReplaceAllString(src, ".$1"), " ")
}

// scanScript - bitta skript matni (YAML qiymati yoki .tengo fayli).
func (n *PlatformNeed) scanScript(file, src string) {
	if n == nil {
		return
	}
	clean := ""
	for _, s := range scriptNames {
		_, last, ok := strings.Cut(s.name, ".")
		if ok && !strings.Contains(src, last) {
			continue
		}
		if clean == "" {
			clean = scriptCode(src)
		}
		if s.with != nil && !s.with.MatchString(clean) || s.unless != nil && s.unless.MatchString(clean) {
			continue
		}
		if s.re.MatchString(clean) && version.Compare(s.version, n.Version) > 0 {
			*n = PlatformNeed{Version: s.version, Key: s.name, File: file}
		}
	}
}

// need - key (yoki "key=qiymat") hozirgidan yangiroq versiyada paydo bölgan bölsa, eslab qolinadi.
func (n *PlatformNeed) need(file, key, name string) {
	if v := schemaKeys()[key]; v != "" && version.Compare(v, n.Version) > 0 {
		*n = PlatformNeed{Version: v, Key: name, File: file}
	}
}

// walk - path: şu tugun turgan kalit ("rawRolePerms.documents"), ildizda böş.
func (n *PlatformNeed) walk(file, path string, node *yaml.Node, t reflect.Type) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	switch {
	case node.Kind == yaml.ScalarNode:
		n.need(file, path+"="+node.Value, node.Value)
		if scriptValues[path] {
			n.scanScript(file, node.Value)
		}
	case t.Kind() == reflect.Slice && node.Kind == yaml.SequenceNode:
		for _, c := range node.Content {
			n.walk(file, path, c, t.Elem())
		}
	case t.Kind() == reflect.Slice && node.Kind == yaml.MappingNode: // bitta element röyxatsiz yozilgan (`drill: {...}`)
		n.walk(file, path, node, t.Elem())
	case t.Kind() == reflect.Map && node.Kind == yaml.MappingNode:
		eachYAMLPair(node, func(_ string, v *yaml.Node) { n.walk(file, path, v, t.Elem()) })
	case t.Kind() == reflect.Struct && node.Kind == yaml.MappingNode:
		eachYAMLPair(node, func(key string, v *yaml.Node) {
			owner, ft, ok := yamlField(t, key)
			if !ok {
				return
			}
			if owner == "" { // nomsiz içki struct
				owner = path
			}
			full := owner + "." + key
			if s, ok := nodeShapes[full]; ok {
				ft = s
			}
			n.need(file, full, key)
			if full == "rawDocument.indexes" {
				n.needIndexFields(file, v)
			}
			n.walk(file, full, v, ft)
		})
	}
}

// needIndexFields - hujjat indeksidagi sana va jadval qismi maydoni ("rows.item") kalitdan yangiroq (O171). Maʼlumotnomada `date`
// oddiy rekvizit nomi bölişi mumkin, şuning uçun faqat hujjatda tekşiriladi.
func (n *PlatformNeed) needIndexFields(file string, node *yaml.Node) {
	if node.Kind == yaml.ScalarNode && (node.Value == DocumentDateColumn || strings.Contains(node.Value, ".")) {
		n.need(file, "rawDocument.indexes=date", "indexes: "+node.Value)
	}
	for _, c := range node.Content {
		n.needIndexFields(file, c)
	}
}

// yamlField - kalitga mos maydon (`,inline` ichidagisi ham): uni eʼlon qilgan struct nomi (nomsizda böş) va maydon turi.
func yamlField(t reflect.Type, key string) (string, reflect.Type, bool) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if strings.Contains(opts, "inline") {
			if owner, ft, ok := yamlField(f.Type, key); ok {
				return owner, ft, true
			}
			continue
		}
		if name == key && name != "" {
			return t.Name(), f.Type, true
		}
	}
	return "", nil, false
}
