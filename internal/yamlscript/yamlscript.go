// Package yamlscript YAML faylidagi bitta skript matnini almaştiradi (O104): faylning qolgan hamma qatori - izohlar, böş qatorlar,
// kalitlar tartibi, yozuv uslubi - bayt-bayt özgarişsiz qoladi. Joyi qatorlar böyiça topilmaydigan yozuvlarda (`{a: b}` içida,
// `- script:` bilan boşlangan element) butun daraxt qayta yoziladi: izohlar qoladi, böş qatorlar yöqoladi.
// Har natija qayta öqilib, kutilgan daraxt bilan solişturiladi - mos kelmasa xato qaytadi, fayl buzilmaydi.
package yamlscript

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// ErrShared - joy langar (`&a`/`*a`) yoki `<<` orqali keladi: bitta matn bir neça joyniki, uni faqat YAML matnida özgartiriş mumkin.
var ErrShared = errors.New("bu skript YAML langari (&, *, <<) orqali ulangan - uni YAML matnida özgartiring")

// Text - skriptning faylda turadigan körinişi: LF, oxirida bitta qator köçiriş; faqat böş joydan iborat matn - "".
func Text(code string) string {
	code = strings.ReplaceAll(strings.ReplaceAll(code, "\r\n", "\n"), "\r", "\n")
	if strings.TrimSpace(code) == "" {
		return ""
	}
	return strings.TrimRight(code, " \t\n") + "\n"
}

// Lookup - yöl böyiça tugun: xarita kaliti yoki röyxat elementi raqami (0 dan). Yöl langardan ötsa ErrShared, joy yöq bölsa nil.
func Lookup(root *yaml.Node, path []string) (*yaml.Node, error) {
	n := root
	for i, step := range path {
		if n.Kind == yaml.AliasNode {
			return nil, ErrShared
		}
		next := child(n, step)
		if next == nil {
			if merged(n, path[i:]) {
				return nil, ErrShared
			}
			return nil, nil
		}
		if n = next; n.Anchor != "" {
			return nil, ErrShared // langarli tugun içidagi matn ham boşqa joyda takrorlanadi
		}
	}
	if n.Kind == yaml.AliasNode {
		return nil, ErrShared
	}
	return n, nil
}

// Find - Lookup'ning faqat öqiş uçun körinişi: langar orqali kelgan tugun ham topiladi; `<<` ga qaralmaydi.
func Find(root *yaml.Node, path []string) *yaml.Node {
	n := root
	for _, step := range path {
		if n = child(n, step); n == nil {
			return nil
		}
		if n.Kind == yaml.AliasNode {
			n = n.Alias
		}
	}
	return n
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" }

func child(n *yaml.Node, step string) *yaml.Node {
	switch n.Kind {
	case yaml.MappingNode:
		if i := keyIndex(n, step); i >= 0 {
			return n.Content[i+1]
		}
	case yaml.SequenceNode:
		if i, err := strconv.Atoi(step); err == nil && i >= 0 && i < len(n.Content) {
			return n.Content[i]
		}
	}
	return nil
}

func keyIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key && m.Content[i].Tag != "!!merge" {
			return i
		}
	}
	return -1
}

// merged - yölning qolgani `<<` bilan qöşilgan xaritada bormi.
func merged(n *yaml.Node, rest []string) bool {
	if n.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Tag != "!!merge" {
			continue
		}
		bases := []*yaml.Node{n.Content[i+1]}
		if bases[0].Kind == yaml.SequenceNode {
			bases = bases[0].Content
		}
		for _, b := range bases {
			if b.Kind == yaml.AliasNode {
				b = b.Alias
			}
			if b != nil && (child(b, rest[0]) != nil || merged(b, rest)) {
				return true
			}
		}
	}
	return false
}

func parse(raw []byte) (*yaml.Node, error) {
	doc := &yaml.Node{}
	if err := yaml.Unmarshal(raw, doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("YAML xarita (kalit: qiymat) bölişi kerak")
	}
	return doc, nil
}

