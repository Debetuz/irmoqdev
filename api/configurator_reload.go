package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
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

// errReloadUnfinished - yangi sxema qabul qilingan (baza ham, reyestr ham), lekin undan keyingi qadamlar tugamagan. Boşqa
// xatolardan farqi: çaqiruvçi fayllarni ortga qaytarmaydi, keyingi "▶" ularni tugatadi.
var errReloadUnfinished = errors.New("baza yangi sxemaga ötdi va u qabul qilindi, lekin qolgan qadamlar tugamadi, \"▶\" ni yana bosing")

// ErrRestartNeeded - OnSchemaReloaded qaytaradi: sxema qabul qilindi, lekin `migrations:` skriptlari faqat işga tuşişda
// bajariladi (öqiş va ötkazişlar yöq paytda: registr kaliti almaşib, jamlanmasi noldan quriladi).
var ErrRestartNeeded = errors.New("konfiguratsiyaning maʼlumot migratsiyasi hali bajarilmagan, eski maʼlumot hisobotlarda töliq çiqmasligi mumkin: dasturni qayta işga tuşiring, migratsiya oçilişda bajariladi")

// reloadUnknownError - migratsiyaning COMMIT javobi yöqoldi va baza qaytmadi: u saqlangan ham bölişi mumkin. Keyingi "▶" qolganini
// bajaradi, şuning uçun çaqiruvçi uçun errReloadUnfinished kabi.
type reloadUnknownError struct{ err error }

func (e *reloadUnknownError) Error() string {
	return "baza yangi sxemaga ötgani nomaʼlum, aloqa tiklangaç \"▶\" ni yana bosing: " + e.err.Error()
}
func (e *reloadUnknownError) Unwrap() error { return errReloadUnfinished }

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

