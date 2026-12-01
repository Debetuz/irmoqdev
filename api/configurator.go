package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfigurator (2026-09-18) — sxemani (YAML/Tengo) brauzerdan ko'rish va
// tahrirlash uchun BIRINCHI qadam: metadata daraxti, yangi Catalog/Document
// qo'shish, fayl matnini o'qish/yozish.
//
// MUHIM CHEKLOVLAR (ataylab, foydalanuvchi bilan muhokamadan keyin):
//
//   - Manba HAMON YAML fayllar — Konfigurator ularni o'qiydi va yozadi,
//     bazaga (Postgres/SQLite) YO'Q. Git'da diff qilinadigan, versiyalash
//     mumkin bo'lgan fayl bo'lib qoladi.
//   - Yozilgan o'zgarish DARHOL kuchga kirmaydi (`s.reg()` — protsess
//     boshlanishida bir marta yuklangan, o'zgarmas). Bu — `standalone`
//     paketidagi mavjud "sxema o'zgartirilsa qayta yig'ish/ishga tushirish
//     kerak" konvensiyasining davomi (CLAUDE.md, "Bosqich D"), YANGI,
//     sinalmagan "canlı DDL o'zgartirish" xavfini ATAYLAB oldini oladi.
//   - Faqat `SchemaDir` bo'sh bo'lmaganda ishlaydi (disk papkasi mavjud
//     bo'lganda — `cmd/irmoqapi -schema <papka>`). `standalone` (go:embed,
//     o'qish-uchun-FS, tarqatiladigan .exe) rejimida — 501.
//   - Kod muharriri — Monaco Editor, lekin Node/npm/webpack'siz: tayyor
//     "min/vs" tarqatilmasi tashqi CDN'dan (`jsdelivr`, AMD `loader.js`)
//     to'g'ridan-to'g'ri yuklanadi (`ui/configurator.html`/`.js`, foydalanuvchi
//     bilan kelishilgan — qarang CLAUDE.md). Bu — FAQAT shu sahifa uchun;
//     asosiy `standalone` runtime UI (`ui/index.html`) hamon 100% offline.
//     Tengo tili uchun Monarch tokenizeri — yangi til EMAS, mavjud (2026-09-05
//     muzlatilgan) Tengo sintaksisini bo'yash.
//   - Forma dizayneri (2026-09-18) — QURILDI: Catalog/Document YAML'ining
//     `form:` bo'limi (metadata/form.go) + configurator_form.go. Faqat
//     sarlavha maydonlarini guruhlash va tabel ustunlari TARTIBI (qarang
//     CLAUDE.md, "Forma dizayneri").

// errConfiguratorDisabled — SchemaDir bo'sh (standalone/embed rejimi).
var errConfiguratorDisabled = errors.New("konfigurator bu rejimda mavjud emas — sxema disk papkasi berilmagan (faqat 'irmoqapi -schema <papka>' bilan ishlaydi)")

func (s *Server) requireSchemaDir() (string, error) {
	if s.SchemaDir == "" {
		return "", errConfiguratorDisabled
	}
	return s.SchemaDir, nil
}