// Set - path dagi skriptni almaştiradi; kalit yöq bölsa qöşadi, code böş bölsa olib taşlaydi (böş qolgan on_change bilan birga).
// Yolda faqat oxirgi kalit va uning xaritasi yetişmasligi mumkin.
func Set(raw []byte, path []string, code string) ([]byte, error) {
	code = Text(code)
	doc, err := parse(raw)
	if err != nil {
		return nil, err
	}
	old, err := Lookup(doc.Content[0], path)
	switch {
	case err != nil:
		return nil, err
	case len(path) == 0:
		return nil, errors.New("skript joyi körsatilmagan")
	case old != nil && old.Kind != yaml.ScalarNode:
		return nil, fmt.Errorf("%s - matn emas", strings.Join(path, "."))
	case old == nil && code == "":
		return raw, nil
	}
	key := path[len(path)-1]
	parent, err := Lookup(doc.Content[0], path[:len(path)-1])
	if err != nil {
		return nil, err
	}
	val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.LiteralStyle, Value: code}
	keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	t := newText(raw)
	switch {
	case parent == nil: // on_change: hali yöq
		if len(path) != 2 {
			return nil, fmt.Errorf("%s topilmadi", strings.Join(path[:len(path)-1], "."))
		}
		m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{keyNode, val}}
		t.append(append([]string{path[0] + ":"}, block(2, scalarKey(key), 4, code)...))
		doc.Content[0].Content = append(doc.Content[0].Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: path[0]}, m)
	case isNull(parent) && len(path) == 2: // `on_change:` böş yozilgan
		i := keyIndex(doc.Content[0], path[0])
		t.insert(doc.Content[0].Content[i].Line, block(2, scalarKey(key), 4, code))
		doc.Content[0].Content[i+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{keyNode, val}}
	case parent.Kind != yaml.MappingNode:
		return nil, fmt.Errorf("%s - xarita emas", strings.Join(path[:len(path)-1], "."))
	case old == nil:
		t.insertKey(parent, len(path) == 1, scalarKey(key), code)
		parent.Content = append(parent.Content, keyNode, val)
	case code == "":
		owner, i := parent, keyIndex(parent, key)
		if len(path) == 2 && len(parent.Content) == 2 {
			top := keyIndex(doc.Content[0], path[0])
			if t.hasComment(doc.Content[0].Content[top], parent) { // bölimda izoh bor: kaliti böş qoladi
				if k := doc.Content[0].Content[top]; parent.Style&yaml.FlowStyle != 0 {
					t.splice(k.Line-1, k.Line, []string{scalarKey(k.Value) + ": " + parent.LineComment})
				} else {
					t.removeKey(owner, i)
				}
				doc.Content[0].Content[top+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", LineComment: parent.LineComment}
				break
			}
			owner, i = doc.Content[0], top
		}
		t.removeKey(owner, i)
		owner.Content = append(owner.Content[:i], owner.Content[i+2:]...)
	default:
		i := keyIndex(parent, key)
		t.replaceValue(parent, i, code)
		*parent.Content[i+1] = yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.LiteralStyle, Value: code,
			LineComment: old.LineComment, HeadComment: old.HeadComment, FootComment: old.FootComment}
	}
	return t.finish(doc)
}

