package api

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"sort"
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
//     "min/vs" tarqatmasi dastur içida (`ui/monaco/monaco.zip`, 2026-12-26 gaça
//     taşqi CDN'dan yuklanardi), Konfigurator ham internetsiz işlaydi.
//     Tengo tili uchun Monarch tokenizeri — yangi til EMAS, mavjud (2026-09-05
//     muzlatilgan) Tengo sintaksisini bo'yash.
//   - Forma dizayneri (2026-09-18) — QURILDI: Catalog/Document YAML'ining
//     `form:` bo'limi (metadata/form.go) + configurator_form.go. Faqat
//     sarlavha maydonlarini guruhlash va tabel ustunlari TARTIBI (qarang
//     CLAUDE.md, "Forma dizayneri").

// errConfiguratorDisabled — SchemaDir bo'sh (standalone/embed rejimi).
var errConfiguratorDisabled = errors.New("konfigurator bu rejimda mavjud emas — sxema disk papkasi berilmagan (faqat 'irmoq run -schema <papka>' yoki bazadagi konfiguratsiya qatlami bilan ishlaydi)")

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
	names               func(*metadata.SchemaRegistry) []string
}{
	{"catalog", "catalogs", "Catalogs", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Catalogs) }},
	{"document", "documents", "Documents", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Documents) }},
	{"register", "registers", "Registers", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Registers) }},
	{"chart_of_accounts", "charts", "Charts of Accounts", func(r *metadata.SchemaRegistry) []string { return mapNames(r.ChartsOfAccounts) }},
	{"accounting_register", "accounting_registers", "Accounting Registers", func(r *metadata.SchemaRegistry) []string { return mapNames(r.AccountingRegisters) }},
	{"information_register", "information_registers", "Information Registers", func(r *metadata.SchemaRegistry) []string { return mapNames(r.InformationRegisters) }},
	{"subconto_type", "subconto_types", "Subconto Types", func(r *metadata.SchemaRegistry) []string { return mapNames(r.SubcontoTypes) }},
	{"report", "reports", "Reports", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Reports) }},
	{"dashboard", "dashboards", "Dashboards", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Dashboards) }},
	{"task", "tasks", "Tasks", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Tasks) }},
	{"processor", "processors", "Processors", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Processors) }},
	{"chart_of_characteristics", "charts_of_characteristics", "Charts of Characteristics", func(r *metadata.SchemaRegistry) []string { return mapNames(r.ChartsOfCharacteristics) }},
	{"chart_of_calculations", "charts_of_calculations", "Charts of Calculations", func(r *metadata.SchemaRegistry) []string { return mapNames(r.ChartsOfCalculations) }},
	{"calculation_register", "calculation_registers", "Calculation Registers", func(r *metadata.SchemaRegistry) []string { return mapNames(r.CalculationRegisters) }},
	{"chart_of_accounts_mapping", "chart_of_accounts_mappings", "Chart Mappings", func(r *metadata.SchemaRegistry) []string { return mapNames(r.ChartsOfAccountsMappings) }},
	{"role", "roles", "Roles", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Roles) }},
	{"journal", "journals", "Journals", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Journals) }},
	{"subsystem", "subsystems", "Subsystems", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Subsystems) }},
	{"http_service", "http_services", "HTTP Services", func(r *metadata.SchemaRegistry) []string { return mapNames(r.HTTPServices) }},
	{"chart", "bi_charts", "BI Charts", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Charts) }},
	{"dataset", "datasets", "Datasets", func(r *metadata.SchemaRegistry) []string { return mapNames(r.Datasets) }},
	{"exchange_plan", "exchange_plans", "Exchange Plans", func(r *metadata.SchemaRegistry) []string { return mapNames(r.ExchangePlans) }},
	{"scheduled_job", "scheduled", "Scheduled Jobs", func(r *metadata.SchemaRegistry) []string { return mapNames(r.ScheduledJobs) }},
	{"update_handler", "updates", "Update Handlers", func(r *metadata.SchemaRegistry) []string { return mapNames(r.UpdateHandlers) }},
	{"document_extension", "extensions", "Document Extensions", func(r *metadata.SchemaRegistry) []string { return mapNames(r.DocumentExtensions) }},
}