// treeNodeJSON — bitta metadata obyekti (Catalog, Document, ...) daraxt
// tugunida. Path — konvensiya bo'yicha chiqarilgan fayl yo'li (masalan
// "catalogs/Items.yaml"); real fayl nomi turlicha bo'lishi mumkin (masalan
// kichik harfda) — shuning uchun Path faqat KO'RSATMA, aniq fayl
// handleConfiguratorFileGet ichida topiladi (nom bo'yicha mos fayl qidiruvi).
type treeGroupJSON struct {
	Kind  string         `json:"kind"`
	Label string         `json:"label"`
	Items []treeNodeJSON `json:"items"`
}
type treeNodeJSON struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// configuratorFolder — kind -> (papka nomi, ko'rinadigan nom). Tartib —
// AGENTS.md/README'dagi "Asosiy beshlik, keyin xalqaro kengaytmalar" bilan
// bir xil (UI shu tartibda ko'rsatadi).
var configuratorFolders = []struct {
	kind, folder, label string
}{
	{"catalog", "catalogs", "Catalogs"},
	{"document", "documents", "Documents"},
	{"register", "registers", "Registers"},
	{"chart_of_accounts", "charts", "Charts of Accounts"},
	{"accounting_register", "accounting_registers", "Accounting Registers"},
	{"information_register", "information_registers", "Information Registers"},
	{"subconto_type", "subconto_types", "Subconto Types"},
	{"report", "reports", "Reports"},
	{"dashboard", "dashboards", "Dashboards"},
	{"task", "tasks", "Tasks"},
	{"processor", "processors", "Processors"},
	{"chart_of_characteristics", "charts_of_characteristics", "Charts of Characteristics"},
	{"chart_of_calculations", "charts_of_calculations", "Charts of Calculations"},
	{"calculation_register", "calculation_registers", "Calculation Registers"},
	{"chart_of_accounts_mapping", "chart_of_accounts_mappings", "Chart Mappings"},
	{"role", "roles", "Roles"},
	{"journal", "journals", "Journals"},
	{"subsystem", "subsystems", "Subsystems"},
	{"http_service", "http_services", "HTTP Services"},
}