// reloadSchema — yangi reyestrni qabul qiliş (▶, taşqi fayl va BI-3 naşri): migratsiya, indekslar, jamlanmalar, versiya surati.
// Faqat schemaWrite navbatidan çaqiriladi: aks holda sekinroq sörov eski sxemani yangisining ustiga qöyardi.
func (s *Server) reloadSchema(r *http.Request, newReg *metadata.SchemaRegistry, allowDestructive bool) (map[string]any, error) {
	cur := s.reg()
	var backup []noteItem
	// Belgilari bazaga yozilmagan reja (SetChartProblems) sxema özgarmagan bölsa ham qayta qöllanadi: administrator
	// xalaqit bergan hujjatni bekor qilib yana "▶" bosadi.
	base := s.reloadFrom.Load() // oldingi "▶" yarmida qolgan: qolgan qadamlar şu sxemaga nisbatan qayta bajariladi
	if newReg.Version == cur.Version && s.chartProblems(nil) == nil && base == nil && !s.updateDue.Load() && s.layerError() == "" {
		// Yordam matnlari (B80) sxema versiyasiga kirmaydi: faqat ular o'zgargan bo'lsa reyestr almashtiriladi
		// (baza tuzilishi, skriptlar va boshqa hamma narsa bir xil - xavfsiz).
		if !reflect.DeepEqual(newReg.Help, cur.Help) || !reflect.DeepEqual(newReg.HelpWarnings, cur.HelpWarnings) {
			s.regv.Store(newReg)
			return withNotes(map[string]any{"version": newReg.Version, "changed": true, "help_only": true},
				mkNote("help_updated", "Qo'llanma yangilandi — foydalanuvchi rejimida yangilang (F5).")), nil
		}
		if !metadata.SamePrintFiles(newReg, cur) { // templates/ dagi blank yoki rasm boşqa mazmun bilan almaştirilgan
			s.regv.Store(newReg)
			return withNotes(map[string]any{"version": newReg.Version, "changed": true}, mkNote("print_files", "Bosma şakl fayllari yangilandi.")), nil
		}
		return withNotes(map[string]any{"version": newReg.Version, "changed": false}, mkNote("unchanged", "Sxema o'zgarmagan — qayta yuklash kerak emas.")), nil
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
		e := &schemaDBError{text: diff + ". Yangi baza bilan ishga tushiring (-apply-ddl), bu qism migratsiya qilinmaydi"}
		if cs, perr := s.migrateCatalogsAndDocuments(r.Context(), newReg, true, true); perr == nil {
			e.plan = cs
		}
		return nil, e
	}
	if s.reloadUnknown.Load() && !allowDestructive {
		if err := s.checkUnknownMoves(r.Context(), newReg); err != nil {
			return nil, err
		}
	}
	if allowDestructive {
		// SQLite: buzuvçi migratsiyadan oldin bazaning töliq nusxasi (tekşiruv M1); PostgreSQL'da - pg_dump administrator işi.
		if b, err := s.destructiveBackup(r.Context()); err != nil {
			return nil, fmt.Errorf("%w: buzuvçi migratsiyadan oldin zaxira olinmadi, hech narsa özgarmadi: %v", errSchemaNeedsDB, err)
		} else if b != "" {
			backup = append(backup, mkNote("backup", "Buzuvçi migratsiyadan oldingi zaxira: "+b, "path", b))
		}
	}
	// Catalog/Document DDL o'zgargan bo'lsa — MIGRATSIYA (qarang fayl boshi izohi).
	// Reyestr ALMASHTIRILGUNCHA tranzaksiya ichida: xato bo'lsa hech narsa saqlanmaydi
	// (masalan bitta `id:`ga ikki ustun da'vogar bo'lib qolsa — qo'lda hal qilinsin).
	changes, err := s.migrateCatalogsAndDocuments(r.Context(), newReg, false, allowDestructive)
	if marks := (*storage.ChartMarksError)(nil); errors.As(err, &marks) { // buzuvçi rejim ham yordam bermaydi: u taklif qilinmaydi
		return nil, fmt.Errorf("sxema qabul qilinmadi, hech narsa saqlanmadi: %w", marks)
	}
	if errors.Is(err, storage.ErrCommitUnknown) { // fayllar qoladi: baza yangi tuzilmada bölsa, eski sxema unga töğri kelmaydi
		if base == nil { // eski sxema qaytarilib "▶" bosilsa ham baza unga qayta moslaştiriladi ("özgarmagan" deyilmaydi)
			s.reloadFrom.Store(cur)
		}
		s.reloadUnknown.Store(true)
		return nil, &reloadUnknownError{err}
	}
	if err != nil {
		return nil, fmt.Errorf("%w: migratsiya muvaffaqiyatsiz, hech narsa saqlanmadi: %v", errSchemaNeedsDB, err)
	}
	s.reloadUnknown.Store(false)
	// Baza endi yangi sxemada: brauzer sörovni uzsa ham (oyna yopildi) qolgan qadamlar oxirigaça bajariladi, aks holda eski
	// reyestr bilan har yozuv "nomaʼlum ustun" bölardi. Şu sabab qadam yiqilsa ham yangi reyestr qabul qilinadi (failed).
	ctx := context.WithoutCancel(r.Context())
	applied := len(changes) > 0 || base != nil
	if base == nil {
		base = cur
	}
	var failed []error
	step := func(what string, err error) {
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", what, err))
		}
	}
	// Oldindan belgilangan hisoblar (0.44) ham şu migratsiyada yoziladi (storage/*/migrate.go).
	// E'lon qilingan indekslar (B66). Takrorlar tufayli noyoblik yoqilmasa - yangi sxema qabul qilinmaydi
	// (administrator shu yerda tuzatadi), indekslar joriy sxemaga qaytariladi.
	var indexWarn []string
	if ix, ok := s.Store.(storage.IndexSyncer); ok && s.Store != nil {
		problems, err := ix.SyncIndexes(ctx, newReg, false)
		switch {
		case err != nil && applied:
			step("indekslar sinxronlanmadi", err)
		case err == nil && len(problems) > 0 && applied:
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
			if _, rerr := ix.SyncIndexes(ctx, cur, false); rerr != nil {
				err = fmt.Errorf("%w (indekslarni qaytarishda xato: %v)", err, rerr)
			}
			return nil, fmt.Errorf("%w: %v", errSchemaNeedsDB, err)
		default:
			s.SetIndexProblems(nil)
		}
	}
	if tc, ok := s.Store.(totalsConfigurer); ok && s.Store != nil {
		step("jamlanmalar sozlanmadi", tc.ConfigureTotals(newReg))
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
			if old := base.Registers[name]; newReg.Registers[name].Totals && (old == nil || !old.Totals) {
				step(name+" jamlanmasi qayta qurilmadi", ts.RebuildTotals(ctx, name))
			}
		}
		for _, name := range sortedKeys(newReg.AccountingRegisters) {
			if old := base.AccountingRegisters[name]; newReg.AccountingRegisters[name].Totals && (old == nil || !old.Totals) {
				step(name+" jamlanmasi qayta qurilmadi", ts.RebuildLedgerTotals(ctx, name))
			}
		}
		// O'chirilgan jamlanmalar jadvali bo'shatiladi (keyin qayta yoqilsa noldan quriladi).
		step("jamlanmalar sinxronlanmadi", ts.SyncTotals(ctx))
	}
	// `id:` li maydonlar xaritasi (2026-12-19): baza tuzilişi özgarmagan qayta yuklaşda ham yangi `id:` yoziladi.
	if fs, ok := s.Store.(fieldIDSyncer); ok && s.Store != nil {
		step("maydon identifikatorlari xaritasi yozilmadi", fs.SyncFieldIDs(ctx, newReg))
	}
	restart := false
	if s.OnSchemaReloaded != nil && len(failed) == 0 { // versiya oxirida: yozilmasa dastur keyingi oçilişda qayta moslaştiradi
		err := s.OnSchemaReloaded(ctx, newReg)
		if restart = errors.Is(err, ErrRestartNeeded); !restart {
			step("sxema versiyasi bazaga yozilmadi", err)
		}
	}
	if s.chartProblems(nil) != nil || s.layerError() != "" { // işga tuşişda qoldirilgan yangilaş işlovçilari (appupdate.go)
		s.updateDue.Store(true)
	}
	s.regv.Store(newReg)
	s.phoneReload()
	s.setLayerError("")
	s.SetChartProblems(nil)
	if len(failed) > 0 {
		s.reloadFrom.Store(base)
		return nil, fmt.Errorf("%w: %v", errReloadUnfinished, errors.Join(failed...))
	}
	s.reloadFrom.Store(nil)
	var notes []noteItem
	if len(changes) > 0 {
		notes = append(notes, mkNote("db_changed", fmt.Sprintf("Baza moslashtirildi (%d o'zgarish):", len(changes)), "n", len(changes)))
		notes = append(notes, changeNotes(changes)...)
	}
	notes = append(notes, mkNote("reloaded", "Sxema qayta yuklandi — foydalanuvchi rejimida yangilang (F5)."))
	if restart { // yangilaş işlovçilari ham kutadi: işga tuşişda ular migratsiyadan keyin keladi
		s.updateDue.Store(true) // keyingi "▶" ham ogohlantiradi
		notes = append(notes, mkNote("restart_needed", "DIQQAT: "+ErrRestartNeeded.Error()))
	} else if s.updateDue.Load() {
		if err := s.ApplyAppUpdate(ctx, func(f string, a ...any) { notes = append(notes, mkNote("", fmt.Sprintf(f, a...))) }); err != nil {
			notes = append(notes, mkNote("update_failed", "DIQQAT: "+err.Error(), "error", err.Error()))
		} else {
			s.updateDue.Store(false)
		}
	}
	notes = append(notes, backup...)
	if len(indexWarn) > 0 {
		list := strings.Join(indexWarn, "\n")
		notes = append(notes, mkNote("unique_off", "DIQQAT: noyoblik yoqilmadi (takrorlarni tuzating, keyin yana ▶):\n"+list, "list", list))
	}
	snapshot := func(err error) {
		if err != nil {
			notes = append(notes, mkNote("no_snapshot", "(versiya surati olinmadi: "+err.Error()+")", "error", err.Error()))
		}
	}
	// Versiyalar tarixi (B54): muvaffaqiyatli "▶" dan keyin surat (o'zgarmagan bo'lsa yangisi yozilmaydi).
	if l, lerr := s.layerMode(); lerr == nil {
		// Qatlam rejimi (B64e): surat bazadagi qatlam versiyalari tarixiga.
		l.mu.Lock()
		_, err := snapshotLayer(ctx, l, principalName(r), "▶")
		l.mu.Unlock()
		snapshot(err)
	} else {
		_, err := s.snapshotSchema(principalName(r), "▶")
		snapshot(err)
	}
	return withNotes(map[string]any{"version": newReg.Version, "changed": true, "migrated": len(changes)}, notes...), nil
}

