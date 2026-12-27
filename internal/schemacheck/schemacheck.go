// Package schemacheck - konfiguratsiyani tekşiriş va har muammoning fayldagi qatorini topiş (2026-12-26):
// sxema xatolari (metadata.SchemaErrors: "header[2].type") YAML daraxti böyiça qatorga aylantiriladi, Tengo
// skriptlari (YAML içidagi va *.tengo) kompilyatsiya qilinadi. Konfigurator (`POST /configurator/check`) va
// `irmoq check` bir xil natija beradi.
package schemacheck

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	_ "github.com/Debetuz/irmoqdev/query" // sxema yuklanişida sörov matnlari ham tekşiriladi
)

// Problem - bitta muammo. Line 0 - fayl darajasida (qatori nomaʼlum).
type Problem struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Severity string `json:"severity"`       // error | warning
	Name     string `json:"name,omitempty"` // nomaʼlum nom (skriptda)
	Message  string `json:"message"`
	Script   bool   `json:"-"` // Tengo skriptidagi muammo (sxemaniki emas)
}

// testGlobals - `tests/*.tengo` skriptlarida körinadigan nomlar (internal/conftest).
var testGlobals = []string{"assert", "catalogs", "documents", "registers", "info_registers", "reports", "processors",
	"query", "api", "users", "login", "logout", "clock"}

// Check - fsys dagi butun sxemani yuklaydi. only böş bölmasa skriptlar faqat şu fayllarda tekşiriladi (sxema
// xatolari doim hammasi). Natija fayl va qator tartibida.
func Check(fsys fs.FS, only ...string) []Problem {
	out := []Problem{}
	tree := treeReader(fsys)
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		reg = nil // yarim sxema böyiça nomlar tekşirilmaydi
		out = append(out, SchemaProblems(fsys, err)...)
	}

	files := only
	if len(files) == 0 {
		files = scriptFiles(fsys)
	}
	modules := readModules(fsys)
	globals := append(businesslogic.LangGlobals(), sectionNames(fsys, tree)...)
	out = append(out, roleWarnings(reg, tree, files)...)
	for _, rel := range files {
		out = append(out, checkFile(fsys, rel, modules, globals, tree, reg)...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Line < out[j].Line
	})
	return out
}

// SchemaProblems - sxema yuklaş xatosi (metadata.LoadFS / LoadDirs) fayl qatorlari bilan.
func SchemaProblems(fsys fs.FS, err error) []Problem {
	var es metadata.SchemaErrors
	if !errors.As(err, &es) {
		return []Problem{{Severity: "error", Message: err.Error()}}
	}
	tree := treeReader(fsys)
	out := make([]Problem, 0, len(es))
	for _, e := range es {
		out = append(out, locate(e, tree))
	}
	return out
}

// roleWarnings - `write` siz berilgan `edit_posted` (metadata.EditPostedWithoutWrite).
func roleWarnings(reg *metadata.SchemaRegistry, tree func(string) *yaml.Node, files []string) []Problem {
	var out []Problem
	if reg == nil {
		return out
	}
	for _, rel := range files {
		if strings.EqualFold(path.Ext(rel), ".tengo") {
			continue
		}
		root := tree(rel)
		name := mapValue(root, "name")
		if name == nil || mapValue(root, "permissions") == nil || reg.Roles[name.Value] == nil {
			continue
		}
		for _, obj := range reg.Roles[name.Value].EditPostedWithoutWrite() {
			line, col := Locate(root, "permissions.documents."+obj)
			out = append(out, Problem{Path: rel, Line: line, Column: col, Severity: "warning",
				Message: "Role." + name.Value + ": " + obj + " - `edit_posted` özi yetmaydi, ötkazilgan hujjatni özgartiriş uçun `write` ham kerak (uni foydalanuvçining boşqa roli bersa - eʼtibor bermang)"})
		}
	}
	return out
}

// CheckText - faylsiz bitta skript (Konfigurator xossalar oynasidagi muharrir). Qatorlar skriptga nisbatan.
func CheckText(fsys fs.FS, src string) []Problem {
	globals := append(businesslogic.LangGlobals(), sectionNames(fsys, treeReader(fsys))...)
	return scriptProblems("", businesslogic.CheckScript(readModules(fsys), src, globals), nil)
}

