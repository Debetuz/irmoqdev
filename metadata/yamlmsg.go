package metadata

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// yaml.v3 xabarlari inglizça va içki Go nomlari bilan ("cannot unmarshal !!str `abc` into metadata.rawField").
// Konfiguratsiya yozuvçi ularni körmasin: qator raqami saqlanib, sababi oddiy tilda beriladi (C-F37).
var (
	yamlTypeRe = regexp.MustCompile("line (\\d+): cannot unmarshal (!!\\w+)(?: `([^`]*)`)? into (\\S+)")
	yamlDupRe  = regexp.MustCompile(`line (\d+): mapping key "([^"]*)" already defined at line (\d+)`)
	yamlLineRe = regexp.MustCompile(`^(?:yaml: )?line (\d+): `)
)

var yamlSyntaxMsgs = []struct{ raw, msg string }{
	{"mapping values are not allowed in this context", "ikki nuqta (:) bu yerda ortiqça - qiymatni qöştirnoqqa oling yoki qatorni böling"},
	{"mapping keys are not allowed in this context", "bu yerda kalit yozib bölmaydi - çekinişni (qator boşidagi böş joylar) tekşiring"},
	{"block sequence entries are not allowed in this context", "\"- \" bilan boşlangan röyxat bandi bu yerda mumkin emas - uni yangi qatordan yozing"},
	{"found character that cannot start any token", "qiymat bu belgi bilan boşlanmaydi (tabulyatsiya, @, ` yoki %) - tabulyatsiya örniga böş joy qöying, qiymatni qöştirnoqqa oling"},
	{"found a tab character", "çekinişda tabulyatsiya bor - örniga böş joy qöying"},
	{"could not find expected ':'", "kalitdan keyin ikki nuqta (:) yöq"},
	{"did not find expected key", "çekiniş notöğri yoki qator boşida ortiqça belgi bor"},
	{"did not find expected '-' indicator", "röyxat bandi \"- \" bilan boşlanişi va bir xil çekinişda turişi kerak"},
	{"did not find expected ',' or ']'", "[...] röyxatida vergul yoki yopuvçi ] yetişmaydi"},
	{"did not find expected ',' or '}'", "{...} yozuvida vergul yoki yopuvçi } yetişmaydi"},
	{"did not find expected node content", "qiymat örnida ortiqça belgi bor"},
	{"did not find expected comment or line break", "qiymatdan keyin ortiqça belgi bor"},
	{"did not find expected alphabetic or numeric character", "* yoki & belgisidan keyin nom yöq - oddiy matn bölsa qöştirnoqqa oling"},
	{"found unexpected end of stream", "qöştirnoq yopilmagan"},
	{"found unexpected document indicator", "qöştirnoq yopilmagan (matn içida --- uçradi)"},
	{"found unknown escape character", "qöştirnoq içida notöğri \\ belgisi - \\\\ deb yozing yoki bir tirnoq (') işlating"},
	{"unknown anchor", "* bilan boşlangan nom eʼlon qilinmagan - oddiy matn bölsa qöştirnoqqa oling"},
	{"did not find expected <document start>", "fayl boşida ortiqça matn bor"},
	{"leading UTF-8 octet", "fayl UTF-8 kodirovkasida emas"},
	{"trailing UTF-8 octet", "fayl UTF-8 kodirovkasida emas"},
	{"control characters are not allowed", "faylda körinmas boşqaruv belgisi bor"},
}

func yamlMsg(err error) string {
	msg := yamlUnknownRe.ReplaceAllString(err.Error(), "$1-qator: "+unknownKeyMsg+` "$2"`)
	msg = yamlDupRe.ReplaceAllString(msg, `$1-qator: "$2" kaliti takrorlangan (avval $3-qatorda)`)
	msg = yamlTypeRe.ReplaceAllStringFunc(msg, func(s string) string {
		m := yamlTypeRe.FindStringSubmatch(s)
		got := `"` + m[3] + `"`
		switch m[2] {
		case "!!seq":
			got = "röyxat berilgan"
		case "!!map":
			got = "\"kalit: qiymat\" körinişi berilgan"
		case "!!null":
			got = "böş qiymat"
		}
		return m[1] + "-qator: " + got + " - " + yamlWant(m[4]) + " kerak"
	})
	for _, c := range yamlSyntaxMsgs {
		if strings.Contains(msg, c.raw) {
			line := ""
			if m := yamlLineRe.FindStringSubmatch(msg); m != nil {
				line = m[1] + "-qator: "
			}
			return line + c.msg
		}
	}
	msg = strings.TrimPrefix(strings.TrimPrefix(msg, "yaml: unmarshal errors:"), "yaml: ")
	parts := strings.Split(strings.TrimSpace(msg), "\n")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return strings.Join(parts, "; ")
}

