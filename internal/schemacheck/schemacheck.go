// Package schemacheck - konfiguratsiyani tekşiriş va har muammoning fayldagi qatorini topiş (2026-12-26):
// sxema xatolari (metadata.SchemaErrors: "header[2].type") YAML daraxti böyiça qatorga aylantiriladi, Tengo
// skriptlari (YAML içidagi va *.tengo) kompilyatsiya qilinadi. Konfigurator (`POST /configurator/check`) va
// `irmoq check` bir xil natija beradi.
package schemacheck

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing/fstest"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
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
	// Contexts - Name platformaniki, lekin bu skriptda yöq: u bor skript turlari (businesslogic.CtxProcessor, ...).
	Contexts []string `json:"contexts,omitempty"`
}

// testGlobals - `tests/*.tengo` skriptlarida körinadigan nomlar (internal/conftest).
var testGlobals = []string{"assert", "catalogs", "documents", "registers", "info_registers", "reports", "processors",
	"query", "api", "users", "login", "logout", "lang", "clock"}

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

	ix := newPlaceIndex(fsys, tree)
	files := only
	if len(files) == 0 {
		files = ix.linked(scriptFiles(fsys))
	}
	modules := readModules(fsys)
	out = append(out, roleWarnings(reg, tree, files)...)
	fc := newFieldChecks(reg, modules)
	out = append(out, fc.datasetWarnings(tree, files)...)
	for _, rel := range files {
		out = append(out, checkFile(fsys, rel, modules, ix, tree, fc)...)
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

// roleWarnings - `write` siz berilgan `edit_posted` (metadata.EditPostedWithoutWrite) va manbasi yopiq bölgani uçun rolga
// oçilmaydigan `query:` hisobotlari.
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
		for _, rep := range sortedNames(reg.Reports) {
			if reg.Reports[rep].Query == "" || !reg.Roles[name.Value].Can(metadata.PermReports, rep, metadata.ActionRun) {
				continue
			}
			plan, err := query.Prepare(reg.Reports[rep].Query, reg)
			if err != nil {
				continue // sxema xatosi sifatida alohida aytiladi
			}
			closed := query.ClosedSources(plan, reg.Roles[name.Value].Can)
			if len(closed) == 0 {
				continue
			}
			line, col := Locate(root, "permissions.reports."+rep)
			out = append(out, Problem{Path: rel, Line: line, Column: col, Severity: "warning",
				Message: "Role." + name.Value + ": " + rep + " hisoboti körinmaydi, manbasiga `read` huquqi yöq: " + strings.Join(closed, ", ") +
					" (uni foydalanuvçining boşqa roli bersa - eʼtibor bermang)"})
		}
	}
	return out
}

// CheckText - faylsiz bitta skript (Konfigurator xossalar oynasidagi muharrir), w - uning sxemadagi joyi. Qatorlar
// skriptga nisbatan.
func CheckText(fsys fs.FS, src string, w Where) []Problem {
	ix := newPlaceIndex(fsys, treeReader(fsys))
	modules := readModules(fsys)
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		reg = nil
	}
	return scriptProblems("", append(ix.check(modules, src, w), newFieldChecks(reg, modules).check(src, w)...), nil)
}

// DirFS - sxema papkalari (asos va qatlamlar) app.yaml `packages:` paketlari bilan bitta körinişda.
func DirFS(dirs ...string) (fs.FS, error) { return DraftFS(nil, nil, dirs...) }

// DraftFS - DirFS, lekin hali diskka yozilmagan özgariş bilan: drafts eng ustida turadi, removed esa eng yuqori papkadan olib
// taşlangan. Paketlar röyxati va şartnomasi ham şular bilan tekşiriladi.
func DraftFS(drafts map[string][]byte, removed []string, dirs ...string) (fs.FS, error) {
	top, gone := fstest.MapFS{}, map[string]bool{}
	for p, data := range drafts {
		top[p] = &fstest.MapFile{Data: data, Mode: 0o644}
	}
	shadow := maps.Clone(top) // olib taşlangan fayl paketlar uçun - böş fayl
	for _, p := range removed {
		gone[p], shadow[p] = true, &fstest.MapFile{Mode: 0o644}
	}
	all, _, err := metadata.ExpandLayersDraft(dirs, shadow)
	if err != nil {
		return nil, err
	}
	layers := make([]fs.FS, len(all), len(all)+1)
	for i, d := range all {
		layers[i] = os.DirFS(d)
	}
	if n := len(layers) - 1; len(gone) > 0 && n >= 0 {
		layers[n] = withoutFS{layers[n], gone}
	}
	if len(top) > 0 {
		layers = append(layers, top)
	}
	if len(layers) == 1 {
		return layers[0], nil
	}
	return metadata.NewOverlayFS(layers...), nil
}

// withoutFS - fs.FS, hidden dagi fayllarsiz.
type withoutFS struct {
	fs.FS
	hidden map[string]bool
}

