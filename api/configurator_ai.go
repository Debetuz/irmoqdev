package api

// Konfiguratordagi SI yordamçi (B56, 2026-12-16; OneBase "ИИ-помощник в конфигураторе"): administrator so'z bilan
// tavsif beradi, model sxema fayllarini öqiydi va özgariş TAKLIF qiladi. Takliflar faqat javobda qaytadi - hech narsa
// yozilmaydi. Administrator farqni ko'rib, kerakli fayllarni belgilab "Qabul qiliş" bosadi: `apply` hammasini bir yo'la
// yozadi, butun sxemani tekşiradi, xato bo'lsa hammasini avvalgi holiga qaytaradi. Kuçga kiritiş - odatdagi "▶".
//
// Asboblar: list_files, read_file, language_reference (Tengo skript API), propose_file. propose_file har taklifdan keyin
// sxemani taklif qilingan fayllar bilan birga tekşirib, natijani modelga qaytaradi - model xatosini özi tuzatadi.
// Qulflangan naşrda asos fayliga taklif rad etiladi (B64: faqat yangi obyekt yoki kengaytma).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/metadata"
)

const (
	cfgAIMaxFile   = 256 << 10 // bitta taklif qilingan fayl
	cfgAIMaxFiles  = 40        // bitta javobda taklif qilingan fayllar
	cfgAIMaxSteps  = 30
	cfgAIReadLimit = 64 << 10 // read_file javobi
)

type cfgAIProposal struct {
	Path    string `json:"path"`
	Old     string `json:"old"` // mavjud mazmun ("" - yangi fayl)
	New     string `json:"new"`
	Created bool   `json:"created"`
}

type cfgAISession struct {
	sf        schemaFiles
	base      fs.FS
	locked    bool
	mu        sync.Mutex
	proposals map[string]*cfgAIProposal
	order     []string
}

func (c *cfgAISession) overlay() fs.FS {
	m := fstest.MapFS{}
	for p, pr := range c.proposals {
		m[p] = &fstest.MapFile{Data: []byte(pr.New), Mode: 0o644}
	}
	return metadata.NewOverlayFS(c.base, m)
}

// check - joriy takliflar bilan sxema yuklanadimi.
func (c *cfgAISession) check() error {
	_, err := metadata.LoadFS(c.overlay(), ".")
	return err
}

