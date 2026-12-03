package api

import (
	"bytes"
	"fmt"
	"net/http"

	"gopkg.in/yaml.v3"
)

// Konfigurator: obyekt xossalari oynasining "Основные" vkladkasi (2026-12-03, 1C "Свойства объекта" ko'rinishi).
//
//	GET /api/v1/configurator/object/{kind}/{name}  -> {kind, name, path, synonyms, synonyms_supported}
//	PUT /api/v1/configurator/object/{kind}/{name}  {synonyms: {til: nom}} - faqat `synonyms:` kaliti almashtiriladi
//
// Nom (identifikator) bu yerda o'zgartirilmaydi: unga havolalar (ref, post_registers, rollar, skriptlar) butun sxemada
// tarqalgan, nomni o'zgartirish alohida, kaskadli amal bo'ladi. Fayl boshqa kalitlari saqlanadi; yozilgach sxema
// tekshiriladi, xato bo'lsa eski matn qaytariladi (forma/rol dizaynerlari bilan bir xil tartib).

// synonymsUnsupported — YAML'ida `synonyms:` kaliti yo'q turlar (qat'iy yuklagich uni rad etadi).
var synonymsUnsupported = map[string]bool{"chart_of_characteristics": true, "chart_of_accounts_mapping": true}

func configuratorFolder(kind string) (string, bool) {
	for _, f := range configuratorFolders {
		if f.kind == kind {
			return f.folder, true
		}
	}
	return "", false
}

func objectFile(s *Server, r *http.Request) (full string, doc *yaml.Node, raw []byte, sf schemaFiles, err error) {
	if sf, err = s.schemaFiles(); err != nil {
		return
	}
	folder, ok := configuratorFolder(r.PathValue("kind"))
	if !ok {
		err = fmt.Errorf("noma'lum obyekt turi: %s", r.PathValue("kind"))
		return
	}
	if full, err = findFile(sf, folder, r.PathValue("name")); err != nil {
		return
	}
	if raw, err = sf.Read(full); err != nil {
		return
	}
	doc = &yaml.Node{}
	if err = yaml.Unmarshal(raw, doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		err = fmt.Errorf("mavjud YAML tahlil qilinmadi")
	}
	return
}

func (s *Server) handleConfiguratorObjectGet(w http.ResponseWriter, r *http.Request) {
	full, doc, _, _, err := objectFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	kind := r.PathValue("kind")
	syn := yamlTopValue(doc, "synonyms")
	if syn == nil {
		syn = map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "name": r.PathValue("name"), "path": full,
		"synonyms": syn, "synonyms_supported": !synonymsUnsupported[kind]})
}

func (s *Server) handleConfiguratorObjectPut(w http.ResponseWriter, r *http.Request) {
	full, doc, old, sf, err := objectFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	if synonymsUnsupported[r.PathValue("kind")] {
		writeError(w, fmt.Errorf("bu turdagi obyektda sinonimlar (synonyms:) yo'q"))
		return
	}
	var body struct {
		Synonyms map[string]string `json:"synonyms"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	syn := map[string]any{}
	for k, v := range body.Synonyms {
		if v != "" {
			syn[k] = v
		}
	}
	if err := setTopKey(doc.Content[0], "synonyms", syn); err != nil {
		writeError(w, err)
		return
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		writeError(w, err)
		return
	}
	_ = enc.Close()
	if err := sf.Write(full, buf.Bytes()); err != nil {
		writeError(w, fmt.Errorf("fayl yozilmadi: %w", err))
		return
	}
	if _, err := sf.Load(); err != nil {
		_ = sf.Write(full, old)
		writeError(w, fmt.Errorf("sinonimlar sxemaga mos emas (o'zgarish bekor qilindi): %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"note": "Sinonimlar yozildi va sxema TO'G'RI ekani tekshirildi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing."})
}