func (w withoutFS) Open(name string) (fs.File, error) {
	if w.hidden[name] {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return w.FS.Open(name)
}

func (w withoutFS) ReadDir(name string) ([]fs.DirEntry, error) {
	ents, err := fs.ReadDir(w.FS, name)
	return slices.DeleteFunc(ents, func(e fs.DirEntry) bool { return w.hidden[path.Join(name, e.Name())] }), err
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

func checkFile(fsys fs.FS, rel string, modules map[string]string, ix *placeIndex, tree func(string) *yaml.Node, fc *fieldChecks) []Problem {
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return nil
	}
	ext := strings.ToLower(path.Ext(rel))
	if ext != ".yaml" && ext != ".yml" && len(ix.files[path.Clean(rel)]) > 0 {
		ext = ".tengo" // `script:` kengaytmani çeklamaydi
	}
	switch ext {
	case ".tengo":
		name := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
		switch dir, _, _ := strings.Cut(rel, "/"); {
		case path.Dir(rel) == "modules":
			return scriptProblems(rel, append(businesslogic.CheckModule(modules, name, string(data)), fc.check(string(data))...), nil)
		case dir == "tests": // ost papkalari ham
			return scriptProblems(rel, businesslogic.CheckScriptAt(modules, string(data), businesslogic.ScriptPlace{Context: "test", Sections: testGlobals}, nil), nil)
		}
		// Skript uni ulagan joy (`script: x.tengo`) turi böyiça tekşiriladi; heç kim ulamagan bölsa - hamma nomlar bilan.
		at := ix.files[path.Clean(rel)]
		if len(at) == 0 {
			at = []Where{{}}
		}
		var ps []businesslogic.ScriptProblem
		for _, w := range at {
			ps = append(ps, ix.check(modules, string(data), w)...)
		}
		return distinct(scriptProblems(rel, append(ps, fc.check(string(data), at...)...), nil))
	case ".yaml", ".yml":
		root := tree(rel)
		if root == nil {
			return nil
		}
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		var out []Problem
		for _, sc := range Scripts(root, rel) {
			if sc.File != "" {
				continue // `script: x.tengo` - öz faylida tekşiriladi
			}
			if fileOnlyRe.MatchString(sc.Node.Value) {
				out = append(out, Problem{Path: rel, Line: sc.Node.Line, Column: sc.Node.Column, Severity: "error",
					Message: sc.Where.Key + ": bu yerga fayl yöli emas, skript matni yoziladi (" + strings.TrimSpace(sc.Node.Value) + ")"})
				continue
			}
			out = append(out, scriptProblems(rel, append(ix.check(modules, sc.Node.Value, sc.Where), fc.check(sc.Node.Value, sc.Where)...), func(line, col int) (int, int) {
				return ScriptPos(sc.Node, lines, line, col)
			})...)
		}
		return distinct(out)
	}
	return nil
}

// distinct - bitta matn bir neça joyda işlatilsa (umumiy `.tengo`, YAML langari) bir xil xabar bir marta aytiladi.
func distinct(ps []Problem) []Problem {
	var out []Problem
	for _, p := range ps {
		if !slices.ContainsFunc(out, func(q Problem) bool {
			return q.Line == p.Line && q.Column == p.Column && q.Message == p.Message
		}) {
			out = append(out, p)
		}
	}
	return out
}

func scriptProblems(rel string, ps []businesslogic.ScriptProblem, pos func(line, col int) (int, int)) []Problem {
	out := make([]Problem, 0, len(ps))
	for _, p := range ps {
		x := Problem{Path: rel, Line: p.Line, Column: p.Column, Severity: "error", Name: p.Name, Message: p.Message, Script: true, Contexts: p.Contexts}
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
	if line > 1 && n.Style&yaml.LiteralStyle == 0 {
		return n.Line, n.Column // `>` va qoştirnoqda qatorlar fayldagidek emas: skript boşi körsatiladi
	}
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

// fileOnlyRe - skript örniga yozilgan yolğiz fayl yöli.
var fileOnlyRe = regexp.MustCompile(`^\s*[\w./\\-]+\.tengo\s*$`)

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
	for _, e := range entries(n) {
		if e.key == key {
			return e.value
		}
	}
	return nil
}

// deref - alias (`*nom`) örniga u körsatgan tugun.
func deref(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}

type entry struct {
	key   string
	value *yaml.Node
}

// entries - xaritaning kalitlari köringan maʼnosi böyiça: aliaslar oçilgan, `<<` bilan qöşilganlari ham (öz kaliti ustun).
func entries(n *yaml.Node) []entry {
	var merge func(n *yaml.Node, depth int) []entry
	merge = func(n *yaml.Node, depth int) []entry {
		n = deref(n)
		if n == nil || n.Kind != yaml.MappingNode || depth > 8 {
			return nil
		}
		out := make([]entry, 0, len(n.Content)/2)
		var bases []*yaml.Node
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], deref(n.Content[i+1])
			switch {
			case k.Tag != "!!merge":
				out = append(out, entry{k.Value, v})
			case v.Kind == yaml.SequenceNode:
				bases = append(bases, v.Content...)
			default:
				bases = append(bases, v)
			}
		}
		for _, b := range bases {
			for _, e := range merge(b, depth+1) {
				if !slices.ContainsFunc(out, func(x entry) bool { return x.key == e.key }) {
					out = append(out, e)
				}
			}
		}
		return out
	}
	return merge(n, 0)
}