// configuratorHidden - daraxtda ataylab körsatilmaydigan turlar va sababi. Yuklagiçga yangi tur qöşilsa, u
// configuratorFolders ga yoki şu yerga yoziladi (TestConfiguratorTree_CoversLoaderKinds).
var configuratorHidden = map[string]string{
	"app":         "bitta fayl, «Umumiy» bölimidagi sozlamalar oynasida tahrirlanadi",
	"app_edition": "app.yaml ustidan yoziladigan naşr belgisi, obyekt emas",
	"constants":   "nomli obyekt emas: hamma fayl bitta röyxatga yig'iladi, matni Ctrl+P bilan oçiladi",
	"package":     "ulangan paketning öz tavsifi, konfiguratsiya obyekti emas",
}

func mapNames[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// GET /api/v1/configurator/tree — metadata daraxti, diskdagi sxemadan. pending - diskdagi sxema işlayotganidan
// farq qiladi ("▶" kerak).
func (s *Server) handleConfiguratorTree(w http.ResponseWriter, r *http.Request) {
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
	// Diskdagi (qatlamdagi) sxema: yangi, köçirilgan yoki öçirilgan obyekt "▶" gaça ham töğri körinadi (2026-12-26).
	// Sxema yuklanmasa (fayl taşqarida buzilgan) - işlayotgan reyestr.
	reg, live := s.reg(), s.reg()
	if disk, lerr := sf.Load(); lerr == nil {
		reg = disk
	}
	groups := make([]treeGroupJSON, 0, len(configuratorFolders))
	for _, f := range configuratorFolders {
		names := f.names(reg)
		items := make([]treeNodeJSON, len(names))
		for i, n := range names {
			// Haqiqiy fayl yo'li (nomi obyekt nomiga o'xshamasligi mumkin:
			// stock_by_item.yaml ichida `name: StockByItem`); topilmasa — konvensiya.
			path := f.folder + "/" + n + ".yaml"
			if rel, ferr := findObjectFile(fsys, f.kind, n); ferr == nil {
				path = rel
			}
			items[i] = treeNodeJSON{Name: n, Path: path}
		}
		groups = append(groups, treeGroupJSON{Kind: f.kind, Label: f.label, Items: items})
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": live.Version, "pending": reg.Version != live.Version, "groups": groups})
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
func writeNewSchemaFile(sf schemaFiles, folder, name, content string) error {
	rel := folder + "/" + name + ".yaml"
	if fsys, err := sf.FS(); err != nil {
		return err
	} else if _, err := fs.Stat(fsys, rel); err == nil {
		return fmt.Errorf("%w: %s allaqachon mavjud", storage.ErrDuplicate, rel)
	}
	if err := sf.Write(rel, []byte(content)); err != nil {
		return fmt.Errorf("fayl yozilmadi: %w", err)
	}
	if _, err := sf.Load(); err != nil {
		_ = sf.Remove(rel)
		return fmt.Errorf("yangi sxema noto'g'ri (fayl bekor qilindi): %w", err)
	}
	return nil
}

// POST /api/v1/configurator/catalogs {"name": "Items"} — yangi, bitta
// "title" atributli Catalog YAML fayli. Attributes bo'sh ham bo'lishi
// mumkin edi (metadata buni taqiqlamaydi), lekin amalda darhol foydali
// bo'lishi uchun boshlang'ich maydon bilan yaratiladi.
func (s *Server) handleConfiguratorNewCatalog(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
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
	if err := writeNewSchemaFile(sf, "catalogs", req.Name, content); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"name": req.Name, "path": "catalogs/" + req.Name + ".yaml",
		"note": "Yangi Catalog yozildi. ▶ (qayta yuklash) bilan kuchga kiradi: bazaga yangi jadval qo'shiladi.",
	})
}

// POST /api/v1/configurator/documents {"name": "Order"} — yangi, bitta
// "number" (string) sarlavha maydonli Document YAML fayli. Document'da
// header BO'SH bo'lishi TAQIQLANGAN (metadata/loader.go), shuning uchun
// kamida bitta boshlang'ich maydon SHART.
func (s *Server) handleConfiguratorNewDocument(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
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
	if err := writeNewSchemaFile(sf, "documents", req.Name, content); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"name": req.Name, "path": "documents/" + req.Name + ".yaml",
		"note": "Yangi Document yozildi. ▶ (qayta yuklash) bilan kuchga kiradi: bazaga yangi jadval qo'shiladi.",
	})
}

