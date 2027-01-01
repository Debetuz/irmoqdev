package api

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfigurator: "Общие" - dastur interfeysi standartlari (2026-12-07), `kind: app` faylidagi `ui:` bo'limi.
//
//	GET /api/v1/configurator/app-ui  -> {path, values: {nav_style, theme, form_actions, density}, options: {...}}
//	PUT /api/v1/configurator/app-ui  {nav_style?, theme?, form_actions?, density?} - "" kalitni olib tashlaydi (standart)
//
// Faqat shu kalitlar almashtiriladi, `ui:` ning boshqa kalitlari (sonlar ko'rinishi ...) va faylning qolgani saqlanadi.
// app fayli bo'lmasa `app.yaml` yaratiladi. Yozilgach sxema tekshiriladi, xato bo'lsa eski holat qaytariladi.

var appUIKeys = map[string][]string{
	"nav_style":    metadata.AppNavStyles,
	"theme":        metadata.AppThemes,
	"form_actions": metadata.AppFormActions,
	"density":      metadata.AppDensities,
	"form_gap":     metadata.AppFormGaps,
}

// findAppFile - `kind: app` fayli (sxema ildizidan qidiriladi); yo'q bo'lsa "".
func findAppFile(sf schemaFiles) (string, error) {
	fsys, err := sf.FS()
	if err != nil {
		return "", err
	}
	found := ""
	err = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || found != "" {
			return err
		}
		ext := strings.ToLower(path.Ext(p))
		if d.IsDir() || (ext != ".yaml" && ext != ".yml") {
			return nil
		}
		raw, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		var head struct {
			Kind string `yaml:"kind"`
		}
		if yaml.Unmarshal(raw, &head) == nil && head.Kind == "app" {
			found = p
		}
		return nil
	})
	return found, err
}

func (s *Server) handleConfiguratorAppUIGet(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	p, err := findAppFile(sf)
	if err != nil {
		writeError(w, err)
		return
	}
	values := map[string]any{}
	if p != "" {
		raw, err := sf.Read(p)
		if err != nil {
			writeError(w, err)
			return
		}
		doc := &yaml.Node{}
		if yaml.Unmarshal(raw, doc) == nil && len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
			if ui, ok := yamlTopValue(doc, "ui").(map[string]any); ok {
				for k := range appUIKeys {
					if v, ok := ui[k]; ok {
						values[k] = fmt.Sprint(v) // form_gap: 6 - son, tanlov röyxati esa matn
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "values": values, "options": appUIKeys})
}

func (s *Server) handleConfiguratorAppUIPut(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	var req map[string]any // {kalit: qiymat, "old": {kalit: oçilgandagi qiymat}}; old ixtiyoriy
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	was, _ := req["old"].(map[string]any)
	delete(req, "old")
	body := map[string]string{}
	for k, v := range req {
		s, ok := v.(string)
		if !ok {
			writeError(w, fmt.Errorf("%s: qiymat matn bölişi kerak", k))
			return
		}
		body[k] = s
	}
	for k, v := range body {
		opts, ok := appUIKeys[k]
		if !ok {
			writeError(w, fmt.Errorf("%q kaliti bu yerda tahrirlanmaydi (nav_style, theme, form_actions, density, form_gap)", k))
			return
		}
		if v != "" && !oneOfStr(v, opts) {
			writeError(w, fmt.Errorf("%s: %q noma'lum - %s", k, v, strings.Join(opts, " | ")))
			return
		}
	}
	p, err := findAppFile(sf)
	if err != nil {
		writeError(w, err)
		return
	}
	var old []byte
	if p == "" {
		p = "app.yaml"
		old = []byte("kind: app\n")
	} else if old, err = sf.Read(p); err != nil {
		writeError(w, err)
		return
	}
	doc := &yaml.Node{}
	if err := yaml.Unmarshal(old, doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		writeError(w, fmt.Errorf("%s: YAML tahlil qilinmadi", p))
		return
	}
	top := doc.Content[0]
	var ui *yaml.Node
	if i := mapKey(top, "ui"); i >= 0 && top.Content[i+1].Kind == yaml.MappingNode {
		ui = top.Content[i+1]
	} else {
		ui = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if i >= 0 {
			top.Content[i+1] = ui
		} else {
			top.Content = append(top.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "ui"}, ui)
		}
	}
	values, _ := yamlTopValue(doc, "ui").(map[string]any)
	for _, k := range sortedMapKeys(toAnyMap(body)) {
		if old, ok := was[k]; ok && appUIText(values[k]) != appUIText(old) {
			writeError(w, fmt.Errorf("%w: %s faylidagi ui.%s siz oçganingizdan keyin özgargan", storage.ErrStaleState, p, k))
			return
		}
		if err := setTopKey(ui, k, body[k]); err != nil {
			writeError(w, err)
			return
		}
	}
	if len(ui.Content) == 0 { // bo'sh ui: - olib tashlanadi
		if i := mapKey(top, "ui"); i >= 0 {
			top.Content = append(top.Content[:i], top.Content[i+2:]...)
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		writeError(w, err)
		return
	}
	_ = enc.Close()
	if err := writeSchemaFile(sf, p, buf.Bytes(), "o'zgarish sxemaga mos emas (bekor qilindi)"); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "note": "Yozildi va sxema TO'G'RI ekani tekshirildi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing."})
}

func appUIText(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func oneOfStr(v string, list []string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func toAnyMap(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