// DirFS - sxema papkalari (asos va qatlamlar) app.yaml `packages:` paketlari bilan bitta körinişda.
func DirFS(dirs ...string) (fs.FS, error) {
	all, _, err := metadata.ExpandLayers(dirs)
	if err != nil {
		return nil, err
	}
	layers := make([]fs.FS, len(all))
	for i, d := range all {
		layers[i] = os.DirFS(d)
	}
	if len(layers) == 1 {
		return layers[0], nil
	}
	return metadata.NewOverlayFS(layers...), nil
}

// treeReader - fayl yöli -> YAML ildiz tuguni (öqilmasa nil), natija eslab qolinadi.
func treeReader(fsys fs.FS) func(string) *yaml.Node {
	trees := map[string]*yaml.Node{}
	return func(rel string) *yaml.Node {
		if n, ok := trees[rel]; ok {
			return n
		}
		var n *yaml.Node
		if data, err := fs.ReadFile(fsys, rel); err == nil {
			var doc yaml.Node
			if yaml.Unmarshal(data, &doc) == nil && len(doc.Content) > 0 {
				n = doc.Content[0]
			}
		}
		trees[rel] = n
		return n
	}
}

func checkFile(fsys fs.FS, rel string, modules map[string]string, globals []string, tree func(string) *yaml.Node, reg *metadata.SchemaRegistry) []Problem {
	names := func(src string, ps []businesslogic.ScriptProblem) []businesslogic.ScriptProblem {
		return append(ps, businesslogic.CheckNames(reg, src)...)
	}
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return nil
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".tengo":
		name := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
		switch dir, _, _ := strings.Cut(rel, "/"); {
		case path.Dir(rel) == "modules":
			return scriptProblems(rel, names(string(data), businesslogic.CheckModule(modules, name, string(data))), nil)
		case dir == "tests": // ost papkalari ham
			return scriptProblems(rel, businesslogic.CheckScript(modules, string(data), testGlobals), nil)
		}
		return scriptProblems(rel, names(string(data), businesslogic.CheckScript(modules, string(data), globals)), nil)
	case ".yaml", ".yml":
		root := tree(rel)
		if root == nil {
			return nil
		}
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		var out []Problem
		for _, sc := range Scripts(root) {
			sc := sc
			out = append(out, scriptProblems(rel, names(sc.Value, businesslogic.CheckScript(modules, sc.Value, globals)), func(line, col int) (int, int) {
				return ScriptPos(sc, lines, line, col)
			})...)
		}
		return out
	}
	return nil
}

func scriptProblems(rel string, ps []businesslogic.ScriptProblem, pos func(line, col int) (int, int)) []Problem {
	out := make([]Problem, 0, len(ps))
	for _, p := range ps {
		x := Problem{Path: rel, Line: p.Line, Column: p.Column, Severity: "error", Name: p.Name, Message: p.Message, Script: true}
		if p.Warning {
			x.Severity = "warning"
		}
		if pos != nil {
			x.Line, x.Column = pos(p.Line, p.Column)
		}
		out = append(out, x)
	}
	return out
}

// ScriptPos - YAML içidagi skript qatori va ustunini fayldagi joyga aylantiradi. lines - fayl qatorlari.
func ScriptPos(n *yaml.Node, lines []string, line, col int) (int, int) {
	fl := n.Line + line - 1
	if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		fl++ // matn `|` dan keyingi qatordan boşlanadi
	} else if line == 1 {
		c := n.Column + col - 1
		if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			c++
		}
		return fl, c
	}
	src := strings.Split(n.Value, "\n")
	if line >= 1 && line <= len(src) && fl >= 1 && fl <= len(lines) {
		if d := len(lines[fl-1]) - len(src[line-1]); d > 0 && strings.HasSuffix(lines[fl-1], src[line-1]) {
			col += d
		}
	}
	return fl, col
}

// scriptKeys - qiymati Tengo matni bölgan YAML kalitlari (`script:` fayl yöli ham bölişi mumkin).
var scriptKeys = map[string]bool{"script_inline": true, "before_write": true, "post_question": true, "script": true}

