// Package apicmd — `irmoqapi` buyrug'i (B48a, 2026-12-01: cmd/irmoqapi va universal `irmoq run` uchun umumiy).
//
// Bosqich E: IRMOQ'ning HTTP/JSON API'sini haqiqiy
// bazaga ulab ishga tushiradigan kichik server dastur.
//
// `cmd/irmoqdemo`dan farqli — bu yerda O'RNATILGAN (embed) sxema YO'Q:
// bu server ISTALGAN foydalanuvchi sxemasi (masalan cmd/irmoqdemo/schema
// yoki uning nusxasi) bilan ishlaydi, -schema flag orqali ko'rsatiladi.
//
// Backend (2026-09-14): `-backend postgres` (standart, -db — DSN) yoki
// `-backend sqlite` (serversiz, bitta fayl, -db — fayl yo'li; Bosqich C).
// Batafsil: api paketining doc.go fayli (qamrov, cheklovlar, dizayn
// qarorlari), CLAUDE.md "Bosqich E" va "Bosqich C — Engine/Tx".
package apicmd

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/autobackup"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/internal/appmigrate"
	"github.com/Debetuz/irmoqdev/internal/conftest"
	"github.com/Debetuz/irmoqdev/internal/secfile"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"

	"github.com/Debetuz/irmoqdev/version"
)

// Main — buyruq qatori argumentlari (dastur nomisiz) bilan; chiqish kodini qaytaradi. Ctrl+C - serverni to'xtatadi.
func Main(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return MainContext(ctx, args)
}

// MainContext — Main, ctx bekor qilinganda server to'xtaydi (Windows xizmati, B68).
func MainContext(ctx context.Context, args []string) int {
	flag := flag.NewFlagSet("irmoqapi", flag.ContinueOnError)
	schemaDir := flag.String("schema", "", "Sxema papkasi (majburiy — masalan cmd/irmoqdemo/schema)")
	overlay := flag.String("overlay", "", "Sxema ustidagi qo'shimcha papkalar, vergul bilan (B40; masalan configs/savdo-boshqaruv): bir xil yo'ldagi fayl almashtiriladi, qolganlari qo'shiladi. Bu rejimda Konfigurator o'chiriladi")
	backend := flag.String("backend", "postgres", "Saqlash backend'i: \"postgres\" yoki \"sqlite\" (serversiz, bitta fayl)")
	dsn := flag.String("db", "", "Majburiy. postgres: DSN (masalan \"host=localhost user=irmoq password=irmoq dbname=irmoq sslmode=disable\"; parol jarayonlar röyxatida körinmasligi uçun: @fayl yoki env:NOM); sqlite: fayl yo'li (masalan irmoq.db — yo'q bo'lsa yaratiladi)")
	addr := flag.String("addr", ":8080", "HTTP server tinglaydigan manzil")
	applyDDL := flag.Bool("apply-ddl", false, "Ishga tushishdan OLDIN sxemadan DDL generatsiya qilib, bazaga qo'llaydi (Hisoblar rejasi bo'lsa — seed ham qiladi). Faqat DASTLABKI o'rnatishda ishlating — mavjud jadvalga qayta qo'llash idempotent EMAS (CREATE TABLE, IF NOT EXISTS'siz).")
	lang := flag.String("lang", os.Getenv("IRMOQ_LANG"), "Interfeys tili: ru (standart) | uz-Latn | uz-Cyrl | en | sxema papkasidagi i18n/<til>.json paketi")
	trustedProxy := flag.String("trusted-proxy", os.Getenv("IRMOQ_TRUSTED_PROXY"), "Dastur oldidagi işonçli proksi yoki tunnel manzili, vergul bilan (masalan 127.0.0.1): kiriş çeklovi mijozning özi manzilini X-Forwarded-For dan oladi")
	totalsCmd := flag.String("totals", "", "Registr jamlanmalari (totals) xizmat buyrug'i: \"check\" — jamlanma harakatlarga mosligini tekshiradi, \"rebuild\" — harakatlardan qayta quradi; buyruq bajarilgach dastur to'xtaydi (server ishga tushmaydi)")
	transferTo := flag.String("transfer-to", "", "SQLite -> PostgreSQL ko'chirish: nishon PostgreSQL DSN (BO'SH baza; @fayl yoki env:NOM ham böladi). Faqat -backend sqlite (-db — manba fayl) bilan; ilovani to'xtatib ishlating; bajarilgach dastur to'xtaydi")
	backupTo := flag.String("backup", "", "SQLite zaxira nusxa: fayl yoki papka yo'li (papka bo'lsa nom vaqtdan hosil bo'ladi); faqat -backend sqlite; bajarilgach dastur to'xtaydi. PostgreSQL uchun pg_dump ishlating")
	backupKeep := flag.Int("backup-keep", 0, "-backup papkasida eng yangi N nusxani qoldirish (0 — hech narsa o'chirilmaydi)")
	restoreFrom := flag.String("restore", "", "SQLite zaxira fayldan tiklash (joriy baza .before-restore-... nomiga suriladi); faqat -backend sqlite; ilovani to'xtatib ishlating; bajarilgach dastur to'xtaydi")
	showVersion := flag.Bool("version", false, "IRMOQ platforma versiyasini chiqarib, to'xtaydi")
	backupVerify := flag.String("backup-verify", "", "SQLite zaxira nusxani vaqtinchalik joyga tiklab tekshiradi (butunlik, jadvallar, tashqi kalitlar, -schema berilsa jamlanmalar) va to'xtaydi")
	if err := flag.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Println("IRMOQ " + version.Version)
		return 0
	}

	if *backupVerify != "" {
		var reg *metadata.SchemaRegistry
		if *schemaDir != "" {
			r, err := metadata.LoadDir(*schemaDir)
			if err != nil {
				fmt.Fprintf(os.Stderr, "XATO: sxema: %v\n", err)
				return 1
			}
			reg = r
		}
		rep, err := sqlite.VerifyRestore(ctx, *backupVerify, reg)
		fmt.Println(rep.File + ": " + rep.Summary())
		if err != nil {
			return 1
		}
		return 0
	}
	for _, v := range []*string{dsn, transferTo} { // PostgreSQL paroli buyruq satrida körinmasin: @fayl yoki env:NOM (O162)
		if v == dsn && *backend == "sqlite" {
			continue
		}
		s, err := secfile.Arg(*v)
		if err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			return 1
		}
		*v = s
	}
	if *backupTo != "" || *restoreFrom != "" {
		if err := backupCommand(ctx, *backend, *dsn, *schemaDir, *backupTo, *backupKeep, *restoreFrom); err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			return 1
		}
		return 0
	}
	overlayDirs = splitOverlay(*overlay)
	var err error
	if trustedProxies, err = api.ParseTrustedProxies(*trustedProxy); err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 2
	}
	if err := run(ctx, *schemaDir, *backend, *dsn, *addr, *lang, *applyDDL, *totalsCmd, *transferTo); err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	return 0
}

