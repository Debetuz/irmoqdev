package api

import (
	"bytes"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/internal/schemacheck"
	"github.com/Debetuz/irmoqdev/internal/yamlscript"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfigurator: obyektning hamma skripti bitta vkladkada (O104).
//
//	GET /api/v1/configurator/scripts/{kind}/{name} -> {path, slots: [scriptSlot], module: objectModule}
//	PUT /api/v1/configurator/scripts/{kind}/{name} {changes: [scriptChange]} -> {path, slots, module, problems, note}
//
// YAML'da faqat skript matni almaşadi, qolgan qatorlarga tegilmaydi (internal/yamlscript). Hamma özgariş birga yoziladi:
// bittasi ötmasa yoki sxema yuklanmasa fayl eski holida qoladi. Tengo xatosi saqlaşni töxtatmaydi (problems), fayl muharriridagidek.

// scriptSlot - bitta skript joyi. Code böş - hali yozilmagan hodisa.
type scriptSlot struct {
	Path     []string          `json:"path"`
	Where    schemacheck.Where `json:"where"`
	Context  string            `json:"context"`         // businesslogic.LangRef konteksti
	Title    string            `json:"title,omitempty"` // nomlangan joy: maydon, buyruq, asos hujjati, bosma şakl
	Code     string            `json:"code"`
	File     string            `json:"file,omitempty"`      // `script: <fayl>` - matn şu faylda
	ReadOnly bool              `json:"read_only,omitempty"` // YAML langari yoki alohida fayl
	Line     int               `json:"line,omitempty"`      // YAML faylidagi qatori
}

// scriptChange - bitta joyning yangi matni. Old - tahrir boşlangan matn: faylda u özgargan bölsa saqlanmaydi. List - yangi
// buyruq yoki asos (form_commands, based_on) qöşiladi, Name - uning nomi.
type scriptChange struct {
	Path []string `json:"path"`
	Old  string   `json:"old"`
	Code string   `json:"code"`
	List string   `json:"list"`
	Name string   `json:"name"`
	// Module - obyekt moduli fayli (Path örniga): matn butun fayl, böş bölmaydi.
	Module bool `json:"module"`
}

// objectModule - obyektning öz moduli (O105): oddiy `modules/<obyekt>.tengo`, skriptlar uni `import("<obyekt>")` bilan oladi.
// Yangi mexanizm emas - faqat nomlaş odati va uni şu vkladkada körsatiş.
type objectModule struct {
	Path   string                  `json:"path"`
	Name   string                  `json:"name"` // import nomi
	Exists bool                    `json:"exists"`
	Code   string                  `json:"code"`
	Uses   []schemacheck.ModuleUse `json:"uses"` // import qilingan joylar
}

// moduleKinds - öz moduli bölişi mumkin turlar (skripti bor obyektlar).
var moduleKinds = []string{"document", "catalog", "processor", "http_service"}

// findModule - obyekt moduli; tur moduli bölmaydigan bölsa nil. Fayl obyekt nomi bilan (Sale.tengo) yozilgan bölsa şu olinadi,
// yangisi - sxemadagi odatda, kiçik harf va çiziqça bilan (sale.tengo, customer_order.tengo).
func findModule(sf schemaFiles, kind, name string) *objectModule {
	if !slices.Contains(moduleKinds, kind) {
		return nil
	}
	m := &objectModule{Uses: []schemacheck.ModuleUse{}}
	for _, n := range []string{snakeCase(name), strings.ToLower(name), name} {
		m.Name, m.Path = n, "modules/"+n+".tengo"
		if b, err := sf.Read(m.Path); err == nil {
			m.Exists, m.Code = true, strings.ReplaceAll(string(b), "\r\n", "\n")
			break
		}
	}
	if !m.Exists {
		m.Name = snakeCase(name)
		m.Path = "modules/" + m.Name + ".tengo"
	}
	if fsys, err := sf.FS(); err == nil {
		m.Uses = schemacheck.ModuleUses(fsys, m.Name)
	}
	return m
}

// scriptLists - vkladkadan yangi element qöşiladigan röyxatlar: nom va skript kalitlari.
var scriptLists = map[string][2]string{"form_commands": {"name", "script"}, "based_on": {"source", "script_inline"}}

func (s *Server) handleConfiguratorScriptsGet(w http.ResponseWriter, r *http.Request) {
	full, doc, _, sf, err := objectFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": full, "slots": scriptSlots(sf, doc.Content[0], full), "module": findModule(sf, r.PathValue("kind"), r.PathValue("name"))})
}

func scriptSlots(sf schemaFiles, root *yaml.Node, rel string) []scriptSlot {
	out := []scriptSlot{}
	base := schemacheck.Where{Kind: schemacheck.KindOf(root, rel), Name: yamlText(root, "name")}
	if base.Kind == "document_extension" {
		base.Name = yamlText(root, "extends")
	}
	file := ""
	for _, sc := range schemacheck.Scripts(root, rel) {
		slot := scriptSlot{Path: sc.Path, Where: sc.Where, Context: schemacheck.ScriptContext(sc.Where), Code: sc.Node.Value, File: sc.File, Line: sc.Node.Line}
		if len(sc.Path) > 1 {
			slot.Title = scriptTitle(root, sc.Path)
		}
		if n, err := yamlscript.Lookup(root, sc.Path); err != nil || n == nil {
			slot.ReadOnly = true
		}
		if sc.File != "" {
			slot.ReadOnly, slot.Code = true, ""
			if b, err := sf.Read(path.Clean(sc.File)); err == nil {
				slot.Code = string(b)
			}
			if len(sc.Path) == 1 {
				file = sc.File
			}
		}
		out = append(out, slot)
	}
	hooks := schemacheck.Hooks(base.Kind)
	for _, key := range hooks {
		if key == "script_inline" && file != "" || slices.ContainsFunc(out, func(x scriptSlot) bool { return len(x.Path) == 1 && x.Path[0] == key }) {
			continue
		}
		w := base
		w.Key = key
		out = append(out, scriptSlot{Path: []string{key}, Where: w, Context: schemacheck.ScriptContext(w)})
	}
	// Hodisalar bajariliş tartibida, nomlangan joylar keyin, fayldagi tartibda.
	rank := func(x scriptSlot) int {
		if len(x.Path) > 1 {
			return len(hooks) + 1
		}
		key := x.Path[0]
		if key == "script" {
			key = "script_inline"
		}
		if i := slices.Index(hooks, key); i >= 0 {
			return i
		}
		return len(hooks)
	}
	slices.SortStableFunc(out, func(a, b scriptSlot) int { return rank(a) - rank(b) })
	return out
}

func yamlText(m *yaml.Node, key string) string {
	if i := mapKey(m, key); i >= 0 && m.Content[i+1].Kind == yaml.ScalarNode {
		return strings.TrimSpace(m.Content[i+1].Value)
	}
	return ""
}

// scriptTitle - nomlangan joyning sarlavhasi: on_change maydoni, buyruq yoki bosma şakl nomi, asos hujjati, HTTP metodi va yöli.
func scriptTitle(root *yaml.Node, at []string) string {
	for n := len(at) - 1; n > 0; n-- {
		m, err := yamlscript.Lookup(root, at[:n])
		if err != nil || m == nil || m.Kind != yaml.MappingNode {
			continue
		}
		if at[n-1] == "on_change" {
			return at[n]
		}
		if p := yamlText(m, "path"); p != "" {
			return strings.TrimSpace(yamlText(m, "method") + " " + p)
		}
		for _, k := range []string{"name", "source", "onec", "code", "title"} {
			if v := yamlText(m, k); v != "" {
				return v
			}
		}
	}
	return strings.Join(at, ".")
}

func (s *Server) handleConfiguratorScriptsPut(w http.ResponseWriter, r *http.Request) {
	full, _, old, sf, err := objectFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Changes []scriptChange `json:"changes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	raw := old
	// Avval mavjud joylar, keyin yangi elementlar: raqamlar siljimaydi.
	for _, adding := range []bool{false, true} {
		for _, c := range body.Changes {
			if (c.List != "") != adding || c.Module {
				continue
			}
			if raw, err = applyScript(raw, full, c); err != nil {
				writeError(w, err)
				return
			}
		}
	}
	writes := map[string][]byte{}
	if !bytes.Equal(raw, old) {
		writes[full] = raw
	}
	check := []string{full}
	for _, c := range body.Changes {
		if !c.Module {
			continue
		}
		m := findModule(sf, r.PathValue("kind"), r.PathValue("name"))
		code := yamlscript.Text(c.Code)
		switch {
		case m == nil:
			err = fmt.Errorf("%s: bu turdagi obyektning moduli bölmaydi", r.PathValue("kind"))
		case code == "":
			err = fmt.Errorf("%s: modul böş bölmaydi - keraksiz bölsa faylni öçiring", m.Path)
		case yamlscript.Text(m.Code) != yamlscript.Text(c.Old):
			err = fmt.Errorf("%w: %s siz oçganingizdan keyin özgargan", storage.ErrStaleState, m.Path)
		}
		if err != nil {
			writeError(w, err)
			return
		}
		writes[m.Path] = []byte(code)
		check = append(check, m.Path)
	}
	if err := writeSchemaFiles(sf, writes, nil); err != nil {
		writeError(w, err)
		return
	}
	_, doc, _, _, err := objectFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": full, "slots": scriptSlots(sf, doc.Content[0], full),
		"module": findModule(sf, r.PathValue("kind"), r.PathValue("name")), "problems": s.checkFiles(sf, nil, check...),
		"note": "Yozildi va sxema TO'G'RI ekani tekshirildi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing."})
}

func applyScript(raw []byte, rel string, c scriptChange) ([]byte, error) {
	if c.List != "" {
		keys, ok := scriptLists[c.List]
		if !ok {
			return nil, fmt.Errorf("%q röyxatiga bu yerdan element qöşilmaydi", c.List)
		}
		if strings.TrimSpace(c.Name) == "" {
			return nil, fmt.Errorf("%s: nom kerak", c.List)
		}
		return yamlscript.Append(raw, c.List, keys[0], strings.TrimSpace(c.Name), keys[1], c.Code)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil || len(doc.Content) == 0 {
		return nil, fmt.Errorf("mavjud YAML tahlil qilinmadi")
	}
	root := doc.Content[0]
	at := strings.Join(c.Path, ".")
	if !scriptPathOK(root, rel, c.Path) {
		return nil, fmt.Errorf("%q - bu yerda skript yozilmaydi", at)
	}
	n, err := yamlscript.Lookup(root, c.Path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", at, err)
	}
	cur := ""
	if n != nil {
		cur = n.Value
	}
	if yamlscript.Text(cur) != yamlscript.Text(c.Old) {
		return nil, fmt.Errorf("%w: %s skripti siz oçganingizdan keyin faylda özgargan - matningizni nusxalab, vkladkani qayta oçing", storage.ErrStaleState, at)
	}
	return yamlscript.Set(raw, c.Path, c.Code)
}

// scriptPathOK - yöl shu fayldagi mavjud skript, hali yozilmagan hodisa yoki on_change maydoni.
func scriptPathOK(root *yaml.Node, rel string, at []string) bool {
	kind := schemacheck.KindOf(root, rel)
	if len(at) == 1 && slices.Contains(schemacheck.Hooks(kind), at[0]) {
		return at[0] != "script_inline" || yamlText(root, "script") == ""
	}
	if len(at) == 2 && at[0] == "on_change" && kind == "document" {
		return at[1] != ""
	}
	return slices.ContainsFunc(schemacheck.Scripts(root, rel), func(sc schemacheck.Script) bool { return sc.File == "" && slices.Equal(sc.Path, at) })
}