// Scripts - YAML daraxtidagi barça skript tugunlari (fayldagi tartibda).
func Scripts(root *yaml.Node) []*yaml.Node {
	var out []*yaml.Node
	add := func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode && strings.TrimSpace(n.Value) != "" && !strings.HasSuffix(strings.TrimSpace(n.Value), ".tengo") {
			out = append(out, n)
		}
	}
	var walk func(n *yaml.Node, parent string)
	walk = func(n *yaml.Node, parent string) {
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i].Value, n.Content[i+1]
				if scriptKeys[k] || parent == "on_change" || parent == "post_external" && (k == "prepare" || k == "finish") {
					add(v)
					continue
				}
				walk(v, k)
			}
		case yaml.SequenceNode:
			for _, c := range n.Content {
				walk(c, parent)
			}
		}
	}
	if root != nil {
		walk(root, "")
	}
	return out
}

func scriptFiles(fsys fs.FS) []string {
	var out []string
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // öqilmagan papka sxema yuklanişida xato beradi
		}
		if d.IsDir() {
			if p != "." && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		switch strings.ToLower(path.Ext(p)) {
		case ".yaml", ".yml", ".tengo":
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func readModules(fsys fs.FS) map[string]string {
	out := map[string]string{}
	entries, _ := fs.ReadDir(fsys, "modules")
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(path.Ext(e.Name()), ".tengo") {
			continue
		}
		if data, err := fs.ReadFile(fsys, "modules/"+e.Name()); err == nil {
			out[strings.TrimSuffix(e.Name(), path.Ext(e.Name()))] = string(data)
		}
	}
	return out
}

// sectionNames - barça hujjatlar tabel qismlari nomi (skriptda global). Fayllardan öqiladi: sxema xatoli
// bölsa ham skriptlar töğri tekşiriladi.
func sectionNames(fsys fs.FS, tree func(string) *yaml.Node) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range scriptFiles(fsys) {
		if strings.EqualFold(path.Ext(f), ".tengo") {
			continue
		}
		ts := mapValue(tree(f), "tabular_sections")
		if ts == nil || ts.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(ts.Content); i += 2 {
			if n := ts.Content[i].Value; !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

var (
	lineRe = regexp.MustCompile(`(?:line (\d+)|(\d+)-qator)`)
	segRe  = regexp.MustCompile(`[^.\[\]]+|\[[^\]]*\]`)
)

// locate - sxema xatosining qatori: YAML xatosida matndagi raqam, boşqasida Path böyiça tugun.
func locate(e metadata.SchemaError, tree func(string) *yaml.Node) Problem {
	p := Problem{Path: e.File, Severity: "error", Message: e.Msg}
	if e.Path == "" {
		if m := lineRe.FindStringSubmatch(e.Msg); m != nil {
			p.Line, _ = strconv.Atoi(m[1] + m[2])
			p.Column = 1
			return p
		}
	}
	n := tree(e.File)
	if n == nil {
		return p
	}
	p.Line, p.Column = Locate(n, e.Path)
	return p
}

// Locate - "header[2].type" kabi manzilning qatori va ustuni. Oxirigaça topilmasa - eng yaqin topilgan ota tugun.
func Locate(root *yaml.Node, p string) (int, int) {
	cur, at := root, root
	for _, seg := range segRe.FindAllString(p, -1) {
		name := strings.Trim(seg, "[]")
		var next, pos *yaml.Node
		switch cur.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(cur.Content); i += 2 {
				if cur.Content[i].Value == name {
					pos, next = cur.Content[i], cur.Content[i+1]
					break
				}
			}
		case yaml.SequenceNode:
			if i, err := strconv.Atoi(name); err == nil && strings.HasPrefix(seg, "[") {
				if i >= 0 && i < len(cur.Content) {
					next = cur.Content[i]
				}
			} else {
				for _, c := range cur.Content {
					if v := mapValue(c, "name"); v != nil && v.Value == name {
						next = c
						break
					}
				}
			}
			pos = next
		}
		if next == nil {
			break
		}
		cur, at = next, pos
	}
	return at.Line, at.Column
}

func mapValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
