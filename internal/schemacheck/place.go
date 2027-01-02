package schemacheck

import (
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Where - skriptning sxemadagi joyi: qaysi nomlar bilan bajarilişi şundan aniqlanadi (C-F6). Konfigurator xossalar
// oynasi ham şu şaklda yuboradi (POST /configurator/check, "where").
type Where struct {
	Kind   string `json:"kind"`             // fayl turi: document, processor, app, ...
	Name   string `json:"name"`             // obyekt nomi (document_extension'da - extends)
	Parent string `json:"parent,omitempty"` // skript turgan bölim: "", based_on, on_change, layout, ...
	Key    string `json:"key"`              // script_inline, before_write, prepare, ...
	Source string `json:"source,omitempty"` // based_on manba hujjati
}

// Script - YAML daraxtidagi bitta skript: matn (File böş) yoki `script: <fayl>` havolasi.
type Script struct {
	Node  *yaml.Node
	Where Where
	File  string
	Path  []string // YAML'dagi yöl: kalitlar va röyxat raqamlari ("on_change", "customer"), langarlar oçilgan holda
}

// Hooks - shu turdagi obyektda yuqori darajada yoziladigan skript kalitlari, bajariliş tartibida ("Skriptlar" vkladkasi hali
// kodi yöqlarini ham körsatadi). Qolgan joylar (on_change, based_on, form_commands, ...) nomlangan, ular faylda bori böyiça.
func Hooks(kind string) []string {
	switch kind {
	case "document":
		return []string{"on_open", "before_write", "post_question", "script_inline", "before_unpost", "before_delete"}
	case "catalog":
		return []string{"before_write", "before_delete"}
	case "processor", "document_extension":
		return []string{"script_inline"}
	}
	return nil
}

// ScriptContext - joyning til maʼlumotnomasidagi konteksti (businesslogic.LangRef), nomaʼlum bölsa "".
func ScriptContext(w Where) string {
	pl, _ := (&placeIndex{}).place(w)
	return pl.Context
}

// scriptKeys - qiymati Tengo matni bölgan YAML kalitlari (`script:` fayl yöli ham bölişi mumkin).
var scriptKeys = map[string]bool{"script_inline": true, "before_write": true, "post_question": true, "before_delete": true, "before_unpost": true, "on_open": true, "script": true}

// KindOf - fayl turi; yozilmagan bölsa papka nomidan (yuklovçi kabi).
func KindOf(root *yaml.Node, rel string) string {
	if k := scalar(root, "kind"); k != "" {
		return k
	}
	return metadata.InferKind(rel)
}

// Scripts - YAML daraxtidagi barça skriptlar (fayldagi tartibda). rel - fayl yöli.
func Scripts(root *yaml.Node, rel string) []Script {
	var out []Script
	base := Where{Kind: KindOf(root, rel), Name: scalar(root, "name")}
	if base.Kind == "document_extension" {
		base.Name = scalar(root, "extends")
	}
	add := func(n *yaml.Node, w Where, at []string) {
		if n.Kind != yaml.ScalarNode || strings.TrimSpace(n.Value) == "" {
			return
		}
		sc := Script{Node: n, Where: w, Path: at}
		// Fayl yöli faqat `script:` da; forma buyruği va çop maketida u ham matn (metadata/formcommand.go, printlayout.go).
		if w.Key == "script" && w.Parent != "form_commands" && w.Parent != "layout" {
			sc.File = path.Clean(strings.ReplaceAll(strings.TrimSpace(n.Value), "\\", "/"))
		}
		out = append(out, sc)
	}
	type visit struct {
		n      *yaml.Node
		parent string
	}
	seen := map[visit]bool{} // langar özini özi körsatişi yoki köp takrorlanişi mumkin
	var walk func(n *yaml.Node, parent string, at []string)
	walk = func(n *yaml.Node, parent string, at []string) {
		step := func(s string) []string { return append(at[:len(at):len(at)], s) }
		if n = deref(n); n == nil || seen[visit{n, parent}] {
			return
		}
		seen[visit{n, parent}] = true
		switch n.Kind {
		case yaml.MappingNode:
			w := base
			w.Parent = parent
			if parent == "based_on" {
				w.Source = scalar(n, "source")
			}
			for _, e := range entries(n) {
				k, v := e.key, e.value
				if scriptKeys[k] || parent == "on_change" || parent == "post_external" && (k == "prepare" || k == "finish") {
					w.Key = k
					add(v, w, step(k))
					continue
				}
				walk(v, k, step(k))
			}
		case yaml.SequenceNode:
			for i, c := range n.Content {
				walk(c, parent, step(strconv.Itoa(i)))
			}
		}
	}
	if root != nil {
		walk(root, "", nil)
	}
	return out
}

// placeIndex - joyni global nomlarga aylantiriş uçun sxemadan keraklisi. Fayllardan öqiladi: sxema xatoli bölsa ham
// skriptlar töğri tekşiriladi.
type placeIndex struct {
	sections map[string][]string // hujjat (kiçik harf) -> tabel qismlari
	all      []string            // hamma hujjatlarning qismlari
	results  map[string]bool     // `result:` bölimi bor işlovlar
	bots     map[string]bool     // Telegram bot işlovçilari
	anyBot   bool                // app.yaml da bot bor
	phones   map[string]bool     // telefon liniyasi işlovlari (handler va asboblar)
	anyPhone bool
	files    map[string][]Where // x.tengo -> uni ulagan joylar
}

func newPlaceIndex(fsys fs.FS, tree func(string) *yaml.Node) *placeIndex {
	ix := &placeIndex{sections: map[string][]string{}, results: map[string]bool{}, bots: map[string]bool{}, phones: map[string]bool{}, files: map[string][]Where{}}
	for _, f := range scriptFiles(fsys) {
		root := tree(f)
		if root == nil || strings.EqualFold(path.Ext(f), ".tengo") {
			continue
		}
		name := strings.ToLower(scalar(root, "name"))
		switch KindOf(root, f) {
		case "document":
			secs := []string{}
			for _, e := range entries(mapValue(root, "tabular_sections")) {
				secs = append(secs, e.key)
			}
			ix.sections[name] = secs
			for _, s := range secs {
				if !slices.Contains(ix.all, s) {
					ix.all = append(ix.all, s)
				}
			}
		case "processor":
			if r := mapValue(root, "result"); r != nil && len(r.Content) > 0 {
				ix.results[name] = true
			}
		case "app":
			if bots := mapValue(root, "telegram_bots"); bots != nil {
				ix.anyBot = ix.anyBot || len(bots.Content) > 0
				for _, b := range bots.Content {
					if p, ok := strings.CutPrefix(strings.TrimSpace(scalar(b, "handler")), "Processor."); ok {
						ix.bots[strings.ToLower(p)] = true
					}
				}
			}
			if lines := mapValue(root, "phone_lines"); lines != nil {
				ix.anyPhone = ix.anyPhone || len(lines.Content) > 0
				add := func(p string) { ix.phones[strings.ToLower(strings.TrimPrefix(p, "Processor."))] = true }
				for _, l := range lines.Content {
					add(scalar(l, "handler"))
					if tools := mapValue(l, "tools"); tools != nil {
						for _, t := range tools.Content {
							add(scalar(t, "processor"))
						}
					}
				}
			}
		}
		for _, sc := range Scripts(root, f) {
			if sc.File != "" {
				ix.files[sc.File] = append(ix.files[sc.File], sc.Where)
			}
		}
	}
	return ix
}

// linked - files va sxema `script:` bilan ulagan, unda yöq fayllar: yaşirin papkadagi (`.migrations/seed.tengo`) yoki
// boşqa kengaytmali skript ham dasturda bajariladi.
func (ix *placeIndex) linked(files []string) []string {
	out := slices.Clone(files)
	for f := range ix.files {
		if !slices.Contains(files, f) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out
}

// check - skriptni joyi böyiça tekşiradi. Joyi nomaʼlum bölsa hamma nomlar qabul qilinadi.
func (ix *placeIndex) check(modules map[string]string, src string, w Where) []businesslogic.ScriptProblem {
	if pl, ok := ix.place(w); ok {
		return businesslogic.CheckScriptAt(modules, src, pl, ix.all)
	}
	return businesslogic.CheckScript(modules, src, append(businesslogic.LangGlobals(), ix.all...))
}

func (ix *placeIndex) place(w Where) (businesslogic.ScriptPlace, bool) {
	name := strings.ToLower(w.Name)
	// docPlace - hujjat qismlari körinadigan skript. Hujjat topilmasa (sxema xatosi) qismlar cheklanmaydi.
	docPlace := func(ctx, doc string, when ...string) (businesslogic.ScriptPlace, bool) {
		secs, ok := ix.sections[strings.ToLower(doc)]
		if !ok {
			secs = ix.all
		}
		return businesslogic.ScriptPlace{Context: ctx, When: when, Sections: secs}, true
	}
	plain := func(ctx string, when ...string) (businesslogic.ScriptPlace, bool) {
		return businesslogic.ScriptPlace{Context: ctx, When: when}, true
	}
	if w.Parent == "layout" {
		if w.Kind == "catalog" { // jadval qismlari yöq
			return plain(businesslogic.CtxPrint)
		}
		return docPlace(businesslogic.CtxPrint, name)
	}
	switch w.Kind {
	case "document":
		switch w.Parent {
		case "":
			switch w.Key {
			case "script", "script_inline":
				return docPlace(businesslogic.CtxPosting, name)
			case "before_write":
				return docPlace(businesslogic.CtxWrite, name)
			case "post_question":
				return docPlace(businesslogic.CtxQuestion, name)
			case "before_delete":
				return docPlace(businesslogic.CtxDelete, name)
			case "before_unpost":
				return docPlace(businesslogic.CtxUnpost, name)
			case "on_open":
				return plain(businesslogic.CtxOpen)
			}
		case "on_change", "form_commands":
			return plain(businesslogic.CtxOnChange)
		case "based_on":
			if w.Source == "" { // `onec:` - manba boşqa tizim hujjati, qismlari `source` içida
				return plain(businesslogic.CtxFill)
			}
			return docPlace(businesslogic.CtxFill, w.Source)
		case "post_external":
			if w.Key == "prepare" {
				return docPlace(businesslogic.CtxExternal, name, businesslogic.WhenPrepare)
			}
			return docPlace(businesslogic.CtxExternal, name, businesslogic.WhenFinish)
		}
	case "document_extension":
		if w.Parent == "" {
			return docPlace(businesslogic.CtxPosting, name, businesslogic.WhenExtension)
		}
	case "catalog":
		switch {
		case w.Parent == "" && w.Key == "before_write":
			return plain(businesslogic.CtxWrite)
		case w.Parent == "" && w.Key == "before_delete":
			return plain(businesslogic.CtxDelete)
		}
	case "processor":
		pl := businesslogic.ScriptPlace{Context: businesslogic.CtxProcessor}
		if ix.bots[name] {
			pl.When = append(pl.When, businesslogic.WhenBot)
		} else if !ix.anyBot { // asos yoki paket alohida tekşirilmoqda: botni qatlam ulaşi mumkin
			pl.Maybe = append(pl.Maybe, businesslogic.WhenBot)
		}
		if ix.phones[name] {
			pl.When = append(pl.When, businesslogic.WhenPhone)
		} else if !ix.anyPhone {
			pl.Maybe = append(pl.Maybe, businesslogic.WhenPhone)
		}
		if ix.results[name] {
			pl.When = append(pl.When, businesslogic.WhenResult)
		}
		return pl, true
	case "http_service":
		return plain(businesslogic.CtxHTTP)
	case "chart_of_accounts_mapping":
		return plain(businesslogic.CtxMapping)
	case "chart_of_calculations":
		return plain(businesslogic.CtxFormula)
	case "app":
		if w.Parent == "migrations" {
			return plain(businesslogic.CtxMigration)
		}
	}
	return businesslogic.ScriptPlace{}, false
}

func scalar(n *yaml.Node, key string) string {
	if v := mapValue(n, key); v != nil && v.Kind == yaml.ScalarNode {
		return strings.TrimSpace(v.Value)
	}
	return ""
}
