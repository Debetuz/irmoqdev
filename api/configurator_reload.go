package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Konfigurator "Play" — issiq qayta yuklash (2026-09-24, migratsiya bilan
// kengaytirildi 2026-09-26).
//
// POST /api/v1/configurator/reload: diskdagi sxema qayta yuklanadi va ishlayotgan
// serverning reyestri ALMASHTIRILADI (jarayon qayta ishga tushirilmaydi) — shundan
// keyin foydalanuvchi rejimi yangi skript/hisobot/forma/sinonimni darhol ko'radi.
//
// **Catalog/Document DDL o'zgargan bo'lsa — MIGRATSIYA qilinadi** (qarang
// storage/{postgres,sqlite}/migrate.go): yangi ma'lumotnoma/hujjat — jadval
// yaratiladi, yangi maydon — ustun qo'shiladi, `id:` bilan nomi o'zgargan
// maydon — ustun QAYTA NOMLANADI (ma'lumot saqlanadi). Bazaga hech qachon
// YANGI baza yaratmasdan moslashtiriladi.
//
// **Faqat shu ikkitasidan TASHQARIDAGI DDL (Register/InformationRegister/
// ChartOfAccounts/AccountingRegister — append-only, o'zgarish xavfli) hamon
// rad etiladi (409)**: bunday o'zgarish uchun hamon yangi baza kerak. Shuningdek
// migratsiyaning o'zi xato bersa (masalan bitta `id:`ga ikki ustun da'vogar
// bo'lib qolsa) — reyestr ALMASHTIRILMAYDI, aniq xato qaytadi.
//
// DDL farqini aniqlash uchun PostgreSQL generatori ishlatiladi — u backend tanlovidan
// QAT'IY NAZAR to'g'ri javob beradi: ikkala backend ham BIR XIL reyestrdan quriladi,
// ya'ni reyestrda baza shakliga tegadigan o'zgarish bo'lsa, ikkala generator natijasi
// ham o'zgaradi (bu yerda DDL bajarilmaydi, faqat solishtiriladi).

// errSchemaNeedsDB — sxema o'zgarishi bazani ham o'zgartirishni talab qiladi.
var errSchemaNeedsDB = errors.New("sxema o'zgarishi baza tuzilishini ham o'zgartiradi")

// totalsConfigurer — jamlanmalarni sozlaydigan Engine (postgres/sqlite ikkalasi ham).
// storage.Engine interfeysida yo'q, shuning uchun ixtiyoriy imkoniyat sifatida.
type totalsConfigurer interface {
	ConfigureTotals(reg *metadata.SchemaRegistry) error
}

// totalsSyncer - jamlanmani harakatlardan qayta quradigan Engine (ikkala backend).
type totalsSyncer interface {
	SyncTotals(ctx context.Context) error
	RebuildTotals(ctx context.Context, register string) error
	RebuildLedgerTotals(ctx context.Context, ledger string) error
}

// fieldIDSyncer - `id:` li maydonlarning joriy ustun nomini bazaga yozadigan Engine (ikkala backend).
type fieldIDSyncer interface {
	SyncFieldIDs(ctx context.Context, reg *metadata.SchemaRegistry) error
}

func (s *Server) handleConfiguratorReload(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	newReg, err := sf.Load()
	if err != nil {
		writeError(w, fmt.Errorf("sxema yuklanmadi: %w", err))
		return
	}
	// Ixtiyoriy tana: {"allow_destructive": true} - sxemada yo'q ustunlar O'CHIRILADI, turi o'zgarganlari o'zgartiriladi.
	var opts struct {
		AllowDestructive bool `json:"allow_destructive"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&opts); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err))
			return
		}
	}
	out, err := s.reloadSchema(r, newReg, opts.AllowDestructive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// reloadSchema — yangi reyestrni qabul qiliş (▶ va BI-3 naşri): migratsiya, indekslar, jamlanmalar, versiya surati.
func (s *Server) reloadSchema(r *http.Request, newReg *metadata.SchemaRegistry, allowDestructive bool) (map[string]any, error) {
	cur := s.reg()
	backupNote := ""
	if newReg.Version == cur.Version {
		// Yordam matnlari (B80) sxema versiyasiga kirmaydi: faqat ular o'zgargan bo'lsa reyestr almashtiriladi
		// (baza tuzilishi, skriptlar va boshqa hamma narsa bir xil - xavfsiz).
		if !reflect.DeepEqual(newReg.Help, cur.Help) || !reflect.DeepEqual(newReg.HelpWarnings, cur.HelpWarnings) {
			s.regv.Store(newReg)
			return map[string]any{"version": newReg.Version, "changed": true, "help_only": true,
				"note": "Qo'llanma yangilandi — foydalanuvchi rejimida yangilang (F5)."}, nil
		}
		if !metadata.SamePrintFiles(newReg, cur) { // templates/ dagi blank yoki rasm boşqa mazmun bilan almaştirilgan
			s.regv.Store(newReg)
			return map[string]any{"version": newReg.Version, "changed": true,
				"note": "Bosma şakl fayllari yangilandi."}, nil
		}
		return map[string]any{"version": newReg.Version, "changed": false,
			"note": "Sxema o'zgarmagan — qayta yuklash kerak emas."}, nil
	}
	// Register/InformationRegister/ChartOfAccounts/AccountingRegister DDL'i —
	// migratsiya ATAYLAB qamramaydi (append-only, o'zgarish xavfli). Bu qism
	// o'zgargan bo'lsa hamon rad etiladi, Catalog/Document o'zgarishidan qat'iy
	// nazar (shuning uchun bu tekshiruv birinchi).
	if diff, err := otherDDLChanged(cur, newReg); err != nil {
		return nil, err
	} else if diff != "" && !allowDestructive {
		// Buzuvçi rejimda nima özgarişini oldindan körsatiş (tekşiruv M1, 2026-12-20): tasdiq oynasi faqat DDL farqini
		// körsatardi, qaysi ustunlar maʼlumoti bilan öçirilişi esa tasdiqdan keyin bilinardi.
		plan := ""
		if cs, perr := s.migrateCatalogsAndDocuments(r.Context(), newReg, true, true); perr == nil && len(cs) > 0 {
			lines := make([]string, len(cs))
			for i, c := range cs {
				lines[i] = "  - " + c.String()
			}
			plan = "\nBuzuvçi rejimda bajariladi:\n" + strings.Join(lines, "\n")
		}
		return nil, fmt.Errorf("%w: %s. Yangi baza bilan ishga tushiring (-apply-ddl), bu qism migratsiya qilinmaydi%s", errSchemaNeedsDB, diff, plan)
	}
	if allowDestructive {
		// SQLite: buzuvçi migratsiyadan oldin bazaning töliq nusxasi (tekşiruv M1); PostgreSQL'da - pg_dump administrator işi.
		if b, err := s.destructiveBackup(r.Context()); err != nil {
			return nil, fmt.Errorf("%w: buzuvçi migratsiyadan oldin zaxira olinmadi, hech narsa özgarmadi: %v", errSchemaNeedsDB, err)
		} else if b != "" {
			backupNote = "Buzuvçi migratsiyadan oldingi zaxira: " + b
		}
	}
	// Catalog/Document DDL o'zgargan bo'lsa — MIGRATSIYA (qarang fayl boshi izohi).
	// Reyestr ALMASHTIRILGUNCHA tranzaksiya ichida: xato bo'lsa hech narsa saqlanmaydi
	// (masalan bitta `id:`ga ikki ustun da'vogar bo'lib qolsa — qo'lda hal qilinsin).
	changes, err := s.migrateCatalogsAndDocuments(r.Context(), newReg, false, allowDestructive)
	if err != nil {
		return nil, fmt.Errorf("%w: migratsiya muvaffaqiyatsiz, hech narsa saqlanmadi: %v", errSchemaNeedsDB, err)
	}
	// Oldindan belgilangan hisoblar (0.44): sxemada qo'shilgan yoki o'zgargan hisob darhol bazaga yoziladi
	// (1C "Обновить конфигурацию базы данных" kabi). 0.42 gacha bu yo'q edi - hisob faqat yangi bazada yoki
	// dastur versiyasi o'zgarganda paydo bo'lardi, qayta yuklashdan keyin esa hech qachon.
	if err := s.seedCharts(r.Context(), newReg); err != nil {
		return nil, fmt.Errorf("%w: hisoblar rejasi bazaga yozilmadi: %v", errSchemaNeedsDB, err)
	}
	// E'lon qilingan indekslar (B66). Takrorlar tufayli noyoblik yoqilmasa - yangi sxema qabul qilinmaydi
	// (administrator shu yerda tuzatadi), indekslar joriy sxemaga qaytariladi.
	var indexWarn []string
	if ix, ok := s.Store.(storage.IndexSyncer); ok && s.Store != nil {
		problems, err := ix.SyncIndexes(r.Context(), newReg, false)
		switch {
		case err == nil && len(problems) > 0 && len(changes) > 0:
			// Migratsiya allaqaçon saqlangan (tekşiruv M1, 2026-12-20): baza yangi sxemada, şuning uçun eski reyestrga
			// qaytib bölmaydi (har yozuv "noma'lum ustun" bölardi). Yangi sxema qabul qilinadi, noyoblik esa takrorlar
			// tuzatilgunça yoqilmaydi - işga tuşişdagi kabi administratorga banner.
			s.SetIndexProblems(problems)
			for _, p := range problems {
				indexWarn = append(indexWarn, p.String())
			}
		case err == nil && len(problems) > 0:
			var lines []string
			for _, p := range problems {
				lines = append(lines, p.String())
			}
			err = errors.New(strings.Join(lines, "\n"))
			fallthrough
		case err != nil:
			if _, rerr := ix.SyncIndexes(r.Context(), cur, false); rerr != nil {
				err = fmt.Errorf("%w (indekslarni qaytarishda xato: %v)", err, rerr)
			}
			return nil, fmt.Errorf("%w: %v", errSchemaNeedsDB, err)
		default:
			s.SetIndexProblems(nil)
		}
	}
	if tc, ok := s.Store.(totalsConfigurer); ok && s.Store != nil {
		if err := tc.ConfigureTotals(newReg); err != nil {
			return nil, fmt.Errorf("jamlanmalar sozlanmadi: %w", err)
		}
	} else if tc, ok := s.Store.(interface {
		ConfigureTotals(reg *metadata.SchemaRegistry)
	}); ok && s.Store != nil {
		// PostgreSQL Engine'ida ConfigureTotals xato qaytarmaydi (2026-12-19: shu sabab "▶" dan keyin jamlanma,
		// tarix va audit sozlamalari ishga tushgandagi sxemada qolib ketardi).
		tc.ConfigureTotals(newReg)
	}
	// Jamlanma endi yoqilgan registrlar harakatlardan qayta quriladi (2026-12-19). Avval "▶" faqat sozlardi:
	// jamlanma jadvali bo'sh (yoki eskirgan) qolib, keyingi harakatlar faqat o'zini qo'shar va qoldiq doimiy
	// noto'g'ri chiqar edi (qoldiq 5, jamlanma yoqildi, kirim 2 -> qoldiq 2).
	if ts, ok := s.Store.(totalsSyncer); ok && s.Store != nil {
		for _, name := range sortedKeys(newReg.Registers) {
			if old := cur.Registers[name]; newReg.Registers[name].Totals && (old == nil || !old.Totals) {
				if err := ts.RebuildTotals(r.Context(), name); err != nil {
					return nil, fmt.Errorf("%s jamlanmasi qayta qurilmadi: %w", name, err)
				}
			}
		}
		for _, name := range sortedKeys(newReg.AccountingRegisters) {
			if old := cur.AccountingRegisters[name]; newReg.AccountingRegisters[name].Totals && (old == nil || !old.Totals) {
				if err := ts.RebuildLedgerTotals(r.Context(), name); err != nil {
					return nil, fmt.Errorf("%s jamlanmasi qayta qurilmadi: %w", name, err)
				}
			}
		}
		// O'chirilgan jamlanmalar jadvali bo'shatiladi (keyin qayta yoqilsa noldan quriladi).
		if err := ts.SyncTotals(r.Context()); err != nil {
			return nil, fmt.Errorf("jamlanmalar sinxronlanmadi: %w", err)
		}
	}
	// `id:` li maydonlar xaritasi (2026-12-19): baza tuzilişi özgarmagan qayta yuklaşda ham yangi `id:` yoziladi.
	if fs, ok := s.Store.(fieldIDSyncer); ok && s.Store != nil {
		if err := fs.SyncFieldIDs(r.Context(), newReg); err != nil {
			return nil, fmt.Errorf("maydon identifikatorlari xaritasi yozilmadi: %w", err)
		}
	}
	if s.OnSchemaReloaded != nil {
		if err := s.OnSchemaReloaded(r.Context(), newReg); err != nil {
			return nil, fmt.Errorf("sxema versiyasi bazaga yozilmadi: %w", err)
		}
	}
	s.regv.Store(newReg)
	s.setLayerError("")
	note := "Sxema qayta yuklandi — foydalanuvchi rejimida yangilang (F5)."
	if len(changes) > 0 {
		lines := make([]string, len(changes))
		for i, c := range changes {
			lines[i] = c.String()
		}
		note = fmt.Sprintf("Baza moslashtirildi (%d o'zgarish):\n%s\n\n%s", len(changes), strings.Join(lines, "\n"), note)
	}
	if backupNote != "" {
		note += "\n" + backupNote
	}
	if len(indexWarn) > 0 {
		note += "\n\nDIQQAT: noyoblik yoqilmadi (takrorlarni tuzating, keyin yana ▶):\n" + strings.Join(indexWarn, "\n")
	}
	// Versiyalar tarixi (B54): muvaffaqiyatli "▶" dan keyin surat (o'zgarmagan bo'lsa yangisi yozilmaydi).
	if l, lerr := s.layerMode(); lerr == nil {
		// Qatlam rejimi (B64e): surat bazadagi qatlam versiyalari tarixiga.
		l.mu.Lock()
		_, err := snapshotLayer(r.Context(), l, principalName(r), "▶")
		l.mu.Unlock()
		if err != nil {
			note += "\n(versiya surati olinmadi: " + err.Error() + ")"
		}
	} else if _, err := s.snapshotSchema(principalName(r), "▶"); err != nil {
		note += "\n(versiya surati olinmadi: " + err.Error() + ")"
	}
	return map[string]any{"version": newReg.Version, "changed": true,
		"migrated": len(changes), "note": note}, nil
}

// migrateCatalogsAndDocuments — s.Store'ning HAQIQIY backend'iga qarab
// storage/{postgres,sqlite}.MigrateSchema'ni chaqiradi. Ikkalasining
// MigrateChange turi bir xil shaklda (ataylab nusxa), shuning uchun natija
// umumiy `[]migrateChange` interfeysiga moslanadi.
func (s *Server) migrateCatalogsAndDocuments(ctx context.Context, newReg *metadata.SchemaRegistry, dryRun, destructive bool) ([]migrateChange, error) {
	switch eng := s.Store.(type) {
	case *postgres.Engine:
		cs, err := postgres.MigrateSchemaOpts(ctx, eng.DB(), newReg, dryRun, destructive)
		if err != nil {
			return nil, err
		}
		out := make([]migrateChange, len(cs))
		for i, c := range cs {
			out[i] = c
		}
		return out, nil
	case *sqlite.Engine:
		cs, err := sqlite.MigrateSchemaOpts(ctx, eng, newReg, dryRun, destructive)
		if err != nil {
			return nil, err
		}
		out := make([]migrateChange, len(cs))
		for i, c := range cs {
			out[i] = c
		}
		return out, nil
	default:
		return nil, fmt.Errorf("noma'lum backend turi (%T) — migratsiya qo'llab-quvvatlanmaydi", eng)
	}
}

// seedCharts — sxemadagi oldindan belgilangan hisoblarni s.Store backend'iga yozadi (idempotent upsert).
func (s *Server) seedCharts(ctx context.Context, reg *metadata.SchemaRegistry) error {
	if len(reg.ChartsOfAccounts) == 0 {
		return nil
	}
	switch eng := s.Store.(type) {
	case *postgres.Engine:
		return postgres.SeedAllChartsOfAccounts(ctx, eng.DB(), reg)
	case *sqlite.Engine:
		return sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg)
	default:
		return fmt.Errorf("noma'lum backend turi (%T)", eng)
	}
}

// migrateChange — postgres.MigrateChange va sqlite.MigrateChange umumiy shakli
// (ikkalasi ham bir xil String() beradi — ataylab nusxa, API bir xil hisobot
// chiqarishi uchun).
type migrateChange interface {
	String() string
}

// otherDDLChanged — ikki reyestrning Catalog/Document'dan TASHQARIDAGI baza
// shakli (Register/InformationRegister/ChartOfAccounts/AccountingRegister)
// farq qiladimi. Farq bo'lsa, birinchi farqni tushunarli matn bilan qaytaradi
// (bo'sh matn — farq yo'q).
//
// Usul: Catalogs/Documents'ni NOL qilib qo'yib (sayoz nusxa — reg'ning o'zi
// o'zgarmaydi), `postgres.GenerateDDL`ni ikkalasi uchun ham chaqiramiz. Bu
// xavfsiz: GenerateDDL'ning register/info-register/chart/ledger tsikllari
// FAQAT o'z top-daraja map'larini aylanadi, `reg.Catalogs`/`reg.Documents`ga
// hech qachon murojaat qilmaydi (FK/ref'lar Link bosqichida allaqachon
// pointer'ga hal qilingan — map'ning o'zi kerak emas). Shu tufayli mavjud,
// yaxshi test qilingan GenerateDDL'ning o'ziga tegilmaydi.
func otherDDLChanged(oldReg, newReg *metadata.SchemaRegistry) (string, error) {
	strip := func(reg *metadata.SchemaRegistry) *metadata.SchemaRegistry {
		cp := *reg
		cp.Catalogs = nil
		cp.Documents = nil
		return &cp
	}
	oldDDL, err := postgres.GenerateDDL(strip(oldReg))
	if err != nil {
		return "", fmt.Errorf("joriy sxema DDL'i: %w", err)
	}
	newDDL, err := postgres.GenerateDDL(strip(newReg))
	if err != nil {
		return "", fmt.Errorf("yangi sxema DDL'i: %w", err)
	}
	// 2026-10-02: YANGI jadval/indeks/cheklov qo'shilishi ruxsat etiladi (migratsiya yaratadi); MAVJUD operator
	// o'zgarsa yoki olib tashlansa — rad etiladi.
	have := map[string]bool{}
	for _, st := range newDDL.Statements() {
		have[normalizeFKName(st)] = true
	}
	newByTable := map[string]string{}
	for _, st := range newDDL.CreateTables {
		newByTable[tableOf(st)] = st
	}
	// Olib taşlangan ustunlar (jadval ikkala sxemada bor, ustun faqat eskisida): migratsiya ularni maʼlumoti bilan
	// saqlaydi va NULL qabul qiladigan qiladi - xavfsiz (tekşiruv M6, 2026-12-20). Kalit ustuni bundan mustasno.
	removed := map[string]bool{} // "jadval.ustun"
	for _, st := range oldDDL.CreateTables {
		t := tableOf(st)
		nt, ok := newByTable[t]
		if !ok {
			continue
		}
		newNames, _ := postgres.TableColumnDefs(nt)
		in := map[string]bool{}
		for _, n := range newNames {
			in[n] = true
		}
		oldNames, _ := postgres.TableColumnDefs(st)
		for _, n := range oldNames {
			if !in[n] {
				removed[t+"."+n] = true
			}
		}
	}
	for _, st := range oldDDL.Statements() {
		if !have[normalizeFKName(st)] {
			// mavjud jadvalga faqat yangi ustun qo'shilgan bo'lsa — migratsiya ADD COLUMN qiladi
			if nt, ok := newByTable[tableOf(st)]; ok && tableOf(st) != "" && postgres.StmtOnlyAdds(withoutColumns(st, tableOf(st), removed), nt) {
				continue
			}
			// Olib taşlangan ustunning havola cheklovi yoki indeksi - ustun bilan birga bazada qoladi.
			if tableOf(st) == "" && mentionsRemoved(st, removed) {
				continue
			}
			return "jadval tuzilishi o'zgardi yoki olib tashlandi (" + firstLine(st) + ")", nil
		}
	}
	return "", nil
}

// withoutColumns - CREATE TABLE matnidan olib taşlangan ustunlar qatorlari çiqariladi (kalit qatori qoladi: kalitga
// kirgan ustun olib taşlansa u farq qiladi va rad etiladi).
func withoutColumns(stmt, table string, removed map[string]bool) string {
	lines := strings.Split(stmt, "\n")
	out := lines[:0]
	for _, ln := range lines {
		if f := strings.Fields(ln); len(f) > 1 && removed[table+"."+f[0]] {
			continue
		}
		out = append(out, ln)
	}
	return strings.Join(out, "\n")
}

// mentionsRemoved - ALTER TABLE yoki CREATE INDEX operatori özi tegişli jadvalning olib taşlangan ustunini
// körsatadimi (havola cheklovi yoki indeks - ustun bilan birga bazada qoladi).
func mentionsRemoved(stmt string, removed map[string]bool) bool {
	f := strings.Fields(stmt)
	table := ""
	for i := 0; i+1 < len(f); i++ {
		if (f[i] == "TABLE" && i > 0 && f[i-1] == "ALTER") || f[i] == "ON" {
			table = strings.TrimSuffix(f[i+1], "(")
			break
		}
	}
	if table == "" {
		return false
	}
	for _, w := range regexp.MustCompile(`\w+`).FindAllString(stmt, -1) {
		if removed[table+"."+w] {
			return true
		}
	}
	return false
}

// firstLine — DDL operatorining birinchi qatori (masalan "CREATE TABLE catalog_items (").
func firstLine(stmt string) string {
	line := strings.TrimSpace(stmt)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if len(line) > 120 {
		line = line[:120] + "…"
	}
	return line
}

var fkNameRe = regexp.MustCompile(`ADD CONSTRAINT \S+ `)

// normalizeFKName — FK cheklov nomidagi tartib raqami (generator sanaydi) yangi obyekt qo'shilganda siljiydi;
// solishtirishda nom e'tiborga olinmaydi.
func normalizeFKName(stmt string) string { return fkNameRe.ReplaceAllString(stmt, "ADD CONSTRAINT _ ") }

// tableOf — "CREATE TABLE <nom> (" operatoridan jadval nomi (boshqa operatorlar uchun bo'sh).
func tableOf(stmt string) string {
	f := strings.Fields(stmt)
	if len(f) >= 3 && f[0] == "CREATE" && f[1] == "TABLE" {
		return strings.TrimSuffix(f[2], "(")
	}
	return ""
}

// destructiveBackup - SQLite bazasining töliq nusxasi (<baza>.before-destructive-<vaqt>.db); fayl yöli nomaʼlum
// yoki PostgreSQL bölsa "" (nusxa olinmaydi).
func (s *Server) destructiveBackup(ctx context.Context) (string, error) {
	if _, ok := s.Store.(*sqlite.Engine); !ok || s.DBPath == "" {
		return "", nil
	}
	base := strings.TrimSuffix(s.DBPath, filepath.Ext(s.DBPath))
	now := time.Now()
	return sqlite.Backup(ctx, s.DBPath, fmt.Sprintf("%s.before-destructive-%s.db", base, strings.ReplaceAll(now.Format("20060102-150405.000"), ".", "-")), now)
}
