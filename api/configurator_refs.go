package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/schemarefs"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Konfigurator: obyekt ustida amallar va konfiguratsiya böyiça qidiruv (2026-12-26).
//
//	GET    /api/v1/configurator/files                              -> {files: [yöl]} (Ctrl+P)
//	GET    /api/v1/configurator/search?q=&case=1&word=1            -> {matches: [{path, line, column, text, at}], more}
//	GET    /api/v1/configurator/objects/{kind}/{name}/usages       -> {path, usages: [...], rows, users}
//	POST   /api/v1/configurator/objects/{kind}/{name}/copy   {name}
//	POST   /api/v1/configurator/objects/{kind}/{name}/rename {name, maybe: ["yöl:qator:ustun"]}
//	DELETE /api/v1/configurator/objects/{kind}/{name}
//
// Hammasi matn darajasida: YAML qayta yiğilmaydi, izoh va formatlaş saqlanadi. Natija sxemani buzsa - barça
// fayllar avvalgi holiga qaytadi (writeSchemaFiles).

const searchLimit = 500

// errRenameHasData - bazada yozuvi bor obyekt nomini özgartiriş: jadval nomi obyekt nomidan yasaladi, yozuvlar eski
// jadvalda qolib ketardi.
var errRenameHasData = errors.New("obyektda maʼlumot bor, nomini özgartirib bölmaydi (körinadigan nom - sinonimlar orqali)")

func (s *Server) handleConfiguratorFiles(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	files, err := configFiles(sf, ".yaml", ".yml", ".tengo", ".md")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

func configFiles(sf schemaFiles, exts ...string) ([]string, error) {
	fsys, err := sf.FS()
	if err != nil {
		return nil, err
	}
	return schemarefs.Files(fsys, exts...), nil
}

type searchMatch struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Text   string `json:"text"`
	At     int    `json:"at"`
}

func (s *Server) handleConfiguratorSearch(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	q := r.URL.Query().Get("q")
	if strings.TrimSpace(q) == "" {
		writeError(w, fmt.Errorf("\"q\" berilmagan"))
		return
	}
	files, err := configFiles(sf, ".yaml", ".yml", ".tengo", ".md")
	if err != nil {
		writeError(w, err)
		return
	}
	matches, more := searchFiles(sf, files, q, r.URL.Query().Get("case") == "1", r.URL.Query().Get("word") == "1")
	writeJSON(w, http.StatusOK, map[string]any{"matches": matches, "more": more})
}

func searchFiles(sf schemaFiles, files []string, q string, matchCase, word bool) (out []searchMatch, more bool) {
	out = []searchMatch{}
	fold := func(s string) []rune {
		if !matchCase {
			s = strings.Map(lowerRune, s) // rune-ma-rune: ustun raqami siljimasin
		}
		return []rune(s)
	}
	needle := fold(q)
	for _, rel := range files {
		data, err := sf.Read(rel)
		if err != nil {
			continue // yopiq naşr asosi: mazmuni qidiruvda ham çiqmaydi
		}
		for i, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSuffix(line, "\r")
			hay := fold(line)
			col := indexRunes(hay, needle, word)
			if col < 0 {
				continue
			}
			if len(out) == searchLimit {
				return out, true
			}
			text, at := schemarefs.Excerpt(line, col+1)
			out = append(out, searchMatch{Path: rel, Line: i + 1, Column: col + 1, Text: text, At: at})
		}
	}
	return out, false
}

func (s *Server) objectUsages(sf schemaFiles, kind, name string) (def string, usages []schemarefs.Usage, err error) {
	if _, ok := configuratorFolder(kind); !ok || !schemarefs.Known(kind) {
		return "", nil, fmt.Errorf("noma'lum obyekt turi: %s", kind)
	}
	if def, err = findObject(sf, kind, name); err != nil {
		return "", nil, fmt.Errorf("%w: %s %s", storage.ErrNotFound, kind, name)
	}
	files, err := configFiles(sf)
	if err != nil {
		return "", nil, err
	}
	return def, schemarefs.Find(files, sf.Read, kind, name), nil
}

