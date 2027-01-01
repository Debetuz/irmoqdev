package api

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfiguratorda yordam matnlari (B80, 2026-12-07): obyekt oynasidagi "Справка" vkladkasi va umumiy qo'llanma.
// Fayllar `help/<guruh>/<Obyekt>.<til>.md` va `help/index.<til>.md` (papka yoki bazadagi qatlam rejimida -
// schemaFiles orqali). Kuchga kirishi - "▶" (qayta yuklash) bilan, boshqa sxema o'zgarishlari kabi.
//
//	GET /api/v1/configurator/help?key=documents/Sale  -> {key, texts: {til: matn}, langs: [...]}
//	PUT /api/v1/configurator/help?key=...  {texts: {til: matn}, old?: {til: matn}} - bo'sh matn shu til faylini o'chiradi;
//	old - tahrir boşlangan matn, faylda boşqaça bölsa heç narsa yozilmaydi (409 stale_state)

var helpEditLangs = []string{"ru", "uz-Cyrl", "uz-Latn", "en"}

// helpKeyParam - "index" yoki "<guruh>/<Obyekt>" (obyekt sxemada bo'lishi shart).
func (s *Server) helpKeyParam(r *http.Request) (string, error) {
	key := r.URL.Query().Get("key")
	if key == metadata.HelpIndexKey {
		return key, nil
	}
	group, name, ok := strings.Cut(key, "/")
	if !ok {
		return "", fmt.Errorf("key: %q yoki <guruh>/<Obyekt> kutiladi", metadata.HelpIndexKey)
	}
	canon, found := s.reg().HelpObjectName(group, name)
	if !found {
		return "", fmt.Errorf("key: sxemada %s yo'q (guruhlar: %s)", key, strings.Join(metadata.HelpGroups, ", "))
	}
	return group + "/" + canon, nil
}

func (s *Server) handleConfiguratorHelpGet(w http.ResponseWriter, r *http.Request) {
	files, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	key, err := s.helpKeyParam(r)
	if err != nil {
		writeError(w, err)
		return
	}
	texts := map[string]string{}
	for _, lang := range helpEditLangs {
		data, err := files.Read(metadata.HelpPath(key, lang))
		if err == nil {
			texts[lang] = string(data)
		} else if !errors.Is(err, fs.ErrNotExist) {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": key, "texts": texts, "langs": helpEditLangs})
}

func (s *Server) handleConfiguratorHelpPut(w http.ResponseWriter, r *http.Request) {
	files, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	key, err := s.helpKeyParam(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		Texts map[string]string `json:"texts"`
		Old   map[string]string `json:"old"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	for lang, text := range req.Texts {
		if !metadata.ValidHelpLang(lang) {
			writeError(w, fmt.Errorf("til belgisi noto'g'ri: %q", lang))
			return
		}
		if len(text) > metadata.HelpMaxSize {
			writeError(w, fmt.Errorf("%s: matn juda katta (%d bayt, chegara %d)", lang, len(text), metadata.HelpMaxSize))
			return
		}
		if was, ok := req.Old[lang]; ok {
			cur, err := files.Read(metadata.HelpPath(key, lang))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				writeError(w, err)
				return
			}
			if !sameText(string(cur), was) {
				writeError(w, fmt.Errorf("%w: %s siz oçganingizdan keyin özgargan", storage.ErrStaleState, metadata.HelpPath(key, lang)))
				return
			}
		}
	}
	writes := map[string][]byte{}
	var removes []string
	for lang, text := range req.Texts {
		rel := metadata.HelpPath(key, lang)
		if strings.TrimSpace(text) == "" {
			if _, err := files.Read(rel); !errors.Is(err, fs.ErrNotExist) {
				removes = append(removes, rel)
			}
			continue
		}
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		writes[rel] = []byte(text)
	}
	// Hamma til birga: bittasi yozilmasa qolgani ham yozilmaydi (O117). Yordam sxemaga kirmaydi, şuning uçun u tekşirilmaydi.
	if _, err := swapSchemaFiles(files, writes, removes, nil, nil); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": key, "note": "▶ (qayta yuklash) dan keyin dasturda ko'rinadi"})
}