// totalsAdmin — ikkala backend'ning jamlanma xizmat metodlari.
type totalsAdmin interface {
	EnsureTotals(ctx context.Context, reg *metadata.SchemaRegistry) error
	SyncTotals(ctx context.Context) error
	RebuildTotals(ctx context.Context, register string) error
	RebuildLedgerTotals(ctx context.Context, ledger string) error
	CheckTotals(ctx context.Context) ([]storage.TotalsMismatch, error)
	storage.IndexSyncer
	EnsureDocumentDates(ctx context.Context, reg *metadata.SchemaRegistry) (int, error)
	SyncFieldIDs(ctx context.Context, reg *metadata.SchemaRegistry) error
	RelaxOptionalColumns(ctx context.Context, reg *metadata.SchemaRegistry, before func() error) ([]string, error)
	KeepChartMarks(ctx context.Context, reg *metadata.SchemaRegistry) ([]string, error)
}

func run(ctx context.Context, schemaDir, backend, dsn, addr, lang string, applyDDL bool, totalsCmd, transferTo string) error {
	if schemaDir == "" {
		return fmt.Errorf("-schema majburiy (sxema papkasi ko'rsatilmagan)")
	}
	if dsn == "" {
		return fmt.Errorf("-db majburiy (postgres uchun DSN, sqlite uchun fayl yo'li)")
	}

	if done, err := api.FinishSchemaWrite(schemaDir); err != nil {
		log.Printf("DIQQAT: %v", err)
	} else if done {
		log.Printf("uzilib qolgan sxema yozişi oxiriga yetkazildi: %s", schemaDir)
	}
	reg, err := metadata.LoadDirs(append([]string{schemaDir}, overlayDirs...)...)
	if err != nil {
		return fmt.Errorf("sxema yuklashda xato:\n%w", err)
	}
	if len(overlayDirs) > 0 {
		log.Printf("sxema qatlamlari: %s + %s", schemaDir, strings.Join(overlayDirs, ", "))
	}
	log.Printf("sxema yuklandi: %s (versiya %s) — %d catalog, %d register, %d document, %d chart_of_accounts, %d accounting_register",
		schemaDir, reg.Version, len(reg.Catalogs), len(reg.Registers), len(reg.Documents), len(reg.ChartsOfAccounts), len(reg.AccountingRegisters))

	if transferTo != "" {
		return runTransfer(ctx, reg, backend, dsn, transferTo)
	}
	var store storage.Engine
	var admin totalsAdmin
	switch backend {
	case "postgres":
		eng, err := postgres.Open(dsn)
		if err != nil {
			return fmt.Errorf("bazaga ulanib bo'lmadi: %w", err)
		}
		defer eng.Close()
		if applyDDL {
			// `migrations:` boşlang'iç maʼlumotni yaratadi (masalan Savdo'da asosiy taşkilot) - SQLite'dagidek, faqat yangi bazada.
			n, err := appmigrate.Install(ctx, eng, reg, log.Printf, lang)
			if err != nil {
				return err
			}
			log.Printf("DDL bazaga qo'llandi (%d operator)", n)
		} else {
			want, err := postgres.SchemaTables(reg)
			if err != nil {
				return fmt.Errorf("DDL generatsiyasida xato: %w", err)
			}
			// Manzil (DSN) yozilmaydi: içida parol böladi.
			if err := checkHasTables(ctx, want, eng.DataTables, ""); err != nil {
				return err
			}
		}
		eng.ConfigureTotals(reg)
		store, admin = eng, eng
	case "sqlite":
		want, err := sqlite.SchemaTables(reg)
		if err != nil {
			return fmt.Errorf("DDL generatsiyasida xato: %w", err)
		}
		if !applyDDL {
			if err := checkSQLiteFile(dsn, want); err != nil {
				return err
			}
		}
		eng, err := sqlite.Open(dsn)
		if err != nil {
			return fmt.Errorf("SQLite faylini ochib bo'lmadi: %w", err)
		}
		defer eng.Close()
		if applyDDL {
			// -apply-ddl faqat yangi baza uçun: `migrations:` boşlang'iç maʼlumotni yaratadi, dasturdagidek (masalan
			// Savdo 2.0 da asosiy taşkilot). Mavjud bazani bu rejim moslaştirmaydi - uni dastur (.exe) oçişi yangilaydi.
			n, err := appmigrate.Install(ctx, eng, reg, log.Printf, lang)
			if err != nil {
				return err
			}
			log.Printf("DDL SQLite fayliga qo'llandi (%d operator): %s", n, dsn)
		} else if err := checkHasTables(ctx, want, eng.DataTables, ": "+dsn); err != nil {
			return err
		}
		if err := eng.ConfigureTotals(reg); err != nil {
			return fmt.Errorf("jamlanmalarni sozlashda xato: %w", err)
		}
		store, admin = eng, eng
	default:
		return fmt.Errorf("noma'lum -backend %q (ruxsat etilgan: postgres, sqlite)", backend)
	}

	// Hisoblarning balansdan taşqari belgisi (2026-12-31): server tuzilmani özi moslaştirmaydi, provodka qoidasi esa bazadagi
	// belgiga tayanadi. Sxemadagi yangi belgi "▶" da eski provodkalar bilan soliştirilib yoziladi, ungaça - bazadagisi.
	marks, err := admin.KeepChartMarks(ctx, reg)
	if err != nil {
		return err
	}
	if len(marks) > 0 {
		how := marksAdvice(backend, len(overlayDirs) > 0)
		log.Printf("DIQQAT: hisoblarning balansdan taşqari belgisi (off_balance) sxemada boşqa, bazadagisi işlaydi: %s. %s", strings.Join(marks, "; "), how)
		marks = append(marks, how)
	}

	// Hujjat sanasi (2026-12-06, saqlash formati 4): eski bazada ustun qo'shiladi va to'ldiriladi (idempotent).
	if n, err := admin.EnsureDocumentDates(ctx, reg); err != nil {
		return fmt.Errorf("hujjat sanasini tayyorlashda xato: %w", err)
	} else if n > 0 {
		log.Printf("hujjat sanasi to'ldirildi: %d ta hujjat (o'tkazilganlari - harakatlar sanasi, qolganlari - yaratilgan vaqt)", n)
	}

	// `id:` li maydonlarning joriy ustun nomi (2026-12-19): keyingi qayta nomlaş "yangi ustun" deb öqilmasin.
	if err := admin.SyncFieldIDs(ctx, reg); err != nil {
		return fmt.Errorf("maydon identifikatorlari xaritasini yozishda xato: %w", err)
	}

	// Ixtiyoriy maydonlarda qolgan eski NOT NULL (2026-12-26): server tuzilmani özi moslaştirmaydi, lekin bu çeklov böş
	// qoldirilgan maydonni rad etardi. Maʼlumot özgarmaydi, topilmasa heç narsa qilinmaydi.
	relaxed, err := admin.RelaxOptionalColumns(ctx, reg, nil)
	if err != nil {
		return fmt.Errorf("ixtiyoriy maydon ustunlarini tuzatişda xato: %w", err)
	}
	for _, c := range relaxed {
		log.Printf("baza: %s", c)
	}

	// Jamlanma keyin yoqilgan registr: jadvali eski bazada yöq, server esa tuzilmani özi moslaştirmaydi (O202).
	if err := admin.EnsureTotals(ctx, reg); err != nil {
		return fmt.Errorf("jamlanma jadvalini tayyorlashda xato: %w", err)
	}

	if totalsCmd != "" {
		return runTotalsCmd(ctx, reg, admin, totalsCmd)
	}
	// Jamlanma bo'sh, harakatlar bor (masalan totals keyin yoqilgan) — bir martalik qayta qurish.
	if err := admin.SyncTotals(ctx); err != nil {
		return fmt.Errorf("jamlanmalarni sinxronlashda xato: %w", err)
	}
	// E'lon qilingan indekslar (B66).
	indexProblems, err := admin.SyncIndexes(ctx, reg, false)
	if err != nil {
		return fmt.Errorf("indekslarni sinxronlashda xato: %w", err)
	}
	for _, p := range indexProblems {
		log.Printf("DIQQAT: %s", p.String())
	}

	srv := api.NewServer(reg, store)
	srv.SetIndexProblems(indexProblems)
	srv.SetChartProblems(marks)
	// SchemaDir (2026-09-18, Konfigurator) — `-schema` HAR DOIM haqiqiy disk
	// papkasi (irmoqapi go:embed ishlatmaydi, cmd/irmoqdemo'dan farqli),
	// shuning uchun bu yerda shartsiz o'rnatiladi: `GET /configurator`
	// har doim ishlaydi (`standalone`da esa SchemaDir bo'sh qoladi, chunki
	// u faylni disk'dan emas, go:embed FS'dan o'qiydi — 501).
	srv.SchemaDir = schemaDir
	srv.PackBase = PackBase
	srv.RunConfigTest = RunConfigTest
	srv.DefaultLang = lang
	srv.TrustedProxies = trustedProxies
	srv.Backend = backend
	if backend == "sqlite" {
		srv.DBPath = dsn
		srv.AuthPath = sqliteAuthPath(dsn, schemaDir)
		if err := secfile.Check(srv.AuthPath); err != nil {
			return err
		}
	}
	srv.PackFS = os.DirFS(schemaDir)
	if all, _, err := metadata.ExpandLayers([]string{schemaDir}); err == nil && len(all) > 1 && len(overlayDirs) == 0 {
		// Paketlar (2026-12-12): Konfigurator dastur papkasini tahrirlaydi (paketlar faqat öqiladi), PackFS - hammasi.
		layers := make([]fs.FS, len(all))
		for i, d := range all {
			layers[i] = os.DirFS(d)
		}
		srv.PackFS = metadata.NewOverlayFS(layers...)
	}
	if len(overlayDirs) > 0 {
		// Qatlamli sxemada Konfigurator faqat asos papkani ko'rardi va "Play" qatlamlarni yo'qotardi -
		// shuning uchun o'chiriladi (501); qatlam fayllari qo'lda tahrirlanadi.
		srv.SchemaDir = ""
		all, _, _ := metadata.ExpandLayers(append([]string{schemaDir}, overlayDirs...))
		layers := make([]fs.FS, len(all))
		for i, d := range all {
			layers[i] = os.DirFS(d)
		}
		srv.PackFS = metadata.NewOverlayFS(layers...)
	}
	srv.LogStorageAdvice()
	srv.RestoreUnposted(ctx, log.Printf) // oldingi safar yarmida uzilgan tahrir (0.62): hammasidan oldin
	// Konfiguratsiya relizi (B50): yangi relizda yangilash ishlovchilari bir marta bajariladi.
	if err := applyAppUpdate(ctx, srv, store, reg, log.Printf); err != nil {
		return err
	}
	// Avtomatik zaxira (2026-12-01, B1): app.yaml -> backup.
	if reg.App != nil && reg.App.Backup != nil {
		if backend == "sqlite" {
			srv.Backups = autobackup.ForSQLite(dsn, reg.App.Backup, srv.AuthFile)
		} else {
			srv.Backups = autobackup.ForPostgres(dsn, reg.App.Backup, srv.AuthFile)
		}
		srv.WireBackupChecks() // B77: tiklash tekshiruvi va S3
		srv.Backups.Start(ctx, time.Minute)
		log.Printf("avtomatik zaxira: har %s, papka %s, oxirgi %d ta saqlanadi", reg.App.Backup.Every, srv.Backups.Dir, reg.App.Backup.KeepLast)
	}
	if created, err := srv.SetupAdminFile(ctx, os.Getenv(api.AdminPasswordEnv)); err != nil {
		return err
	} else if created {
		log.Printf("administrator yaratildi: admin")
	}
	// Port band bölsa - fon işlari boşlanmasdan oldin xato.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	// Reglament ishlari (B28).
	srv.StartJobs(ctx)
	if n := len(reg.ScheduledJobs); n > 0 {
		log.Printf("reglament ishlari: %d ta (jadval bo'yicha, server mahalliy vaqti)", n)
	}
	// Outbox (2026-12-07): sxemada outbox_endpoints bo'lsa - tashqi tizimlarga xabar yuboruvchi.
	if n := len(reg.OutboxEndpoints()); n > 0 {
		srv.StartOutbox(ctx)
		log.Printf("outbox: %d ta manzil, yuboruvchi ishga tushdi", n)
	}
	// Telegram (2026-12-08): sxemada telegram_bots bo'lsa - sozlangan botlar xabarlarini olish (long polling).
	if n := len(reg.TelegramBots()); n > 0 {
		srv.StartTelegram(ctx)
		log.Printf("telegram: %d ta bot", n)
	}
	// Telefon roboti (O148): sxemada phone_lines bölsa - administrator yoqqan liniyalar.
	if n := len(reg.PhoneLines()); n > 0 {
		srv.StartPhone(ctx)
		log.Printf("telefon: %d ta liniya", n)
	}
	log.Printf("IRMOQ API (%s): %s manzilida tinglanmoqda (konfigurator: http://%s/configurator)", backend, addr, addr)
	hs := &http.Server{Addr: addr, Handler: srv.Routes(), ReadHeaderTimeout: 10 * time.Second}
	srv.TrackConns(hs)
	hs.RegisterOnShutdown(srv.StopLive) // B72: SSE ulanishlari Shutdown'ni kutib qolmasin
	errCh := make(chan error, 1)
	go func() { errCh <- hs.Serve(ln) }()
	select {
	case err := <-errCh:
		_ = srv.Shutdown(hs, 10*time.Second, api.JobShutdownGrace, log.Printf) // boşlangan işlar baza yopilişidan oldin tugasin
		return err
	case <-ctx.Done():
		log.Printf("server to'xtatilmoqda")
		return srv.Shutdown(hs, 10*time.Second, api.JobShutdownGrace, log.Printf)
	}
}