// objectRows - obyektning işlayotgan bazadagi yozuvlari soni (jadvali yöq tur yoki hali "▶" qilinmagan obyekt - 0).
func (s *Server) objectRows(ctx context.Context, kind, name string) (int64, error) {
	reg, table := s.reg(), ""
	has := false
	switch kind {
	case "catalog":
		_, has = reg.Catalogs[name]
		table = postgres.CatalogTable(name)
	case "document":
		_, has = reg.Documents[name]
		table = postgres.DocumentTable(name)
	case "register":
		_, has = reg.Registers[name]
		table = postgres.RegisterTable(name)
	case "information_register":
		_, has = reg.InformationRegisters[name]
		table = postgres.InfoRegisterTable(name)
	case "accounting_register":
		_, has = reg.AccountingRegisters[name]
		table = postgres.LedgerTable(name)
	case "calculation_register":
		_, has = reg.CalculationRegisters[name]
		table = postgres.CalcRegisterTable(name)
	case "chart_of_accounts":
		_, has = reg.ChartsOfAccounts[name]
		table = postgres.ChartTable(name)
	case "task":
		_, has = reg.Tasks[name]
		table = postgres.TaskTable(name)
	case "dataset":
		ds := reg.Datasets[name]
		has = ds != nil && ds.Snapshot()
		table = postgres.DatasetTable(name)
	case "exchange_plan", "scheduled_job", "update_handler":
		return s.objectSettings(ctx, kind, name)
	}
	if !has || s.Store == nil {
		return 0, nil
	}
	return s.Store.Count(ctx, storage.Query{Table: table})
}

// objectSettings - holati irmoq_settings da nom böyiça saqlanadigan obyekt yozuvlari soni. Nom özgarsa holat eski nomda
// qolardi: öçirib qöyilgan reglament işi özi yoqilardi, bajarilgan yangilaş belgisi va almaşuv tugunlari yöqolardi.
func (s *Server) objectSettings(ctx context.Context, kind, name string) (n int64, err error) {
	sl, ok := s.Store.(storage.SettingsLister)
	if !ok {
		return 0, nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return 0, err
	}
	for k, v := range all {
		own := false
		switch kind {
		case "exchange_plan":
			own = strings.HasPrefix(k, exchangeKeyPrefix+name+"/")
		case "scheduled_job":
			own = k == "job_enabled:"+name || k == "job_runs:"+name
		case "update_handler":
			own = strings.HasPrefix(k, "update_done:") && strings.HasSuffix(k, ":"+name)
		}
		if own && v != "" {
			n++
		}
	}
	return n, nil
}

// roleUsers - şu rol berilgan foydalanuvçilar soni (auth.json; rol nomi u yerda ham yozilgan).
func (s *Server) roleUsers(kind, name string) (int, error) {
	if kind != "role" {
		return 0, nil
	}
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil || cfg == nil {
		return 0, err
	}
	n := 0
	for _, u := range cfg.Users {
		for _, r := range u.Roles {
			if r == name {
				n++
				break
			}
		}
	}
	return n, nil
}