// GET /api/v1/configurator/tree — metadata daraxti, ALLAQACHON yuklangan
// s.reg()'dan (disk bilan qayta murojaat emas — bir xil jarayon ichida bir xil
// ma'lumot). Yangi qo'shilgan Catalog/Document daraxtda ko'rinishi uchun
// dastur qayta ishga tushishi kerak (yuqoridagi izohga qarang).
func (s *Server) handleConfiguratorTree(w http.ResponseWriter, r *http.Request) {
	schemaDir, err := s.requireSchemaDir()
	if err != nil {
		writeError(w, err)
		return
	}
	groups := make([]treeGroupJSON, 0, len(configuratorFolders))
	for _, f := range configuratorFolders {
		var names []string
		switch f.kind {
		case "catalog":
			for n := range s.reg().Catalogs {
				names = append(names, n)
			}
		case "document":
			for n := range s.reg().Documents {
				names = append(names, n)
			}
		case "register":
			for n := range s.reg().Registers {
				names = append(names, n)
			}
		case "chart_of_accounts":
			for n := range s.reg().ChartsOfAccounts {
				names = append(names, n)
			}
		case "accounting_register":
			for n := range s.reg().AccountingRegisters {
				names = append(names, n)
			}
		case "information_register":
			for n := range s.reg().InformationRegisters {
				names = append(names, n)
			}
		case "subconto_type":
			for n := range s.reg().SubcontoTypes {
				names = append(names, n)
			}
		case "report":
			for n := range s.reg().Reports {
				names = append(names, n)
			}
		case "dashboard":
			for n := range s.reg().Dashboards {
				names = append(names, n)
			}
		case "task":
			for n := range s.reg().Tasks {
				names = append(names, n)
			}
		case "processor":
			for n := range s.reg().Processors {
				names = append(names, n)
			}
		case "chart_of_characteristics":
			for n := range s.reg().ChartsOfCharacteristics {
				names = append(names, n)
			}
		case "chart_of_calculations":
			for n := range s.reg().ChartsOfCalculations {
				names = append(names, n)
			}
		case "calculation_register":
			for n := range s.reg().CalculationRegisters {
				names = append(names, n)
			}
		case "chart_of_accounts_mapping":
			for n := range s.reg().ChartsOfAccountsMappings {
				names = append(names, n)
			}
		case "role":
			for n := range s.reg().Roles {
				names = append(names, n)
			}
		case "journal":
			for n := range s.reg().Journals {
				names = append(names, n)
			}
		case "subsystem":
			for n := range s.reg().Subsystems {
				names = append(names, n)
			}
		case "http_service":
			for n := range s.reg().HTTPServices {
				names = append(names, n)
			}
		}
		sortStrings(names)
		items := make([]treeNodeJSON, len(names))
		for i, n := range names {
			// Haqiqiy fayl yo'li (nomi obyekt nomiga o'xshamasligi mumkin:
			// stock_by_item.yaml ichida `name: StockByItem`); topilmasa — konvensiya.
			path := f.folder + "/" + n + ".yaml"
			if rel, ferr := findSchemaFile(schemaDir, f.folder, n); ferr == nil {
				path = rel
			}
			items[i] = treeNodeJSON{Name: n, Path: path}
		}
		groups = append(groups, treeGroupJSON{Kind: f.kind, Label: f.label, Items: items})
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": s.reg().Version, "groups": groups})
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// newObjectRequest — POST /configurator/catalogs va /configurator/documents
// tanasi: faqat NOM (minimal, ishlaydigan boshlang'ich YAML shu nomdan
// quriladi — qolgan hamma narsa keyin fayl muharriri orqali qo'shiladi).
type newObjectRequest struct {
	Name string `json:"name"`
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func validateNewName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("nom bo'sh bo'lishi mumkin emas")
	}
	if !identRe.MatchString(name) || len(name) > 48 {
		return fmt.Errorf("nom identifikator bo'lishi kerak (harf/raqam/pastki chiziq, harf bilan boshlanadi, <=48 belgi): %q", name)
	}
	return nil
}

// writeNewSchemaFile — sxema papkasidagi <folder>/<name>.yaml fayliga
// content yozadi (fayl allaqachon bor bo'lsa — 409), so'ng BUTUN sxemani
// metadata.LoadDir bilan qayta yuklab VALIDATSIYA qiladi. Xato bo'lsa —
// yangi fayl DARHOL o'chiriladi (yarim-yozilgan/noto'g'ri sxema diskda
// qolib ketmasligi uchun) va xato qaytariladi.
func writeNewSchemaFile(schemaDir, folder, name, content string) error {
	dir := filepath.Join(schemaDir, folder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("papka yaratilmadi: %w", err)
	}
	path := filepath.Join(dir, name+".yaml")
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%w: %s allaqachon mavjud", storage.ErrDuplicate, path)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("fayl yozilmadi: %w", err)
	}
	if _, err := metadata.LoadDir(schemaDir); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("yangi sxema noto'g'ri (fayl bekor qilindi): %w", err)
	}
	return nil
}

// POST /api/v1/configurator/catalogs {"name": "Items"} — yangi, bitta
// "title" atributli Catalog YAML fayli. Attributes bo'sh ham bo'lishi
// mumkin edi (metadata buni taqiqlamaydi), lekin amalda darhol foydali
// bo'lishi uchun boshlang'ich maydon bilan yaratiladi.
func (s *Server) handleConfiguratorNewCatalog(w http.ResponseWriter, r *http.Request) {
	schemaDir, err := s.requireSchemaDir()
	if err != nil {
		writeError(w, err)
		return
	}
	var req newObjectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := validateNewName(req.Name); err != nil {
		writeError(w, err)
		return
	}
	content := fmt.Sprintf(`kind: catalog
name: %s
attributes:
  - name: title
    type: string
    length: 200
`, req.Name)
	if err := writeNewSchemaFile(schemaDir, "catalogs", req.Name, content); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"name": req.Name, "path": "catalogs/" + req.Name + ".yaml",
		"note": "Yangi Catalog diskka yozildi. Bu — baza tuzilishiga tegadigan o'zgarish: yangi baza bilan ishga tushiring (-apply-ddl).",
	})
}

