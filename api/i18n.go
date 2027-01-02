package api

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// Interfeys tillari (2026-09-19, qarang CLAUDE.md "Til (i18n)"). Uch qatlamdan
// (identifikatorlar / interfeys matni / biznes nomlari) shu fayl IKKINCHISINI
// beradi: kalit->matn kataloglari.
//
//   - Yadroda to'rtta katalog `go:embed` bilan ichiga o'ralgan: en (manba va
//     zaxira), ru, uz-Cyrl, uz-Latn (YANGI alifbo: ş ç ö ğ, tutuq U+02BC).
//   - Qo'shimcha til (qozoqcha, turkcha...) yadroni o'zgartirmasdan —
//     sxema repozitoriysidagi `i18n/<til>.json` fayli sifatida qo'shiladi;
//     yadro tili bilan bir xil nomli fayl uning kalitlarini QAYTA YOZADI.
//   - Standart til — Server.DefaultLang (`-lang` bayrog'i), bo'sh bo'lsa ru.

//go:embed ui/i18n/*.json
var i18nFiles embed.FS

// coreLanguages — yadro tillari tanlagichdagi tartibda va o'z tilidagi nomi.
var coreLanguages = []struct{ Tag, Name string }{
	{"ru", "Русский"},
	{"uz-Latn", "Özbekça"},
	{"uz-Cyrl", "Ўзбекча"},
	{"en", "English"},
}

// DefaultLanguage — o'rnatishda til tanlanmagandagi standart (foydalanuvchi
// qarori, 2026-09-19: ruscha).
const DefaultLanguage = "ru"

var langTagRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

type languageJSON struct {
	Tag  string `json:"tag"`
	Name string `json:"name"`
	Pack bool   `json:"pack,omitempty"`
}

// packCatalog — sxema repozitoriysidagi `i18n/<tag>.json` (bo'lmasa nil).
func (s *Server) packCatalog(tag string) map[string]string {
	if s.PackFS == nil {
		return nil
	}
	data, err := fs.ReadFile(s.PackFS, "i18n/"+tag+".json")
	if err != nil {
		return nil
	}
	var m map[string]string
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	return m
}

func coreCatalog(tag string) map[string]string {
	data, err := i18nFiles.ReadFile("ui/i18n/" + tag + ".json")
	if err != nil {
		return nil
	}
	var m map[string]string
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	return m
}

func (s *Server) languages() []languageJSON {
	var out []languageJSON
	core := map[string]bool{}
	for _, l := range coreLanguages {
		core[l.Tag] = true
		out = append(out, languageJSON{Tag: l.Tag, Name: l.Name})
	}
	if s.PackFS != nil {
		if entries, err := fs.ReadDir(s.PackFS, "i18n"); err == nil {
			var packs []languageJSON
			for _, e := range entries {
				tag := strings.TrimSuffix(e.Name(), ".json")
				if e.IsDir() || tag == e.Name() || core[tag] || !langTagRe.MatchString(tag) {
					continue
				}
				name := tag
				if m := s.packCatalog(tag); m != nil && m["_name"] != "" {
					name = m["_name"]
				}
				packs = append(packs, languageJSON{Tag: tag, Name: name, Pack: true})
			}
			slices.SortFunc(packs, func(a, b languageJSON) int { return strings.Compare(a.Tag, b.Tag) })
			out = append(out, packs...)
		}
	}
	return out
}

func (s *Server) defaultLang() string {
	want := s.DefaultLang
	if want == "" {
		want = DefaultLanguage
	}
	for _, l := range s.languages() {
		if l.Tag == want {
			return want
		}
	}
	return DefaultLanguage
}

// GET /api/v1/i18n — mavjud tillar va standart til (autentifikatsiyasiz:
// parol so'rovining o'zi ham tarjima qilinishi kerak).
func (s *Server) handleI18nIndex(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"default": s.defaultLang(), "languages": s.languages()})
}

// GET /api/v1/i18n/{file} — `<tag>.json`: yadro katalogi + sxema paketi
// (paket kalitlari ustun).
func (s *Server) handleI18nCatalog(w http.ResponseWriter, r *http.Request) {
	tag := strings.TrimSuffix(r.PathValue("file"), ".json")
	if r.PathValue("file") == tag || !langTagRe.MatchString(tag) {
		writeError(w, fmt.Errorf("%w: til %q", storage.ErrNotFound, r.PathValue("file")))
		return
	}
	a := s.catalogAsset(tag)
	if a == nil {
		writeError(w, fmt.Errorf("%w: til %q", storage.ErrNotFound, tag))
		return
	}
	a.serve(w, r, "application/json; charset=utf-8")
}

// catalogAsset - tayyor katalog (til yöq - nil). Sxema paketi Konfiguratorda özgarişi mumkin: matn har safar yiğiladi, siqilgan
// nusxa esa u özgargandagina yangilanadi.
func (s *Server) catalogAsset(tag string) *asset {
	core, pack := coreCatalog(tag), s.packCatalog(tag)
	if core == nil && pack == nil {
		return nil
	}
	merged := make(map[string]string, len(core)+len(pack))
	for k, v := range core {
		merged[k] = v
	}
	for k, v := range pack {
		merged[k] = v
	}
	data, _ := json.Marshal(merged) // map[string]string: xato bölmaydi, kalitlar tartibli
	if old, ok := s.catalogs.Load(tag); ok && bytes.Equal(old.(*asset).data, data) {
		return old.(*asset)
	}
	a := newAsset(data)
	s.catalogs.Store(tag, a)
	return a
}