func (c *cfgAISession) listFiles(_ context.Context, _ json.RawMessage) (string, error) {
	var out []string
	err := fs.WalkDir(c.overlay(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if _, e := resolveSchemaFile(p); e == nil {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(out)
	return strings.Join(out, "\n"), nil
}

func (c *cfgAISession) readFile(_ context.Context, in json.RawMessage) (string, error) {
	var a struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(in, &a); err != nil {
		return "", err
	}
	rel, err := resolveSchemaFile(a.Path)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	pr := c.proposals[rel]
	c.mu.Unlock()
	if pr != nil {
		return pr.New, nil
	}
	data, err := c.sf.Read(rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("fayl yöq: %s", rel)
		}
		return "", err
	}
	if len(data) > cfgAIReadLimit {
		return string(data[:cfgAIReadLimit]) + "\n... (kesildi)", nil
	}
	return string(data), nil
}

func (c *cfgAISession) langRef(_ context.Context, in json.RawMessage) (string, error) {
	var a struct {
		Topic string `json:"topic"`
	}
	_ = json.Unmarshal(in, &a)
	return businesslogic.LangRefText(a.Topic)
}

func (c *cfgAISession) propose(_ context.Context, in json.RawMessage) (string, error) {
	var a struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(in, &a); err != nil {
		return "", err
	}
	rel, err := resolveSchemaFile(a.Path)
	if err != nil {
		return "", err
	}
	if len(a.Content) > cfgAIMaxFile {
		return "", fmt.Errorf("fayl juda katta (%d bayt, chegarasi %d)", len(a.Content), cfgAIMaxFile)
	}
	old, rerr := c.sf.Read(rel)
	if c.locked && rerr != nil && errors.Is(rerr, errLockedBaseFile) {
		return "", fmt.Errorf("%s - yopiq naşrning asos fayli: yangi obyekt yoki document_extension taklif qiling", rel)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.proposals[rel]; !ok {
		if len(c.proposals) >= cfgAIMaxFiles {
			return "", fmt.Errorf("bitta javobda %d tadan köp fayl taklif qilib bo'lmaydi", cfgAIMaxFiles)
		}
		c.order = append(c.order, rel)
	}
	pr := &cfgAIProposal{Path: rel, New: a.Content, Created: rerr != nil}
	if rerr == nil {
		pr.Old = string(old)
	}
	c.proposals[rel] = pr
	if err := c.check(); err != nil {
		return fmt.Sprintf("Taklif saqlandi (%s), lekin sxema tekşiruvidan ötmadi - tuzatib qayta taklif qiling:\n%v", rel, err), nil
	}
	return fmt.Sprintf("Taklif saqlandi (%s). Sxema tekşiruvi: OK.", rel), nil
}

func (c *cfgAISession) tools() []llm.Tool {
	return []llm.Tool{
		{Name: "list_files", Description: "List all configuration files (YAML schema objects, .tengo modules, .md help) with paths relative to the schema root.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{}}, Run: c.listFiles},
		{Name: "read_file", Description: "Read one configuration file (path from list_files). Returns your proposed version if you already proposed it.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}}, "required": []string{"path"}}, Run: c.readFile},
		{Name: "language_reference", Description: "Reference of the Tengo script API available in document posting, processors and other scripts (globals, functions). Optional `topic` narrows it.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{"topic": map[string]any{"type": "string"}}}, Run: c.langRef},
		{Name: "propose_file", Description: "Propose the FULL new content of one file (new or existing). Nothing is written: the administrator reviews and accepts. " +
			"After each proposal the whole schema is validated together with all your proposals and the result is returned - fix errors by proposing again.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"path":    map[string]any{"type": "string", "description": "Relative path, e.g. catalogs/Brands.yaml"},
				"content": map[string]any{"type": "string", "description": "Complete file content"},
			}, "required": []string{"path", "content"}}, Run: c.propose},
	}
}

const cfgAISystem = `You are the configuration assistant of IRMOQ, a business application platform. The application is described by
YAML schema files (kind: catalog, document, register, information_register, chart_of_accounts, accounting_register, report,
dashboard, processor, role, subsystem, ...) and Tengo scripts. The administrator describes a change in words; you make it as
file proposals.

Rules:
- First look: list_files, then read_file for every file you change and for a similar existing file to copy its style.
- Identifiers (names, YAML keys, Tengo) are English. Visible names go to synonyms: {ru, uz-Cyrl, uz-Latn, en}.
- Money and quantities are type: decimal with precision/scale, never float. In Tengo wrap values with decimal(...).
- Register movements: movements.<Register>.add({movement_kind: "receipt"|"expense", ...}); business errors: reject("text").
- Prefer adding a new object over changing an existing one. Do not rename or delete existing fields: data is stored under them.
- propose_file takes the COMPLETE file content. After proposing, read the validation result and fix errors.
- When done, answer briefly in the administrator's language: what you changed and why, file by file. Do not paste whole files.
Nothing is written until the administrator accepts.`

type cfgAIRequest struct {
	Prompt   string        `json:"prompt"`
	Messages []llm.Message `json:"messages"` // ixtiyoriy - oldingi suhbat
}

// POST /api/v1/configurator/ai {prompt, messages?}
func (s *Server) handleConfiguratorAI(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	var req cfgAIRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		writeError(w, errors.New("tavsif (prompt) bo'ş"))
		return
	}
	msgs := append(append([]llm.Message{}, req.Messages...), llm.Message{Role: "user", Text: req.Prompt})
	if err := validateAIMessages(msgs); err != nil {
		writeError(w, err)
		return
	}
	cfg, err := s.aiConfig(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	client, err := s.aiClient(cfg)
	if err != nil {
		writeError(w, err)
		return
	}
	base, err := sf.FS()
	if err != nil {
		writeError(w, err)
		return
	}
	sess := &cfgAISession{sf: sf, base: base, locked: s.LayerLocked && s.SchemaDir == "", proposals: map[string]*cfgAIProposal{}}
	res, err := client.Run(r.Context(), llm.Request{System: cfgAISystem, Messages: msgs, Tools: sess.tools(), MaxSteps: cfgAIMaxSteps})
	if err != nil {
		writeError(w, aiProviderError(err))
		return
	}
	out := map[string]any{"text": res.Text, "truncated": res.Truncated, "input_tokens": res.InputTokens, "output_tokens": res.OutputTokens}
	steps := make([]string, 0, len(res.Steps))
	for _, st := range res.Steps {
		steps = append(steps, aiStepSummary(st))
	}
	out["steps"] = steps
	props := make([]*cfgAIProposal, 0, len(sess.order))
	for _, p := range sess.order {
		props = append(props, sess.proposals[p])
	}
	out["proposals"] = props
	if len(props) > 0 {
		if err := sess.check(); err != nil {
			out["check"] = err.Error()
		} else {
			out["check"] = ""
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/v1/configurator/ai/apply {files: [{path, content}]} - tanlangan takliflar bir yo'la yoziladi va tekşiriladi.
func (s *Server) handleConfiguratorAIApply(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Files []struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		} `json:"files"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	if len(body.Files) == 0 || len(body.Files) > cfgAIMaxFiles {
		writeError(w, fmt.Errorf("fayllar soni 1..%d bo'lişi kerak", cfgAIMaxFiles))
		return
	}
	writes := map[string][]byte{}
	for _, f := range body.Files {
		rel, err := resolveSchemaFile(f.Path)
		if err != nil {
			writeError(w, err)
			return
		}
		if len(f.Content) > cfgAIMaxFile {
			writeError(w, fmt.Errorf("%s: fayl juda katta", rel))
			return
		}
		writes[rel] = []byte(f.Content)
	}
	if err := writeSchemaFiles(sf, writes, nil); err != nil {
		writeError(w, err)
		return
	}
	paths := make([]string, 0, len(writes))
	for p := range writes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	writeJSON(w, http.StatusOK, map[string]any{"written": paths})
}

// writeSchemaFiles - fayllarni yozadi/öçiradi va butun sxemani tekşiradi; xato bo'lsa hammasini avvalgi holiga qaytaradi.
// Qaytarilgan undo - muvaffaqiyatdan keyin ham bekor qiliş uçun (masalan qayta yuklaş rad etilsa).
func writeSchemaFiles(sf schemaFiles, writes map[string][]byte, removes []string) error {
	_, err := writeSchemaFilesUndo(sf, writes, removes)
	return err
}

func writeSchemaFilesUndo(sf schemaFiles, writes map[string][]byte, removes []string) (func(), error) {
	type undo struct {
		path string
		old  []byte // nil - fayl yöq edi
	}
	var undos []undo
	remember := func(p string) {
		old, err := sf.Read(p)
		if err != nil {
			old = nil
		}
		undos = append(undos, undo{p, old})
	}
	rollback := func() {
		for i := len(undos) - 1; i >= 0; i-- {
			u := undos[i]
			if u.old == nil {
				_ = sf.Remove(u.path)
			} else {
				_ = sf.Write(u.path, u.old)
			}
		}
	}
	for _, p := range removes {
		remember(p)
		if err := sf.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			rollback()
			return nil, err
		}
	}
	keys := make([]string, 0, len(writes))
	for p := range writes {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		remember(p)
		if err := sf.Write(p, writes[p]); err != nil {
			rollback()
			return nil, err
		}
	}
	if _, err := sf.Load(); err != nil {
		rollback()
		return nil, fmt.Errorf("sxema tekşiruvdan ötmadi: %w", err)
	}
	return rollback, nil
}