func (s *Server) handleObjectUsages(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	kind, name := r.PathValue("kind"), r.PathValue("name")
	def, usages, err := s.objectUsages(sf, kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	rows, err := s.objectRows(r.Context(), kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	users, err := s.roleUsers(kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": def, "rev": fileRevs(sf, def), "usages": usages, "rows": rows, "users": users})
}

type objectNameRequest struct {
	Name  string   `json:"name"`
	Maybe []string `json:"maybe"` // tasdiqlangan "ehtimol" joylar: yöl:qator:ustun
}

// objectNameArgs - copy va rename uçun umumiy boşlanişi: yangi nom töğri va band emas.
func (s *Server) objectNameArgs(r *http.Request) (sf schemaFiles, req objectNameRequest, err error) {
	if sf, err = s.schemaFiles(); err != nil {
		return
	}
	if err = decodeJSON(r, &req); err != nil {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if err = validateNewName(req.Name); err != nil {
		return
	}
	if _, ok := configuratorFolder(r.PathValue("kind")); !ok {
		err = fmt.Errorf("noma'lum obyekt turi: %s", r.PathValue("kind"))
		return
	}
	// Nom faqat harf kattaligi bilan farq qilsa ham band (jadval nomi va Windows fayli bir xil bölardi).
	if p, ferr := findObject(sf, r.PathValue("kind"), req.Name); ferr == nil {
		err = cfgFail(fmt.Errorf("%w: %s allaqachon mavjud (%s)", storage.ErrDuplicate, req.Name, p), "exists", "file", p)
	}
	return
}

func (s *Server) handleObjectCopy(w http.ResponseWriter, r *http.Request) {
	sf, req, err := s.objectNameArgs(r)
	if err != nil {
		writeError(w, err)
		return
	}
	src, err := findObject(sf, r.PathValue("kind"), r.PathValue("name"))
	if err != nil {
		writeError(w, fmt.Errorf("%w: %s %s", storage.ErrNotFound, r.PathValue("kind"), r.PathValue("name")))
		return
	}
	data, err := sf.Read(src)
	if err != nil {
		writeError(w, err)
		return
	}
	out, ok := schemarefs.SetName(data, req.Name)
	if !ok {
		writeError(w, fmt.Errorf("%s: `name:` topilmadi", src))
		return
	}
	dst := newFileName(sf, src, r.PathValue("name"), req.Name)
	if err := writeSchemaFiles(sf, map[string][]byte{dst: out}, nil); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"name": req.Name, "path": dst})
}

// newFileName - yangi nom uçun fayl yöli, eski faylning yoziliş uslubida (price_setup.yaml -> snake_case).
func newFileName(sf schemaFiles, old, oldName, newName string) string {
	base := newName
	if strings.TrimSuffix(path.Base(old), path.Ext(old)) == snakeCase(oldName) {
		base = snakeCase(newName)
	}
	fsys, err := sf.FS()
	for i := 1; ; i++ {
		p := path.Dir(old) + "/" + base + path.Ext(old)
		if i > 1 {
			p = fmt.Sprintf("%s/%s_%d%s", path.Dir(old), base, i, path.Ext(old))
		}
		if err != nil {
			return p
		}
		if _, serr := fs.Stat(fsys, p); serr != nil {
			return p
		}
	}
}

func snakeCase(s string) string {
	r := []rune(s)
	var b strings.Builder
	for i, c := range r {
		up := c >= 'A' && c <= 'Z'
		if up && i > 0 && r[i-1] != '_' && (r[i-1] < 'A' || r[i-1] > 'Z' || i+1 < len(r) && r[i+1] >= 'a' && r[i+1] <= 'z') {
			b.WriteByte('_')
		}
		b.WriteString(strings.ToLower(string(c)))
	}
	return b.String()
}

func (s *Server) handleObjectRename(w http.ResponseWriter, r *http.Request) {
	sf, req, err := s.objectNameArgs(r)
	if err != nil {
		writeError(w, err)
		return
	}
	kind, name := r.PathValue("kind"), r.PathValue("name")
	def, usages, err := s.objectUsages(sf, kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	rows, err := s.objectRows(r.Context(), kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	if rows > 0 {
		writeError(w, cfgFail(fmt.Errorf("%w: %s %s, yozuvlar: %d", errRenameHasData, kind, name, rows), "has_rows", "name", name, "n", rows))
		return
	}
	if n, err := s.roleUsers(kind, name); err != nil || n > 0 {
		if err == nil {
			err = cfgFail(fmt.Errorf("%w: %s roli %d ta foydalanuvçiga berilgan", errRenameHasData, name, n), "role_used", "name", name, "n", n)
		}
		writeError(w, err)
		return
	}
	confirmed := map[string]bool{}
	for _, m := range req.Maybe {
		confirmed[m] = true
	}
	apply := usages[:0:0]
	for _, u := range usages {
		if u.Sure || confirmed[fmt.Sprintf("%s:%d:%d", u.Path, u.Line, u.Column)] {
			apply = append(apply, u)
		}
	}
	writes, err := schemarefs.Replace(sf.Read, apply, name, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	src, ok := writes[def]
	if !ok {
		if src, err = sf.Read(def); err != nil {
			writeError(w, err)
			return
		}
	}
	if src, ok = schemarefs.SetName(src, req.Name); !ok {
		writeError(w, fmt.Errorf("%s: `name:` topilmadi", def))
		return
	}
	writes[def] = src
	moved, removes, err := renameFiles(sf, writes, kind, def, name, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.snapshotBefore(r, fmt.Sprintf("%s -> %s", name, req.Name)); err != nil {
		writeError(w, fmt.Errorf("amaldan oldingi surat olinmadi, heç narsa özgarmadi: %w", err))
		return
	}
	if err := writeSchemaFiles(sf, writes, removes); err != nil {
		writeError(w, err)
		return
	}
	changed := make([]string, 0, len(writes))
	for p := range writes {
		changed = append(changed, p)
	}
	sort.Strings(changed)
	writeJSON(w, http.StatusOK, map[string]any{"name": req.Name, "path": moved, "files": changed, "replaced": len(apply),
		"problems": s.checkFiles(sf, nil, changed...)})
}

// renameFiles - obyekt fayli va yordam matnlari ham yangi nomga köçadi. Qatlam rejimida asos faylini öçirib
// bölmaydi: u holda fayl nomi eski qoladi (obyekt nomini fayl içidagi `name:` belgilaydi).
func renameFiles(sf schemaFiles, writes map[string][]byte, kind, def, name, newName string) (moved string, removes []string, err error) {
	moved = def
	canRemove := func(p string) bool {
		l, ok := sf.(layerFiles)
		if !ok {
			return true
		}
		_, err := fs.Stat(l.base, p)
		return err != nil
	}
	if base := strings.TrimSuffix(path.Base(def), path.Ext(def)); canRemove(def) && (strings.EqualFold(base, name) || base == snakeCase(name)) {
		moved = newFileName(sf, def, name, newName)
		writes[moved] = writes[def]
		delete(writes, def)
		removes = append(removes, def)
	}
	files, err := configFiles(sf, ".md")
	if err != nil {
		return "", nil, err
	}
	group := helpGroupOf[kind]
	for _, p := range files {
		rest, ok := strings.CutPrefix(p, "help/"+group+"/")
		obj, lang, _ := strings.Cut(rest, ".")
		if group == "" || !ok || !strings.EqualFold(obj, name) || !canRemove(p) {
			continue
		}
		data, rerr := sf.Read(p)
		if rerr != nil {
			return "", nil, rerr
		}
		writes["help/"+group+"/"+newName+"."+lang] = data
		removes = append(removes, p)
	}
	return moved, removes, nil
}

// helpGroupOf - obyekt turi -> help/ papkasidagi guruh.
var helpGroupOf = map[string]string{"catalog": "catalogs", "document": "documents", "register": "registers", "information_register": "info_registers",
	"accounting_register": "accounting_registers", "report": "reports", "dashboard": "dashboards", "processor": "processors", "task": "tasks", "journal": "journals"}

func (s *Server) handleObjectDelete(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	kind, name := r.PathValue("kind"), r.PathValue("name")
	if _, ok := configuratorFolder(kind); !ok {
		writeError(w, fmt.Errorf("noma'lum obyekt turi: %s", kind))
		return
	}
	def, err := findObject(sf, kind, name)
	if err != nil {
		writeError(w, fmt.Errorf("%w: %s %s", storage.ErrNotFound, kind, name))
		return
	}
	rev, err := bodyRevs(r) // öçiriş oynasi oçilgandagi fayl: orada boşqa joyda özgargan bölsa qayta körib tasdiqlanadi
	if err == nil {
		err = fileRevs(sf, def).check(rev, def, "file")
	}
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.snapshotBefore(r, "- "+name); err != nil {
		writeError(w, fmt.Errorf("amaldan oldingi surat olinmadi, heç narsa özgarmadi: %w", err))
		return
	}
	// Obyekt hali işlatilsa sxema yuklanmaydi va fayl qaytariladi - xatoda qaysi joy ekani yozilgan.
	if err := writeSchemaFiles(sf, nil, []string{def}); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fileRevs - butun faylning belgisi.
func fileRevs(sf schemaFiles, rel string) partRevs {
	raw, err := sf.Read(rel)
	if err != nil {
		return partRevs{"file": "?"}
	}
	return partRevs{"file": partRev(string(raw))}
}

// snapshotBefore - köp faylga tegadigan amaldan oldingi surat ("Versiyalar" oynasidan qaytariş uçun).
func (s *Server) snapshotBefore(r *http.Request, note string) error {
	if l, err := s.layerMode(); err == nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		_, err := snapshotLayer(r.Context(), l, principalName(r), note)
		return err
	}
	_, err := s.snapshotSchema(principalName(r), note)
	return err
}

func lowerRune(r rune) rune {
	l := []rune(strings.ToLower(string(r)))
	if len(l) == 1 {
		return l[0]
	}
	return r
}

// indexRunes - needle ning hay dagi birinçi örni (word - butun söz böyiça), topilmasa -1.
func indexRunes(hay, needle []rune, word bool) int {
	isWord := func(i int) bool {
		if i < 0 || i >= len(hay) {
			return false
		}
		c := hay[i]
		return c == '_' || c >= '0' && c <= '9' || strings.ToLower(string(c)) != strings.ToUpper(string(c))
	}
outer:
	for i := 0; i+len(needle) <= len(hay); i++ {
		for j, c := range needle {
			if hay[i+j] != c {
				continue outer
			}
		}
		if word && (isWord(i-1) || isWord(i+len(needle))) {
			continue
		}
		return i
	}
	return -1
}