// fileRequest — GET/PUT /configurator/file so'rovi umumiy qismi.
type fileWriteRequest struct {
	Content string `json:"content"`
	// Old - tahrir boşlangan matn (yangi fayl uçun böş): fayl özgargan bölsa saqlanmaydi. Yöq bölsa tekşirilmaydi.
	Old *string `json:"old"`
}

// sameText - ikki matn bir xilmi. Muharrir BOM va qator oxirini saqlamaydi, oxirgi böş qatorni esa server qöşadi.
func sameText(a, b string) bool {
	norm := func(s string) string {
		return strings.TrimSuffix(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.TrimPrefix(s, "\ufeff")), "\n")
	}
	return norm(a) == norm(b)
}

// resolveSchemaFile — `path` query/tana parametrini (masalan
// "catalogs/Items.yaml") sxema ICHIDAGI nisbiy "/" yo'lga
// aylantiradi. Path traversal ("..") va sxemadan tashqariga chiqish
// ANIQ rad etiladi — bu endpoint hujjatlashtirilmagan, lekin haqiqiy
// fayl yozish imkoniyati berganidan, xavfsizlik tekshiruvi MAJBURIY.
func resolveSchemaFile(rawPath string) (string, error) {
	if rawPath == "" {
		return "", fmt.Errorf("\"path\" berilmagan")
	}
	clean := path.Clean(strings.ReplaceAll(rawPath, "\\", "/"))
	if path.IsAbs(clean) || filepath.IsAbs(rawPath) || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, ":") {
		return "", fmt.Errorf("noto'g'ri fayl yo'li: %q", rawPath)
	}
	// Faqat .yaml/.yml/.tengo va .md (yordam matni, B80) — boshqa (masalan .exe, .db) fayllarni
	// konfigurator orqali o'qib/yozib bo'lmaydi.
	ext := strings.ToLower(path.Ext(clean))
	if ext != ".yaml" && ext != ".yml" && ext != ".tengo" && ext != ".md" {
		return "", fmt.Errorf("faqat .yaml/.yml/.tengo/.md fayllar ochiladi: %q", rawPath)
	}
	return clean, nil
}