// POST /api/v1/configurator/documents {"name": "Order"} — yangi, bitta
// "number" (string) sarlavha maydonli Document YAML fayli. Document'da
// header BO'SH bo'lishi TAQIQLANGAN (metadata/loader.go), shuning uchun
// kamida bitta boshlang'ich maydon SHART.
func (s *Server) handleConfiguratorNewDocument(w http.ResponseWriter, r *http.Request) {
	schemaDir, err := s.requireSchemaDir()
	if err != nil {
		writeError(w, err)
		return
	}
	var req newObjectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := validateNewName(req.Name); err != nil {
		writeError(w, err)
		return
	}
	content := fmt.Sprintf(`kind: document
name: %s
header:
  - name: number
    type: string
    length: 50
`, req.Name)
	if err := writeNewSchemaFile(schemaDir, "documents", req.Name, content); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"name": req.Name, "path": "documents/" + req.Name + ".yaml",
		"note": "Yangi Document diskka yozildi. Bu — baza tuzilishiga tegadigan o'zgarish: yangi baza bilan ishga tushiring (-apply-ddl).",
	})
}

// fileRequest — GET/PUT /configurator/file so'rovi umumiy qismi.
type fileWriteRequest struct {
	Content string `json:"content"`
}

// resolveSchemaFile — `path` query/tana parametrini (masalan
// "catalogs/Items.yaml") schemaDir ICHIDAGI haqiqiy diskdagi yo'lga
// aylantiradi. Path traversal ("..") va schemaDir'dan tashqariga chiqish
// ANIQ rad etiladi — bu endpoint hujjatlashtirilmagan, lekin haqiqiy
// fayl yozish imkoniyati berganidan, xavfsizlik tekshiruvi MAJBURIY.
func resolveSchemaFile(schemaDir, rawPath string) (string, error) {
	if rawPath == "" {
		return "", fmt.Errorf("\"path\" berilmagan")
	}
	clean := filepath.Clean(rawPath)
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("noto'g'ri fayl yo'li: %q", rawPath)
	}
	full := filepath.Join(schemaDir, clean)
	rel, err := filepath.Rel(schemaDir, full)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("fayl yo'li sxema papkasidan tashqarida: %q", rawPath)
	}
	// Faqat .yaml/.yml/.tengo — boshqa (masalan .exe, .db) fayllarni
	// konfigurator orqali o'qib/yozib bo'lmaydi.
	ext := strings.ToLower(filepath.Ext(full))
	if ext != ".yaml" && ext != ".yml" && ext != ".tengo" {
		return "", fmt.Errorf("faqat .yaml/.yml/.tengo fayllar ochiladi: %q", rawPath)
	}
	return full, nil
}

// GET /api/v1/configurator/file?path=catalogs/Items.yaml — xom fayl matni.
func (s *Server) handleConfiguratorFileGet(w http.ResponseWriter, r *http.Request) {
	schemaDir, err := s.requireSchemaDir()
	if err != nil {
		writeError(w, err)
		return
	}
	full, err := resolveSchemaFile(schemaDir, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	b, err := os.ReadFile(full)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, fmt.Errorf("fayl topilmadi: %s", r.URL.Query().Get("path")))
			return
		}
		writeError(w, fmt.Errorf("fayl o'qilmadi: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": r.URL.Query().Get("path"), "content": string(b)})
}

