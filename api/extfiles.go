package api

// Taşqi kontur (B55, 2026-12-16; OneBase `extform`, 1C "внешние отчёты и обработки"): mijozga xos hisobot, işlov va
// bosma şaklni asosiy konfiguratsiyaga tegmasdan administrator foydalanuvçi rejimidan bazaga yuklaydi.
//
// Fayllar sxemaning `external/` papkasida turadi: papka rejimida diskda, qatlam rejimida (standalone, B64) bazadagi
// konfiguratsiya qatlamida. Asos konfiguratsiyada `external/` papkasi yöq, şuning uçun bu fayllar faqat QÖŞADI - yetkazuvçi
// yangilanişida birlaştiriş ziddiyati bo'lmaydi. Ruxsat etilgan turlar:
//   - kind: report, kind: processor - yangi obyekt (nomi asos obyektlar bilan to'qnaşsa yuklaşda xato);
//   - kind: document_extension faqat `print_forms:` bilan (asos hujjatga bosma şakl; o'tkaziş skripti va post_* - YÖQ:
//     ular hisob mantig'ini özgartiradi, bu Konfigurator işi).
// Öçirib qöyiş - fayl `.yaml.off` nomiga ötadi (yuklovçi uni ko'rmaydi), qayta yoqiş - aksi. Har özgarişdan keyin sxema
// tekşiriladi va işlayotgan serverga darhol qöllanadi (reloadSchema); xato bo'lsa fayl avvalgi holiga qaytadi.

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

const extFileDir = "external"

var (
	extFileRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
	// errExtFileKind - taşqi faylda ruxsat etilmagan tur yoki tarkib.
	errExtFileKind = errors.New("taşqi faylda faqat kind: report, kind: processor yoki print_forms li kind: document_extension bo'lişi mumkin")
)