// GET /api/v1/configurator/file?path=catalogs/Items.yaml — xom fayl matni.
func (s *Server) handleConfiguratorFileGet(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	rel, err := resolveSchemaFile(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	b, err := sf.Read(rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeError(w, fmt.Errorf("fayl topilmadi: %s", r.URL.Query().Get("path")))
			return
		}
		writeError(w, fmt.Errorf("fayl o'qilmadi: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": rel, "content": string(b)})
}

// PUT /api/v1/configurator/file?path=catalogs/Items.yaml {"content": "..."} —
// faylni TO'LIQ almashtiradi, so'ng butun sxemani qayta yuklab validatsiya
// qiladi. Xato bo'lsa — ESKI matn qaytariladi (yozuv bekor qilinadi), diskda
// noto'g'ri sxema QOLMAYDI.
func (s *Server) handleConfiguratorFilePut(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	rel, err := resolveSchemaFile(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req fileWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	old, readErr := sf.Read(rel) // Bo'lmasa ham xato emas — bu YANGI fayl bo'lishi mumkin.
	if req.Old != nil && (readErr == nil || errors.Is(readErr, fs.ErrNotExist)) && !sameText(string(old), *req.Old) {
		writeError(w, fmt.Errorf("%w: %s siz oçganingizdan keyin özgargan", storage.ErrStaleState, rel))
		return
	}
	// Fayl oxirida qator ko'chirish bo'lsin (2026-09-24): muharrirdan kelgan matnda
	// u bo'lmasligi mumkin, git esa bunday faylni "No newline at end of file" deb belgilaydi.
	content := req.Content
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := sf.Write(rel, []byte(content)); err != nil {
		writeError(w, fmt.Errorf("fayl yozilmadi: %w", err))
		return
	}
	if _, err := sf.Load(); err != nil {
		if readErr == nil {
			_ = sf.Write(rel, old)
		} else {
			_ = sf.Remove(rel)
		}
		writeError(w, fmt.Errorf("yangi sxema noto'g'ri (o'zgarish bekor qilindi): %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":     rel,
		"problems": s.checkFiles(sf, nil, rel), // skript xatolari saqlaşni töxtatmaydi, lekin körsatiladi
		"note":     "Yozildi va sxema TO'G'RI ekani tekshirildi. Ko'rish uchun ▶ (qayta yuklash) bosing; baza tuzilishi o'zgargan bo'lsa — yangi baza kerak.",
	})
}

// newObjectTemplates — POST /configurator/objects: kind -> (papka, boshlang'ich YAML shabloni; %s — nom).
// Shablonlar minimal va YUKLANADI (validatsiyadan o'tadi); kerakli maydonlar keyin fayl muharriri orqali qo'shiladi.
var newObjectTemplates = map[string]struct{ folder, tmpl string }{
	"task":                     {"tasks", "kind: task\nname: %s\nheader:\n  - name: title\n    type: string\n    length: 200\n"},
	"processor":                {"processors", "kind: processor\nname: %s\nparams:\n  - name: note\n    type: string\n    length: 100\nscript_inline: |\n  log(\"salom: \" + params.note)\n"},
	"chart_of_characteristics": {"charts_of_characteristics", "kind: chart_of_characteristics\nname: %s\ncharacteristics:\n  - name: color\n    type: string\n    length: 30\n"},
	"register":                 {"registers", newRegisterTmpl},
	"role":                     {"roles", "kind: role\nname: %s\npermissions:\n  catalogs: {}\n"},
	"http_service":             {"http_services", "kind: http_service\nname: %s\nhandlers:\n  - method: GET\n    path: ping\n    script_inline: |\n      respond(200, {ok: true, user: request.user})\n"},
}

// newRegisterTmpl - jamğariş registri: bitta ölçov, bitta resurs. Ölçov matn turida, çünki sxemada hali maʼlumotnoma bölmasligi mumkin.
const newRegisterTmpl = `kind: register
name: %s
type: balance
# Ölçov: qoldiq nima böyiça yuritiladi. Maʼlumotnomaga bog'laş: type: ref, ref: Catalog.<Nomi> (length olinadi)
dimensions:
  - name: item
    type: string
    length: 100
lock_order: [item]
# Resurs: nima sanaladi. Qoldiq manfiy bölişi mumkin bölsa (masalan qarz) - non_negative: false
resources:
  - name: quantity
    type: decimal
    precision: 18
    scale: 3
    non_negative: true
`

type newKindRequest struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// POST /api/v1/configurator/objects {"kind": "register|task|processor|chart_of_characteristics|role|http_service", "name": "..."} —
// yangi obyekt uchun minimal YAML yozadi va butun sxemani tekshiradi (xato bo'lsa fayl o'chiriladi).
func (s *Server) handleConfiguratorNewObject(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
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
		writeError(w, fmt.Errorf("noma'lum kind %q (register, task, processor, chart_of_characteristics, role, http_service)", req.Kind))
		return
	}
	if err := validateNewName(req.Name); err != nil {
		writeError(w, err)
		return
	}
	if err := writeNewSchemaFile(sf, tpl.folder, req.Name, fmt.Sprintf(tpl.tmpl, req.Name)); err != nil {
		writeError(w, err)
		return
	}
	note := "Yangi obyekt yozildi. ▶ (qayta yuklash) bilan kuchga kiradi; kerak bo'lsa bazaga yangi jadval qo'shiladi."
	if req.Kind == "processor" || req.Kind == "role" || req.Kind == "http_service" {
		note = "Yangi obyekt yozildi. ▶ (qayta yuklash) bilan darhol kuchga kiradi."
	}
	writeJSON(w, http.StatusCreated, map[string]any{"name": req.Name, "path": tpl.folder + "/" + req.Name + ".yaml", "note": note})
}