// runTotalsCmd — `-totals check|rebuild` buyrug'i.
func runTotalsCmd(ctx context.Context, reg *metadata.SchemaRegistry, admin totalsAdmin, cmd string) error {
	switch cmd {
	case "check":
		mm, err := admin.CheckTotals(ctx)
		if err != nil {
			return fmt.Errorf("jamlanmani tekshirishda xato: %w", err)
		}
		if len(mm) == 0 {
			log.Printf("jamlanmalar harakatlarga mos")
			return nil
		}
		for _, m := range mm {
			log.Printf("MOS EMAS: %s %v oy=%s kutilgan=%v (%d ta harakat) jamlanmada=%v (%d)", m.Register, m.Dims, m.Month, m.Expected, m.ExpectedCount, m.Actual, m.ActualCount)
		}
		return fmt.Errorf("%d ta jamlanma qatori mos emas (tuzatish: -totals rebuild)", len(mm))
	case "rebuild":
		n := 0
		for name, r := range reg.Registers {
			if !r.Totals {
				continue
			}
			if err := admin.RebuildTotals(ctx, name); err != nil {
				return fmt.Errorf("%s jamlanmasini qayta qurishda xato: %w", name, err)
			}
			log.Printf("%s jamlanmasi qayta qurildi", name)
			n++
		}
		for name, r := range reg.AccountingRegisters {
			if !r.Totals {
				continue
			}
			if err := admin.RebuildLedgerTotals(ctx, name); err != nil {
				return fmt.Errorf("%s jamlanmasini qayta qurishda xato: %w", name, err)
			}
			log.Printf("%s (buxgalteriya registri) jamlanmasi qayta qurildi", name)
			n++
		}
		if n == 0 {
			log.Printf("sxemada totals yoqilgan registr yo'q")
		}
		return nil
	default:
		return fmt.Errorf("noma'lum -totals %q (ruxsat etilgan: check, rebuild)", cmd)
	}
}