func yamlWant(goType string) string {
	switch t := strings.TrimLeft(goType, "*"); {
	case strings.HasPrefix(t, "int"), strings.HasPrefix(t, "uint"):
		return "butun son"
	case strings.HasPrefix(t, "float"):
		return "son"
	case t == "bool":
		return "true yoki false"
	case t == "string":
		return "matn"
	case strings.HasPrefix(t, "[]"):
		return "röyxat"
	}
	return "\"kalit: qiymat\" körinişi"
}

// checkIntValues - butun son kutilgan joyda kasr son yozilgan (`length: 5.5`). yaml.v3 kasr qismini jim taşlab
// yuboradi: muallif 5.5 deb yozadi, dastur 5 deb işlaydi (C-F40). `5.0` - butun, qabul qilinadi.
func checkIntValues(el errorList, key string, node *yaml.Node, t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	ok := true
	switch {
	case node.Kind == yaml.ScalarNode:
		if t.Kind() < reflect.Int || t.Kind() > reflect.Uint64 || node.ShortTag() != "!!float" {
			return true
		}
		if v, err := strconv.ParseFloat(strings.ReplaceAll(node.Value, "_", ""), 64); err != nil || v != math.Trunc(v) {
			el.addf("", "%d-qator: %q butun son bölişi kerak: %s", node.Line, key, node.Value)
			return false
		}
	case node.Kind == yaml.SequenceNode && t.Kind() == reflect.Slice:
		for _, c := range node.Content {
			ok = checkIntValues(el, key, c, t.Elem()) && ok
		}
	case node.Kind == yaml.MappingNode && t.Kind() == reflect.Map:
		eachYAMLPair(node, func(k string, v *yaml.Node) {
			ok = checkIntValues(el, k, v, t.Elem()) && ok
		})
	case node.Kind == yaml.MappingNode && t.Kind() == reflect.Struct:
		eachYAMLPair(node, func(k string, v *yaml.Node) {
			if _, ft, found := yamlField(t, k); found {
				ok = checkIntValues(el, k, v, ft) && ok
			}
		})
	}
	return ok
}

// eachYAMLPair - xaritaning amaldagi kalitlari, `<<` bilan qöşilganlari ham (O11). Ustunlik yaml.v3 dagidek: avval oçiq
// yozilgan kalit, `<<: [a, b]` da esa oldingisi. Özini özi qöşgan langarni (`&a {<<: *a}`) yaml.v3 öqişda rad etadi, lekin
// yaml.Node bölib öqiladigan qiymatda (dataset `measures`) keyinroq: şungaça har xarita bir marta köriladi.
func eachYAMLPair(node *yaml.Node, f func(key string, value *yaml.Node)) {
	eachMergedPair(node, map[string]bool{}, map[*yaml.Node]bool{}, f)
}

func eachMergedPair(node *yaml.Node, seen map[string]bool, done map[*yaml.Node]bool, f func(key string, value *yaml.Node)) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if done[node] {
		return
	}
	done[node] = true
	if node.Kind == yaml.SequenceNode {
		for _, c := range node.Content {
			eachMergedPair(c, seen, done, f)
		}
		return
	}
	var merge *yaml.Node
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		if k.Kind == yaml.AliasNode { // kalitning özi langar bilan yozilgan: `*k : input`
			k = k.Alias
		}
		if k.ShortTag() == "!!merge" {
			merge = v
		} else if !seen[k.Value] {
			seen[k.Value] = true
			f(k.Value, v)
		}
	}
	if merge != nil {
		eachMergedPair(merge, seen, done, f)
	}
}

// documentIntsOK - butun faylni checkIntValues bilan tekşiradi.
func documentIntsOK(el errorList, data []byte, out any) bool {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return true // öqiş xatosini çaqiruvçi beradi
	}
	return checkIntValues(el, "", doc.Content[0], reflect.TypeOf(out))
}

// knownKinds - LoadFS taniydigan turlar (xabar uçun; switch bilan mosligini TestKnownKindsMatchLoader tekşiradi).
var knownKinds = []string{
	"package", "catalog", "register", "document", "information_register", "chart_of_characteristics",
	"processor", "report", "chart", "dataset", "dashboard", "http_service", "journal", "exchange_plan",
	"scheduled_job", "update_handler", "subsystem", "app", "app_edition", "constants", "role", "task",
	"chart_of_calculations", "calculation_register", "subconto_type", "chart_of_accounts",
	"accounting_register", "chart_of_accounts_mapping", "document_extension",
}

// KnownKinds - yuklagiç taniydigan turlar (Konfigurator daraxti töliqligini solişturiş uçun).
func KnownKinds() []string { return append([]string(nil), knownKinds...) }

func unknownKindList() string { return fmt.Sprintf("(%s)", strings.Join(knownKinds, " | ")) }