type extFileItem struct {
	File    string `json:"file"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Extends string `json:"extends,omitempty"`
	Enabled bool   `json:"enabled"`
	Size    int    `json:"size"`
}

// extFileHead - faylning tur va nomi (tekşiruv uçun).
type extFileHead struct {
	Kind         string   `yaml:"kind"`
	Name         string   `yaml:"name"`
	Extends      string   `yaml:"extends"`
	ScriptInline string   `yaml:"script_inline"`
	Script       string   `yaml:"script"`
	PrintForms   []any    `yaml:"print_forms"`
	PostReg      []string `yaml:"post_registers"`
	PostLed      []string `yaml:"post_ledgers"`
	PostInfo     []string `yaml:"post_info_registers"`
}

func parseExtFile(data []byte) (extFileHead, error) {
	var h extFileHead
	if err := yaml.Unmarshal(data, &h); err != nil {
		return h, fmt.Errorf("YAML o'qilmadi: %w", err)
	}
	switch h.Kind {
	case "report", "processor":
		if strings.TrimSpace(h.Script) != "" {
			return h, fmt.Errorf("%w: taşqi faylda `script:` (alohida fayl) işlatib bo'lmaydi - script_inline yozing", errExtFileKind)
		}
	case "document_extension":
		if len(h.PrintForms) == 0 || strings.TrimSpace(h.ScriptInline) != "" || h.Script != "" || len(h.PostReg)+len(h.PostLed)+len(h.PostInfo) > 0 {
			return h, fmt.Errorf("%w: document_extension faqat print_forms bilan (skript va post_* - Konfiguratorda)", errExtFileKind)
		}
	default:
		return h, errExtFileKind
	}
	if !extFileRe.MatchString(h.Name) {
		return h, fmt.Errorf("name %q noto'g'ri (lotin harfi bilan boşlanadi, harf, raqam, _)", h.Name)
	}
	return h, nil
}

func extFilePath(file string, enabled bool) string {
	p := path.Join(extFileDir, file+".yaml")
	if !enabled {
		p += ".off"
	}
	return p
}

// GET /api/v1/ext-files
func (s *Server) handleExtFileList(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	fsys, err := sf.FS()
	if err != nil {
		writeError(w, err)
		return
	}
	ents, err := fs.ReadDir(fsys, extFileDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		writeError(w, err)
		return
	}
	out := []extFileItem{}
	for _, e := range ents {
		n := e.Name()
		enabled := strings.HasSuffix(n, ".yaml")
		if !enabled && !strings.HasSuffix(n, ".yaml.off") {
			continue
		}
		file := strings.TrimSuffix(strings.TrimSuffix(n, ".off"), ".yaml")
		data, err := fs.ReadFile(fsys, path.Join(extFileDir, n))
		if err != nil {
			continue
		}
		h, _ := parseExtFile(data)
		out = append(out, extFileItem{File: file, Kind: h.Kind, Name: h.Name, Extends: h.Extends, Enabled: enabled, Size: len(data)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	writeJSON(w, http.StatusOK, out)
}

// externalExists - fayl qaysi holatda bor (yoqilgan / öçirilgan).
func extFileState(sf schemaFiles, file string) (enabled bool, data []byte, err error) {
	if d, e := sf.Read(extFilePath(file, true)); e == nil {
		return true, d, nil
	}
	if d, e := sf.Read(extFilePath(file, false)); e == nil {
		return false, d, nil
	}
	return false, nil, fmt.Errorf("%w: taşqi fayl %q", storage.ErrNotFound, file)
}

// applyExtFiles - fayllar özgarişini qöllaydi: yozadi/öçiradi, sxemani tekşiradi va qayta yuklaydi; xato bo'lsa hammasini qaytaradi.
// Yangi sxema qabul qilinib, faqat oxirgi qadamlar tugamagan bölsa (errReloadUnfinished) fayllar qoladi: ular endi amaldagi sxema.
func (s *Server) applyExtFiles(r *http.Request, sf schemaFiles, writes map[string][]byte, removes []string) error {
	rollback, err := writeSchemaFilesUndo(sf, "sxema tekşiruvdan ötmadi", writes, removes)
	if err != nil {
		return err
	}
	_, err = s.reloadSchema(r, loadOrNil(sf), false)
	if err != nil && !errors.Is(err, errReloadUnfinished) {
		return rollback(err)
	}
	return err
}

// loadOrNil - writeSchemaFilesUndo tekşirgan sxemani qayta yuklaydi (xato bo'lişi mumkin emas, bo'lsa nil - reloadSchema rad etadi).
func loadOrNil(sf schemaFiles) *metadata.SchemaRegistry {
	reg, _ := sf.Load()
	return reg
}

// POST /api/v1/ext-files {file?, content} - yangi yoki almaştiriş (fayl nomi berilmasa - obyekt nomi).
func (s *Server) handleExtFilePut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		File    string `json:"file"`
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	if len(body.Content) > 1<<20 {
		writeError(w, errors.New("fayl 1 MB dan katta"))
		return
	}
	h, err := parseExtFile([]byte(body.Content))
	if err != nil {
		writeError(w, err)
		return
	}
	file := body.File
	if file == "" {
		file = h.Name
	}
	if !extFileRe.MatchString(file) {
		writeError(w, fmt.Errorf("fayl nomi %q noto'g'ri", file))
		return
	}
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	enabled := true
	if en, _, e := extFileState(sf, file); e == nil {
		enabled = en
	}
	if !enabled {
		// öçirilgan fayl yangilanadi, lekin öçirilganligiça qoladi - sxema tekşiruvi faqat sintaksis uçun emas, yoqilganda bo'ladi
		if err := sf.Write(extFilePath(file, false), []byte(body.Content)); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"file": file, "enabled": false})
		return
	}
	if err := s.applyExtFiles(r, sf, map[string][]byte{extFilePath(file, true): []byte(body.Content)}, nil); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"file": file, "enabled": true, "kind": h.Kind, "name": h.Name})
}

// GET /api/v1/ext-files/{file} - mazmun (boşqa bazaga köçiriş uçun yuklab oliş).
func (s *Server) handleExtFileGet(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	if !extFileRe.MatchString(file) {
		writeError(w, fmt.Errorf("%w: taşqi fayl %q", storage.ErrNotFound, file))
		return
	}
	_, data, err := extFileState(sf, file)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", file+".yaml", file+".yaml"))
	_, _ = w.Write(data)
}

// DELETE /api/v1/ext-files/{file}
func (s *Server) handleExtFileDelete(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	if !extFileRe.MatchString(file) {
		writeError(w, fmt.Errorf("%w: taşqi fayl %q", storage.ErrNotFound, file))
		return
	}
	enabled, _, err := extFileState(sf, file)
	if err != nil {
		writeError(w, err)
		return
	}
	if !enabled {
		if err := sf.Remove(extFilePath(file, false)); err != nil {
			writeError(w, err)
			return
		}
	} else if err := s.applyExtFiles(r, sf, nil, []string{extFilePath(file, true)}); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/v1/ext-files/{file}/enabled {enabled}
func (s *Server) handleExtFileEnable(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	if !extFileRe.MatchString(file) {
		writeError(w, fmt.Errorf("%w: taşqi fayl %q", storage.ErrNotFound, file))
		return
	}
	enabled, data, err := extFileState(sf, file)
	if err != nil {
		writeError(w, err)
		return
	}
	if enabled != body.Enabled {
		from, to := extFilePath(file, enabled), extFilePath(file, body.Enabled)
		if err := s.applyExtFiles(r, sf, map[string][]byte{to: data}, []string{from}); err != nil {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"file": file, "enabled": body.Enabled})
}