func destructivePlan(cs []migrateChange) string {
	if len(cs) == 0 {
		return ""
	}
	lines := make([]string, len(cs))
	for i, c := range cs {
		lines[i] = "  - " + c.String()
	}
	return "\nBuzuvçi rejimda bajariladi:\n" + strings.Join(lines, "\n")
}

// checkUnknownMoves - javobi yöqolgan buzuvçi migratsiya saqlangan, administrator esa eski sxemani qaytargan bölişi mumkin.
// Bunda reyestrlar bir xil, harakat jadvali ustunining bazadagi turi esa boşqa: oddiy rejim uni özgartirmaydi va provodka
// bilan jamlanma har xil aniqlikda yozilardi. Bunday farq bölsa buzuvçi rejim tasdiği söraladi.
func (s *Server) checkUnknownMoves(ctx context.Context, newReg *metadata.SchemaRegistry) error {
	all, err := s.migrateCatalogsAndDocuments(ctx, newReg, true, true)
	if err != nil {
		return fmt.Errorf("%w: baza qaysi sxemada ekani aniqlanmadi: %w", errSchemaNeedsDB, err)
	}
	if !slices.ContainsFunc(all, migrateChange.RetypesMoves) {
		return nil
	}
	plain, err := s.migrateCatalogsAndDocuments(ctx, newReg, true, false)
	if err != nil {
		return fmt.Errorf("%w: baza qaysi sxemada ekani aniqlanmadi: %w", errSchemaNeedsDB, err)
	}
	done := map[string]bool{} // matn ustunini kengaytiriş oddiy rejimning özida bajariladi
	for _, c := range plain {
		done[c.String()] = true
	}
	for _, c := range all {
		if c.RetypesMoves() && !done[c.String()] {
			return &schemaDBError{text: "oldingi \"▶\" bazada saqlangan, undagi tuzilma hozirgi sxemaga mos emas", plan: all}
		}
	}
	return nil
}