// Append - yuqori darajadagi list röyxatiga yangi element: {nameKey: name, scriptKey: code}.
func Append(raw []byte, list, nameKey, name, scriptKey, code string) ([]byte, error) {
	code = Text(code)
	doc, err := parse(raw)
	if err != nil {
		return nil, err
	}
	seq, err := Lookup(doc.Content[0], []string{list})
	if err != nil {
		return nil, err
	}
	item := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: nameKey}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: name},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: scriptKey}, {Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.LiteralStyle, Value: code}}}
	lines := func(dash int) []string {
		pad := strings.Repeat(" ", dash)
		return append([]string{pad + "- " + nameKey + ": " + scalarKey(name)}, block(dash+2, scriptKey, dash+4, code)...)
	}
	t := newText(raw)
	switch {
	case seq == nil:
		t.append(append([]string{list + ":"}, lines(2)...))
		doc.Content[0].Content = append(doc.Content[0].Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: list},
			&yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{item}})
	case isNull(seq):
		i := keyIndex(doc.Content[0], list)
		t.insert(doc.Content[0].Content[i].Line, lines(2))
		doc.Content[0].Content[i+1] = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{item}}
	case seq.Kind != yaml.SequenceNode:
		return nil, fmt.Errorf("%s - röyxat emas", list)
	default:
		if len(seq.Content) > 0 && seq.Style&yaml.FlowStyle == 0 {
			dash := seq.Column - 1
			t.insert(t.end(t.lastLine(seq), dash), lines(dash))
		}
		seq.Content = append(seq.Content, item)
	}
	return t.finish(doc)
}

// text - faylning qatorlari va ulardagi bitta almaştiriş.
type text struct {
	lines []string // qator oxiri belgisi bilan
	eol   string
	out   []string // nil - qatorlar böyiça bölmadi
	multi bool     // `---` bilan bir neça hujjat: daraxt faqat birinçisi, qayta yozilsa qolgani yöqoladi
	bom   bool
}

const bom = "\ufeff"

// withBOM - asl faylda BOM bölsa, u natijada ham bitta bölib qoladi.
func (t *text) withBOM(out []byte) []byte {
	if !t.bom || bytes.HasPrefix(out, []byte(bom)) {
		return out
	}
	return append([]byte(bom), out...)
}

func newText(raw []byte) *text {
	t := &text{lines: splitLines(string(raw)), eol: "\n", bom: bytes.HasPrefix(raw, []byte(bom))}
	if len(t.lines) > 0 && strings.HasSuffix(t.lines[0], "\r\n") {
		t.eol = "\r\n"
	}
	dec, next := yaml.NewDecoder(bytes.NewReader(raw)), yaml.Node{}
	_ = dec.Decode(&next)
	t.multi = !errors.Is(dec.Decode(&next), io.EOF)
	return t
}

// splitLines - matn qatorlari YAML öquvçisi sanagandek: yolğiz CR va Unicode qator belgilari (NEL, LS, PS) ham qator tugatadi,
// aks holda tugun qatori raqami röyxatdan taşqariga çiqardi.
func splitLines(s string) []string {
	var out []string
	from := 0
	for i, r := range s {
		if r == '\n' || r == '\r' && !strings.HasPrefix(s[i+1:], "\n") || r == '\u0085' || r == '\u2028' || r == '\u2029' {
			to := i + utf8.RuneLen(r)
			out, from = append(out, s[from:to]), to
		}
	}
	if from < len(s) {
		out = append(out, s[from:])
	}
	return out
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

func isBlank(line string) bool { return strings.TrimSpace(line) == "" }

// end - from qatoridan boşlangan bölak tugagan joy (undan keyingi qator raqami): column dan çuqurroq qatorlar, oxiridagi böş
// qatorlarsiz.
func (t *text) end(from, column int) int {
	last := from
	for i := from + 1; i < len(t.lines); i++ {
		if isBlank(t.lines[i]) {
			continue
		}
		if indentOf(t.lines[i]) <= column {
			break
		}
		last = i
	}
	return last + 1
}

// lastLine - tugun içidagi eng oxirgi tugun boşlangan qator.
func (t *text) lastLine(n *yaml.Node) int {
	last := n.Line - 1
	for _, c := range n.Content {
		last = max(last, t.lastLine(c))
	}
	return last
}

// valueEnd - skalyar qiymat tugagan qatordan keyingisi; -1 - qatorlar böyiça aniqlab bölmaydi.
func (t *text) valueEnd(v *yaml.Node, column int) int {
	start := v.Line - 1
	if v.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return t.end(start, t.blockIndent(v, column)-1)
	}
	if t.end(start, column) != start+1 {
		return -1 // bir neça qatorli oddiy yoki qöştirnoqli matn
	}
	return start + 1
}