// backupCommand - `-backup` / `-restore` (faqat SQLite; autobackup.Command). schemaDir - eski joydagi auth.json uçun, böş bölişi mumkin.
func backupCommand(ctx context.Context, backend, dbPath, schemaDir, backupTo string, keep int, restoreFrom string) error {
	if backend != "sqlite" {
		return fmt.Errorf("-backup/-restore faqat -backend sqlite uchun (PostgreSQL: pg_dump/pg_restore)")
	}
	if dbPath == "" {
		return fmt.Errorf("-db majburiy (SQLite fayl yo'li)")
	}
	auth := sqliteAuthPath(dbPath, schemaDir)
	if auth == "" {
		auth = filepath.Join(schemaDir, "auth.json")
	}
	return autobackup.Command(ctx, dbPath, auth, backupTo, keep, restoreFrom)
}

// RunConfigTest - Konfiguratordagi "Testlar": bitta `tests/<name>.tengo` vaqtinçalik SQLite bazada (`irmoq test` bilan bir xil).
func RunConfigTest(ctx context.Context, schemaDir, name string) (any, error) {
	res, err := conftest.Run(ctx, conftest.Options{SchemaDir: schemaDir, Run: regexp.MustCompile("^" + regexp.QuoteMeta(name) + "$")})
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": name, "ok": res[0].Passed(), "error": res[0].Error, "checks": res[0].Checks, "ms": res[0].Duration.Milliseconds()}, nil
}