// PUT /api/v1/configurator/file?path=catalogs/Items.yaml {"content": "..."} —
// faylni TO'LIQ almashtiradi, so'ng butun sxemani qayta yuklab validatsiya
// qiladi. Xato bo'lsa — ESKI matn qaytariladi (yozuv bekor qilinadi), diskda
// noto'g'ri sxema QOLMAYDI.
func (s *Server) handleConfiguratorFilePut(w http.ResponseWriter, r *http.Request) {
	schemaDir, err := s.requireSchemaDir()
	if err != nil {
		writeError(w, err)
		return
	}
	full, err := resolveSchemaFile(schemaDir, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req fileWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	old, readErr := os.ReadFile(full) // Bo'lmasa ham xato emas — bu YANGI fayl bo'lishi mumkin.
	// Fayl oxirida qator ko'chirish bo'lsin (2026-09-24): muharrirdan kelgan matnda
	// u bo'lmasligi mumkin, git esa bunday faylni "No newline at end of file" deb belgilaydi.
	content := req.Content
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		writeError(w, fmt.Errorf("fayl yozilmadi: %w", err))
		return
	}
	if _, err := metadata.LoadDir(schemaDir); err != nil {
		if readErr == nil {
			_ = os.WriteFile(full, old, 0o644)
		} else {
			_ = os.Remove(full)
		}
		writeError(w, fmt.Errorf("yangi sxema noto'g'ri (o'zgarish bekor qilindi): %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": r.URL.Query().Get("path"),
		"note": "Yozildi va sxema TO'G'RI ekani tekshirildi. Ko'rish uchun ▶ (qayta yuklash) bosing; baza tuzilishi o'zgargan bo'lsa — yangi baza kerak.",
	})
}

// newObjectTemplates — POST /configurator/objects: kind -> (papka, boshlang'ich YAML shabloni; %s — nom).
// Shablonlar minimal va YUKLANADI (validatsiyadan o'tadi); kerakli maydonlar keyin fayl muharriri orqali qo'shiladi.
var newObjectTemplates = map[string]struct{ folder, tmpl string }{
	"task":                     {"tasks", "kind: task\nname: %s\nheader:\n  - name: title\n    type: string\n    length: 200\n"},
	"processor":                {"processors", "kind: processor\nname: %s\nparams:\n  - name: note\n    type: string\n    length: 100\nscript_inline: |\n  log(\"salom: \" + params.note)\n"},
	"chart_of_characteristics": {"charts_of_characteristics", "kind: chart_of_characteristics\nname: %s\ncharacteristics:\n  - name: color\n    type: string\n    length: 30\n"},
	"role":                     {"roles", "kind: role\nname: %s\npermissions:\n  catalogs: {}\n"},
	"http_service":             {"http_services", "kind: http_service\nname: %s\nhandlers:\n  - method: GET\n    path: ping\n    script_inline: |\n      respond(200, {ok: true, user: request.user})\n"},
}

type newKindRequest struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// POST /api/v1/configurator/objects {"kind": "task|processor|chart_of_characteristics|role", "name": "..."} —
// yangi obyekt uchun minimal YAML yozadi va butun sxemani tekshiradi (xato bo'lsa fayl o'chiriladi).
func (s *Server) handleConfiguratorNewObject(w http.ResponseWriter, r *http.Request) {
	schemaDir, err := s.requireSchemaDir()
	if err != nil {
		writeError(w, err)
		return
	}
	var req newKindRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	tpl, ok := newObjectTemplates[req.Kind]
	if !ok {
		writeError(w, fmt.Errorf("noma'lum kind %q (task, processor, chart_of_characteristics, role)", req.Kind))
		return
	}
	if err := validateNewName(req.Name); err != nil {
		writeError(w, err)
		return
	}
	if err := writeNewSchemaFile(schemaDir, tpl.folder, req.Name, fmt.Sprintf(tpl.tmpl, req.Name)); err != nil {
		writeError(w, err)
		return
	}
	note := "Yangi obyekt diskka yozildi. ▶ (qayta yuklash) bilan kuchga kiradi; baza tuzilishiga tegsa (task, ПВХ maydoni) — yangi baza kerak."
	if req.Kind == "processor" || req.Kind == "role" || req.Kind == "http_service" {
		note = "Yangi obyekt diskka yozildi. ▶ (qayta yuklash) bilan darhol kuchga kiradi."
	}
	writeJSON(w, http.StatusCreated, map[string]any{"name": req.Name, "path": tpl.folder + "/" + req.Name + ".yaml", "note": note})
}