// blockIndent - `|` yoki `>` matnining çekinişi: belgidan keyingi son (`|2`) yoki birinçi böş bölmagan qator böyiça. Undan kam
// çekinişli qator (izoh ham) blokniki emas.
func (t *text) blockIndent(v *yaml.Node, column int) int {
	line := t.lines[v.Line-1]
	if mark := strings.TrimLeft(line[min(len(line), runeOffset(line, v.Column-1)):], "|>+-"); mark != "" && mark[0] >= '1' && mark[0] <= '9' {
		return column + int(mark[0]-'0')
	}
	for i := v.Line; i < len(t.lines); i++ {
		if isBlank(t.lines[i]) {
			continue
		}
		if n := indentOf(t.lines[i]); n > column {
			return n
		}
		break
	}
	return column + 2
}

// hasComment - m xaritasining izohi bormi: kaliti (key) qatorida yoki qatorlari orasida alohida turgan.
func (t *text) hasComment(key, m *yaml.Node) bool {
	if m.Style&yaml.FlowStyle != 0 {
		return m.LineComment != "" && t.end(key.Line-1, key.Column-1) == key.Line
	}
	if m.Line > key.Line && strings.Contains(t.lines[key.Line-1], "#") {
		return true
	}
	v := m.Content[1]
	for i := key.Line; i < t.end(key.Line-1, key.Column-1); i++ {
		inValue := i >= v.Line && v.Kind == yaml.ScalarNode && i < t.valueEnd(v, m.Column-1)
		if !inValue && strings.HasPrefix(strings.TrimSpace(t.lines[i]), "#") {
			return true
		}
	}
	return false
}

func (t *text) splice(from, to int, lines []string) {
	out := append([]string{}, t.lines[:from]...)
	if len(lines) > 0 && len(out) > 0 && !strings.HasSuffix(out[len(out)-1], "\n") {
		out[len(out)-1] += t.eol
	}
	for _, l := range lines {
		out = append(out, l+t.eol)
	}
	t.out = append(out, t.lines[to:]...)
}

func (t *text) insert(at int, lines []string) { t.splice(at, at, lines) }

func (t *text) append(lines []string) { t.insert(t.end(-1, -1), lines) }

// insertKey - xaritaning oxiriga yangi kalit.
func (t *text) insertKey(m *yaml.Node, top bool, key, code string) {
	if top {
		t.append(block(0, key, 2, code))
		return
	}
	if len(m.Content) == 0 || m.Style&yaml.FlowStyle != 0 {
		return
	}
	column := m.Column - 1
	t.insert(t.end(t.lastLine(m), column), block(column, key, column+2, code))
}

func (t *text) removeKey(m *yaml.Node, i int) {
	k, v := m.Content[i], m.Content[i+1]
	if !t.ownLine(k) {
		return
	}
	column := k.Column - 1
	to := -1
	if v.Kind == yaml.ScalarNode {
		to = t.valueEnd(v, column)
	} else if v.Style&yaml.FlowStyle == 0 && v.Kind == yaml.MappingNode {
		to = t.end(k.Line-1, column)
	}
	if to < 0 {
		return
	}
	t.splice(k.Line-1, to, nil)
}

// ownLine - kalit öz qatorining boşida turadi (`- kalit:` yoki `{kalit: ...}` emas).
func (t *text) ownLine(k *yaml.Node) bool { return indentOf(t.lines[k.Line-1]) == k.Column-1 }