// PackBase — universal irmoq.exe yo'li (B48d): cmd/irmoq o'rnatadi, Konfiguratorda "Dastur yig'ish" yoqiladi.
// Alohida irmoqapi.exe da bo'sh (undan tayyor mahsulot chiqmaydi).
var PackBase string

// marksAdvice - bazaga yozilmagan off_balance belgisini kim yozadi. -overlay rejimida Konfigurator yopiq (SchemaDir böş), dasturning
// .exe si esa faqat SQLite bazani oçadi.
func marksAdvice(backend string, overlay bool) string {
	switch {
	case !overlay:
		return "Yangisini Konfiguratordagi ▶ yozadi"
	case backend == "sqlite":
		return "Yangisini dasturning .exe si yozadi: irmoq pack bilan yiğib, şu bazani u bilan bir marta oçing (-overlay rejimida Konfigurator yopiq)"
	}
	return "Yangisini yoziş uçun qatlam fayllarini asosiy sxema papkasining nusxasiga qöşing, serverni şu papka bilan, -overlay siz oçing va Konfiguratorda ▶ bosing"
}

// overlayDirs — `-overlay` qatlamlari (B40).
var overlayDirs []string

// trustedProxies - `-trusted-proxy` (api.Server.TrustedProxies).
var trustedProxies []netip.Prefix

func splitOverlay(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// sqliteAuthPath — foydalanuvchilar fayli (2026-12-01): SQLite bazasining yonidagi `<baza>.auth.json` -
// qadoqlangan dastur (standalone) ham shu faylni ishlatadi, shuning uchun bir baza `Savdo.exe` bilan ham,
// `irmoq run` bilan ham bir xil foydalanuvchilar bilan ochiladi. Faqat bazada fayl yo'q va sxema papkasida
// eski `auth.json` bor bo'lsa - o'sha (oldingi xatti-harakat; mavjud o'rnatishlar buzilmasin). "" - sxema papkasi.
func sqliteAuthPath(dbPath, schemaDir string) string {
	dbAuth := dbPath + ".auth.json"
	if _, err := os.Stat(dbAuth); err == nil {
		return dbAuth
	}
	if _, err := os.Stat(filepath.Join(schemaDir, "auth.json")); schemaDir != "" && err == nil {
		return ""
	}
	return dbAuth
}