// migrateCatalogsAndDocuments — s.Store'ning HAQIQIY backend'iga qarab
// storage/{postgres,sqlite}.MigrateSchema'ni chaqiradi. Ikkalasining
// MigrateChange turi bir xil shaklda (ataylab nusxa), shuning uchun natija
// umumiy `[]migrateChange` interfeysiga moslanadi.
func (s *Server) migrateCatalogsAndDocuments(ctx context.Context, newReg *metadata.SchemaRegistry, dryRun, destructive bool) ([]migrateChange, error) {
	switch eng := s.Store.(type) {
	case *postgres.Engine:
		cs, err := eng.MigrateSchema(ctx, newReg, dryRun, destructive)
		if err != nil {
			return nil, err
		}
		out := make([]migrateChange, len(cs))
		for i, c := range cs {
			out[i] = c
		}
		return out, nil
	case *sqlite.Engine:
		cs, err := sqlite.MigrateSchemaOpts(ctx, eng, newReg, dryRun, destructive, func(ctx context.Context, tx *sql.Tx) error {
			if s.OnSchemaMigrated == nil {
				return nil
			}
			return s.OnSchemaMigrated(ctx, tx, newReg)
		})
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

// migrateChange — postgres.MigrateChange va sqlite.MigrateChange umumiy shakli
// (ikkalasi ham bir xil String() beradi — ataylab nusxa, API bir xil hisobot
// chiqarishi uchun).
type migrateChange interface {
	String() string
	Note() (code string, args map[string]any)
	RetypesMoves() bool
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
	// Rejaga birinçi balansdan taşqari hisob qöşilsa provodkaning debeti yoki krediti böş qolişi mumkin böladi (ikkalasi birdan
	// emas), oxirgisi olinsa - yana majburiy. Migratsiya buni maʼlumotga tegmasdan bajaradi (çeklov olinadi yoki yumşoq holida qoladi).
	sides := strings.NewReplacer("debit_account UUID NOT NULL", "debit_account UUID NULL", "credit_account UUID NOT NULL", "credit_account UUID NULL")
	for _, d := range []postgres.DDL{oldDDL, newDDL} {
		for i, st := range d.CreateTables {
			d.CreateTables[i] = sides.Replace(st)
		}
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