func (t *text) replaceValue(m *yaml.Node, i int, code string) {
	k, v := m.Content[i], m.Content[i+1]
	if m.Style&yaml.FlowStyle != 0 || v.Line != k.Line {
		return
	}
	column := k.Column - 1
	to := t.valueEnd(v, column)
	if to < 0 {
		return
	}
	indent := column + 2
	if v.Style&yaml.LiteralStyle != 0 {
		indent = t.blockIndent(v, column)
	}
	line := t.lines[k.Line-1]
	head := line[:min(len(line), runeOffset(line, v.Column-1))]
	if isNull(v) { // `kalit:` - qiymat ustuni yöq, izoh bölsa undan keyin turadi
		head = line[:min(len(line), runeOffset(line, k.Column-1))] + scalarKey(k.Value) + ": "
	}
	lines := block(column, "", indent, code)
	lines[0] = head + strings.TrimPrefix(strings.TrimLeft(lines[0], " "), ": ")
	if c := strings.TrimSpace(v.LineComment); c != "" {
		lines[0] += " " + c
	} else if c := strings.TrimSpace(k.LineComment); c != "" {
		lines[0] += " " + c
	}
	t.splice(k.Line-1, to, lines)
}

// runeOffset - n-belgining bayt örni (yaml ustunlarni belgilarda sanaydi).
func runeOffset(s string, n int) int {
	for i := range s {
		if n == 0 {
			return i
		}
		n--
	}
	return len(s)
}

// block - `kalit: |` va matn qatorlari. Matn böş joy yoki tab bilan boşlansa çekiniş soni oçiq yoziladi (`|2`).
func block(column int, key string, indent int, code string) []string {
	head := strings.Repeat(" ", column) + key + ": |"
	if s := strings.TrimLeft(code, "\n"); strings.HasPrefix(s, " ") || strings.HasPrefix(s, "\t") {
		head += strconv.Itoa(indent - column)
	}
	out := []string{head}
	for _, l := range strings.Split(strings.TrimSuffix(code, "\n"), "\n") {
		if l != "" {
			l = strings.Repeat(" ", indent) + l
		}
		out = append(out, l)
	}
	return out
}

// scalarKey - nom YAML'da qöştirnoqsiz yozilsa özgarib ketadigan bölsa (`on`, `1`, `a: b`) - qöştirnoqda.
func scalarKey(s string) string {
	b, err := yaml.Marshal(s)
	if err != nil {
		return strconv.Quote(s)
	}
	return strings.TrimSpace(string(b))
}

// finish - qatorlar böyiça natija want bilan bir xil öqilsa şu, aks holda daraxtning özi qayta yoziladi.
func (t *text) finish(want *yaml.Node) ([]byte, error) {
	if t.out != nil {
		out := t.withBOM([]byte(strings.Join(t.out, "")))
		if got, err := parse(out); err == nil && same(got, want) {
			return out, nil
		}
	}
	if t.multi {
		return nil, errors.New("faylda bir neça YAML hujjat (---) bor - skriptni YAML matnida özgartiring")
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(want); err != nil {
		return nil, err
	}
	_ = enc.Close()
	out := t.withBOM(buf.Bytes())
	if got, err := parse(out); err != nil || !same(got, want) {
		return nil, errors.New("skriptni YAML'ga xatosiz yozib bölmadi - uni YAML matnida özgartiring")
	}
	if t.eol == "\n" {
		return out, nil
	}
	return bytes.ReplaceAll(out, []byte("\n"), []byte(t.eol)), nil
}

// same - ikki daraxtning maʼnosi bir xilmi (izoh va yozuv uslubi hisobga olinmaydi).
func same(a, b *yaml.Node) bool {
	if a.Kind != b.Kind || a.Value != b.Value || a.Anchor != b.Anchor || a.ShortTag() != b.ShortTag() || len(a.Content) != len(b.Content) {
		return false
	}
	for i := range a.Content {
		if !same(a.Content[i], b.Content[i]) {
			return false
		}
	}
	return true
}
