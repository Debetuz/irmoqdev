// Package standalone — Bosqich D (ROADMAP.md §2.4): sxemasi dastur ichiga
// o'rnatilgan (go:embed), serversiz, bitta faylli IRMOQ ilovasi.
//
// `cmd/irmoq-build` foydalanuvchi sxema papkasidan kichik main.go
// generatsiya qiladi — u faqat shu paketning Main funksiyasini chaqiradi.
// Butun mantiq shu yerda (generatsiya qilingan kodda EMAS), shuning uchun
// oddiy Go testlari bilan tekshiriladi.
//
// Ishga tushganda: sxemani yuklaydi -> SQLite faylini ochadi (fayl yangi
// bo'lsa: DDL + Hisoblar rejasi seed + sxema versiyasi yoziladi; mavjud
// bo'lsa: sxema versiyasi solishtiriladi va farq migratsiya qilinadi) ->
// HTTP/JSON API'ni (api paketi) tinglaydi. Standart manzil - 127.0.0.1:8080:
// birinçi administrator yaratilmaguniça API oçiq (api/doc.go), şuning uçun
// taşqi tarmoqqa ataylab oçilmaydi.
package standalone

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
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
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/autobackup"
	"github.com/Debetuz/irmoqdev/internal/appmigrate"
	"github.com/Debetuz/irmoqdev/internal/secfile"
	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"github.com/Debetuz/irmoqdev/internal/winsvc"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
	"github.com/Debetuz/irmoqdev/transfer"

	"github.com/Debetuz/irmoqdev/version"
)

// DefaultAddr — standart tinglash manzili (faqat shu kompyuter).
const DefaultAddr = "127.0.0.1:8080"

// shutdownGrace - yopilişda oçiq sörovlar şunça kutiladi (qayta ötkaziş uçun - api.RepostShutdownWait).
var shutdownGrace = 5 * time.Second

// jobGrace - ketayotgan reglament işiga tugaş uçun beriladigan muddat, keyin u töxtatiladi (api.Server.Shutdown).
var jobGrace = api.JobShutdownGrace

// updateExitMax - yangilaşda eski jarayon boşlangan işni köpi bilan şunça kutadi: nazoratçi 60 soniyadan keyin yangisini
// işga tuşiradi (internal/selfupdate, waitExit).
const updateExitMax = 50 * time.Second

// waitUpdateExit - jarayonni majburan tugatişdan oldin kutadi: kamida min, iş ketayotgan bölsa max gaça.
func waitUpdateExit(busy func() string, min, max time.Duration) {
	start := time.Now()
	for time.Sleep(min); busy != nil && busy() != "" && time.Since(start) < max; {
		time.Sleep(100 * time.Millisecond)
	}
}

// metaTable — ilova darajasidagi xizmat jadvali. Foydalanuvchi jadvallari
// har doim kind prefiksi bilan nomlanadi (catalog_, register_, ...), shuning
// uchun to'qnashuv yo'q.
const (
	metaTable         = "irmoq_meta"
	metaSchemaVersion = "schema_version"
	// metaUpdateBackup - "<eski versiya>|<yangi versiya>|<zaxira yöli>": şu ötiş uçun olingan zaxira (tekşiruv M10).
	metaUpdateBackup  = "update_backup"
	metaStorageFormat = "storage_format"
)

// unfinished - bazadagi sxema versiyasiga qöşimça: tuzilma şu sxemaga keltirilgan, lekin u töliq qöllanmagan (keyingi qadam
// yiqilgan, belgilari rad etilgan yoki bu asos sxema, qatlam yuklanmagan). Tuzilma bilan bitta tranzaksiyada yoziladi. Eski
// versiya qolaversa, eski fayllar qaytarilganda moslaştiriş ötkazib yuborilardi, bazada esa nomi almaşgan ustun turardi.
const unfinished = "+tugallanmagan"

// putMeta - xizmat jadvaliga bir neçta qiymat (bori almaştiriladi).
func putMeta(ctx context.Context, conn interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, values map[string]string) error {
	for key, value := range values {
		if _, err := conn.ExecContext(ctx, "INSERT INTO "+metaTable+" (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value); err != nil {
			return fmt.Errorf("sxema versiyasi yangilanmadi: %w", err)
		}
	}
	return nil
}

// Options — Run sozlamalari.
type Options struct {
	// Addr — tinglash manzili; bo'sh bo'lsa DefaultAddr.
	Addr string
	// DBPath — SQLite ma'lumotlar fayli (majburiy; yo'q bo'lsa yaratiladi).
	DBPath string
	// Ready — ixtiyoriy: server tinglashni boshlagach haqiqiy manzil bilan
	// chaqiriladi (masalan Addr "127.0.0.1:0" bo'lganda).
	Ready func(addr string)
	// Logf — ixtiyoriy log funksiyasi (nil bo'lsa log.Printf).
	Logf func(format string, args ...any)
	// Lang — interfeysning standart tili (ru | uz-Latn | uz-Cyrl | en yoki
	// sxemadagi `i18n/<til>.json` paketi); bo'sh bo'lsa ru.
	Lang string
	// TrustedProxies - `-trusted-proxy` (api.Server.TrustedProxies).
	TrustedProxies []netip.Prefix
	// AllowDestructive - sxemada yo'q ustunlarni ma'lumoti bilan O'CHIRISHga va ustun turini o'zgartirishga ruxsat
	// (-allow-destructive). Standart - yo'q: bunday sxema o'zgarishi rad etiladi.
	AllowDestructive bool
	// LockedConfig - qulflangan (pullik) nashr (`irmoq pack -lock`, B64): Konfiguratorda asos fayllari
	// ochilmaydi va o'zgartirilmaydi, faqat yangi obyektlar qo'shiladi.
	LockedConfig bool
	// Update - ixtiyoriy: dasturni o'zidan yangilash xizmati (B74); server manzili ma'lum bo'lgach chaqiriladi.
	Update func(reg *metadata.SchemaRegistry, addr string) *selfupdate.Host
	// IdleProbe - ixtiyoriy: server yaratilgaç oxirgi faollikdan beri ötgan vaqtni beradigan funksiya bilan
	// çaqiriladi (brauzer rejimida dastur brauzer yopilgaç özi tugaşi uçun, browseridle.go).
	IdleProbe func(idleFor func() time.Duration)
	// UIProbe - ixtiyoriy: server yaratilgaç "interfeys sahifasi oçildimi" funksiyasi bilan çaqiriladi (Edge ilova
	// oynasi haqiqatan oçilganini tekşiriş uçun, appwindow_check.go).
	UIProbe func(opened func() bool)
}

// Run — ilovani ctx bekor qilinguncha ishga tushiradi; bekor qilinganda
// serverni to'xtatib nil qaytaradi. Ishga tushish xatolari (sxema, fayl,
// port) darhol qaytadi.
//
// Mavjud ma'lumotlar fayli BOSHQA sxema versiyasi bilan yaratilgan bo'lsa
// (2026-09-27'dan beri) avval Catalog/Document'dan TASHQARIDAGI jadvallar
// (Register/InformationRegister/ChartOfAccounts/AccountingRegister) haqiqiy
// bazadagi bilan BAYTMA-BAYT mos ekani tekshiriladi (`otherTablesMatch` —
// Konfigurator "Play"dagi `otherDDLChanged`ning standalone tengdoshi, lekin
// eski reyestr saqlanmagani uchun ikki reyestrni emas, to'g'ridan-to'g'ri
// DB HAQIQATINI reg bilan solishtiradi). Mos bo'lsa, Catalog/Document
// tomoni `sqlite.MigrateSchema` bilan YANGI baza yaratmasdan moslashtiriladi
// (qarang storage/sqlite/migrate.go). Mos bo'lmasa — hamon rad etiladi:
// bunday o'zgarish migratsiya qamrovidan tashqarida, yangi baza kerak.
func Run(ctx context.Context, schema fs.FS, opts Options) error {
	logf := opts.Logf
	if logf == nil {
		logf = log.Printf
	}
	addr := opts.Addr
	if addr == "" {
		addr = DefaultAddr
	}
	if opts.DBPath == "" {
		return fmt.Errorf("standalone: ma'lumotlar fayli (DBPath) ko'rsatilmagan")
	}
	if err := secfile.Check(authFilePath(opts.DBPath)); err != nil {
		return err
	}

	reg, err := metadata.LoadFS(schema, ".")
	if err != nil {
		return fmt.Errorf("sxema yuklashda xato:\n%w", err)
	}

	_, statErr := os.Stat(opts.DBPath)
	fresh := errors.Is(statErr, fs.ErrNotExist)
	if statErr != nil && !fresh {
		return fmt.Errorf("ma'lumotlar fayli tekshirilmadi (%s): %w", opts.DBPath, statErr)
	}

	eng, err := sqlite.Open(opts.DBPath)
	if err != nil {
		return err
	}
	defer func() { _ = eng.Close() }()

	// Konfiguratsiya qatlami (B64): mijoz/hamkor o'zgarishlari bazada. Yangi faylda qatlam yo'q.
	var layerErr error
	if !fresh {
		baseReg := reg
		if reg, layerErr, err = effectiveSchema(ctx, eng, schema, baseReg); err != nil {
			return err
		}
		if layerErr != nil {
			logf("DIQQAT: konfiguratsiya qatlami bilan sxema yuklanmadi, dastur asos konfiguratsiya bilan ochildi (Konfiguratorda tuzating): %v", layerErr)
		}
	}

	var chartProblems []string
	if fresh {
		if err := initDatabase(ctx, eng, reg, opts.Lang); err != nil {
			_ = eng.Close()
			removeDBFiles(opts.DBPath)
			return fmt.Errorf("yangi ma'lumotlar fayli tayyorlanmadi (chala fayl o'chirildi): %w", err)
		}
		logf("yangi ma'lumotlar fayli yaratildi: %s", opts.DBPath)
	} else if err := checkSchemaVersion(ctx, eng, reg, opts.DBPath, opts.AllowDestructive, layerErr != nil, &chartProblems, logf, opts.Lang); err != nil {
		var fr *formatRollbackError
		if errors.As(err, &fr) {
			_ = eng.Close()
			return fr.restore(ctx, opts.DBPath, logf)
		}
		return err
	}

	// `id:` li maydonlarning joriy ustun nomi xaritaga yoziladi (2026-12-19): yangi yaratilgan yoki sxemasi hali
	// özgarmagan bazada xarita böş edi va birinçi qayta nomlaş "yangi ustun" deb öqilardi.
	if err := eng.SyncFieldIDs(ctx, reg); err != nil {
		return fmt.Errorf("maydon identifikatorlari xaritasini yozishda xato: %w", err)
	}
	if err := eng.ConfigureTotals(reg); err != nil {
		return fmt.Errorf("jamlanmalarni sozlashda xato: %w", err)
	}
	if err := eng.SyncTotals(ctx); err != nil {
		return fmt.Errorf("jamlanmalarni sinxronlashda xato: %w", err)
	}
	// E'lon qilingan indekslar (B66). Takrorlar bo'lsa noyoblik yoqilmaydi, dastur ochiladi (yangi reliz
	// mijoz bazasini ochmay qo'ymasligi kerak) - administratorga ogohlantirish.
	indexProblems, err := eng.SyncIndexes(ctx, reg, layerErr != nil)
	if err != nil {
		return fmt.Errorf("indekslarni sinxronlashda xato: %w", err)
	}
	for _, p := range indexProblems {
		logf("DIQQAT: %s", p.String())
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("%s manzilini tinglab bo'lmadi (port band emasmi?): %w", addr, err)
	}
	apiSrv := api.NewServer(reg, eng)
	if opts.IdleProbe != nil {
		opts.IdleProbe(apiSrv.IdleFor)
	}
	if opts.UIProbe != nil {
		opts.UIProbe(apiSrv.UIOpened)
	}
	apiSrv.DefaultLang = opts.Lang
	apiSrv.TrustedProxies = opts.TrustedProxies
	apiSrv.PackFS = schema
	apiSrv.Backend = "sqlite"
	apiSrv.DBPath = opts.DBPath
	// Foydalanuvchilar va rollar biriktirilishi baza fayli yonida (2026-10-01, RBAC). Fayl yo'q bo'lsa — ochiq rejim.
	apiSrv.AuthPath = authFilePath(opts.DBPath)
	// Konfigurator bazadagi qatlamga yozadi (B64); "▶" dan keyin bazadagi sxema versiyasi yangilanadi.
	apiSrv.SetIndexProblems(indexProblems)
	apiSrv.SetChartProblems(chartProblems)
	apiSrv.LayerBase = schema
	apiSrv.LayerLocked = opts.LockedConfig
	if layerErr != nil {
		apiSrv.SetLayerError(layerErr.Error())
	}
	apiSrv.OnSchemaMigrated = func(ctx context.Context, tx *sql.Tx, r *metadata.SchemaRegistry) error {
		return putMeta(ctx, tx, map[string]string{metaSchemaVersion: r.Version + unfinished})
	}
	apiSrv.OnSchemaReloaded = func(ctx context.Context, r *metadata.SchemaRegistry) error {
		// Maʼlumot migratsiyasi (app.yaml) faqat oçilişda bajariladi. Kutayotgani bölsa (oçilişda qatlam buzuq edi yoki sxemada
		// hozir qöşildi) versiya "tugallanmagan" qoladi: aks holda keyingi oçiliş "sxema özgarmagan" deb uni ötkazib yuborardi.
		pending, err := appmigrate.Pending(ctx, eng, r)
		if err != nil {
			return err
		}
		v := r.Version
		if pending {
			v += unfinished
		}
		if _, err := eng.DB().ExecContext(ctx, "UPDATE "+metaTable+" SET value = ? WHERE key = ?", v, metaSchemaVersion); err != nil {
			return err
		}
		if pending {
			return api.ErrRestartNeeded
		}
		return nil
	}
	apiSrv.LogStorageAdvice()
	apiSrv.RestoreUnposted(ctx, logf) // oldingi safar yarmida uzilgan tahrir (0.62): hammasidan oldin
	// Konfiguratsiya relizi (B50): yangi relizda yangilash ishlovchilari bir marta bajariladi.
	if err := apiSrv.ApplyAppUpdate(ctx, logf); err != nil {
		return err
	}
	// Avtomatik zaxira (2026-12-01, B1): app.yaml -> backup; foydalanuvchilar fayli ham nusxalanadi.
	if reg.App != nil && reg.App.Backup != nil {
		apiSrv.Backups = autobackup.ForSQLite(opts.DBPath, reg.App.Backup, backupAuth)
		apiSrv.WireBackupChecks() // B77: har nusxa tiklab tekshiriladi, sozlangan bo'lsa S3 ga yuklanadi
		apiSrv.Backups.Start(ctx, time.Minute)
		logf("avtomatik zaxira: har %s, papka %s, oxirgi %d ta saqlanadi", reg.App.Backup.Every, apiSrv.Backups.Dir, reg.App.Backup.KeepLast)
	}
	// Reglament ishlari (B28).
	apiSrv.StartJobs(ctx)
	if n := len(reg.ScheduledJobs); n > 0 {
		logf("reglament ishlari: %d ta", n)
	}
	// Outbox (2026-12-07).
	if n := len(reg.OutboxEndpoints()); n > 0 {
		apiSrv.StartOutbox(ctx)
		logf("outbox: %d ta manzil", n)
	}
	// Telegram (2026-12-08).
	if n := len(reg.TelegramBots()); n > 0 {
		apiSrv.StartTelegram(ctx)
		logf("telegram: %d ta bot", n)
	}
	// Telefon roboti (O148).
	if n := len(reg.PhoneLines()); n > 0 {
		apiSrv.StartPhone(ctx)
		logf("telefon: %d ta liniya", n)
	}
	if opts.Update != nil {
		apiSrv.Update = opts.Update(reg, ln.Addr().String())
		if h := apiSrv.Update; h != nil && h.Busy == nil {
			h.Busy = func() string { // yuklab olinguniça boşlangan iş ham qayta işga tuşirişda uzilmasin
				if apiSrv.WorkRunning() {
					return "reglament yoki fon işi bajarilmoqda, tugaşini kuting"
				}
				return ""
			}
			h.Reserve = func() (func(), string) {
				release, err := apiSrv.ReserveRestart()
				if err != nil {
					return nil, err.Error()
				}
				return release, ""
			}
		}
	}
	srv := &http.Server{Handler: apiSrv.Routes(), ReadHeaderTimeout: 10 * time.Second}
	apiSrv.TrackConns(srv)
	srv.RegisterOnShutdown(apiSrv.StopLive) // B72: SSE ulanishlari Shutdown'ni kutib qolmasin
	logf("IRMOQ ishga tushdi — brauzerda oching: http://%s/ (ma'lumotlar: %s)", ln.Addr(), opts.DBPath)
	if opts.Ready != nil {
		opts.Ready(ln.Addr().String())
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		_ = apiSrv.Shutdown(srv, shutdownGrace, jobGrace, logf) // boşlangan işlar baza yopilişidan oldin tugasin
		return fmt.Errorf("HTTP server to'xtadi: %w", err)
	case <-ctx.Done():
		if err := apiSrv.Shutdown(srv, shutdownGrace, jobGrace, logf); err != nil {
			return fmt.Errorf("server to'xtatilmadi: %w", err)
		}
		<-serveErr
		return nil
	}
}

// initDatabase — yangi faylga DDL, Hisoblar rejasi seed va sxema versiyasini
// yozadi.
func initDatabase(ctx context.Context, eng *sqlite.Engine, reg *metadata.SchemaRegistry, lang ...string) error {
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		return fmt.Errorf("DDL generatsiyasida xato: %w", err)
	}
	stmts := append(ddl.Statements(), fmt.Sprintf("CREATE TABLE %s (key TEXT PRIMARY KEY, value TEXT NOT NULL);", metaTable))
	if err := sqlite.ApplyDDL(ctx, eng.DB(), stmts); err != nil {
		return fmt.Errorf("DDL qo'llashda xato: %w", err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		return fmt.Errorf("Hisoblar rejasi seed qilishda xato: %w", err)
	}
	if err := appmigrate.Run(ctx, eng, reg, func(string, ...any) {}, lang...); err != nil {
		return fmt.Errorf("ma'lumot migratsiyasida xato: %w", err)
	}
	if _, err := eng.DB().ExecContext(ctx, "INSERT INTO "+metaTable+" (key, value) VALUES (?, ?)", metaSchemaVersion, reg.Version); err != nil {
		return fmt.Errorf("sxema versiyasi yozilmadi: %w", err)
	}
	if _, err := eng.DB().ExecContext(ctx, "INSERT INTO "+metaTable+" (key, value) VALUES (?, ?)", metaStorageFormat, metadata.StorageFormat); err != nil {
		return fmt.Errorf("saqlash formati yozilmadi: %w", err)
	}
	return nil
}

// checkStorageFormat — baza fayli dasturdan YANGIROQ saqlash formatida bo'lsa xato (eski dastur
// uni migratsiya qilishga urinmasligi uchun). Yozuv yo'q (format kiritilishidan oldingi baza) —
// xato emas. O'qilgan qiymatni qaytaradi ("" — yozuv yo'q).
func checkStorageFormat(ctx context.Context, eng *sqlite.Engine, path string) (string, error) {
	var stored string
	err := eng.DB().QueryRowContext(ctx, "SELECT value FROM "+metaTable+" WHERE key = ?", metaStorageFormat).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		// Belgisiz baza - format 3 (v0.7.0) dan oldingi. Uning uçun yangilaş qadamlari yöq (B51a); avval u joriy format
		// deb belgilanib buzuq holda oçilardi (tekşiruv M4, 2026-12-20).
		return "", legacyFormatError(path, "belgisiz")
	}
	if err != nil {
		return "", fmt.Errorf("saqlash formati o'qilmadi: %w", err)
	}
	have, err1 := strconv.Atoi(stored)
	cur, err2 := strconv.Atoi(metadata.StorageFormat)
	if err1 != nil || err2 != nil {
		return stored, fmt.Errorf("%s: saqlash formati tushunarsiz (%q)", path, stored)
	}
	if have < baselineStorageFormat {
		return stored, legacyFormatError(path, stored)
	}
	if have > cur {
		return stored, fmt.Errorf("%s dasturdan yangiroq saqlash formatida (faylda %d, dasturda %d) — bu fayl dasturning keyinroq versiyasi bilan yaratilgan. Dasturni yangilang; fayl o'zgartirilmadi", path, have, cur)
	}
	return stored, nil
}

// legacyFormatError - v0.7.0 dan oldingi (1-2) saqlaş formati: qöllab-quvvatlanmaydi, fayl özgartirilmaydi.
func legacyFormatError(path, have string) error {
	return fmt.Errorf("%s eski saqlash formatida (%s; v0.7.0 dan oldingi) - bu format qo'llab-quvvatlanmaydi. Ma'lumotni yangi bazaga ko'chiring yoki dasturni yangi fayl bilan ishga tushiring (-db); fayl o'zgartirilmadi", path, have)
}

// writeStorageFormat — baza fayli hozirgi dastur formatiga keltirilganini qayd etadi.
func writeStorageFormat(ctx context.Context, eng *sqlite.Engine) error {
	_, err := eng.DB().ExecContext(ctx, "INSERT INTO "+metaTable+" (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", metaStorageFormat, metadata.StorageFormat)
	return err
}

// updateBackup - bazaning yangilaşdan oldingi nusxasi (<baza>.before-update-<vaqt>.db), yöli qaytadi.
func updateBackup(ctx context.Context, path string) (string, error) {
	now := time.Now()
	base := strings.TrimSuffix(path, filepath.Ext(path))
	return sqlite.Backup(ctx, path, fmt.Sprintf("%s.before-update-%s.db", base, strings.ReplaceAll(now.Format("20060102-150405.000"), ".", "-")), now)
}

// layerFallback - qatlam bilan sxema yuklanmagan, reg = asos (B64): bazada qatlam qo'shgan jadval/ustunlar
// qolgan bo'lishi mumkin, shuning uchun tuzilma farqi rad etilmaydi (migratsiya baribir faqat qo'shadi) va
// bazadagi sxema versiyasi yangilanmaydi - qatlam tuzatilgach keyingi ishga tushish qayta tekshiradi.
//
// chartProblems - eski provodkaga zid balansdan taşqari belgilar: ular yozilmaydi, reg bazadagi belgilar bilan qoladi va dastur
// oçiladi (B66 dagi noyob indeks kabi), aks holda administrator Konfiguratorga kirib ularni tuzata olmasdi. Sxema versiyasi
// ham yozilmaydi: keyingi işga tuşiş belgilarni qayta sinaydi.
func checkSchemaVersion(ctx context.Context, eng *sqlite.Engine, reg *metadata.SchemaRegistry, path string, destructive, layerFallback bool, chartProblems *[]string, logf func(format string, args ...any), lang ...string) (err error) {
	// Şu oçişda saqlaş formati yangilangan, keyin esa moslaştiriş (tuzilma, indeks, hisoblar, maʼlumot migratsiyasi)
	// xato bergan bölsa - format ham bekor bölişi kerak: çaqiruvçi bazani format yangilanişidan oldingi zaxiradan
	// tiklaydi (formatRollbackError). Aks holda baza yangi formatda, eski sxema versiyasida qolardi: yangi dastur uni
	// moslaştira olmasdi, eski dastur esa "yangiroq format" deb oçmasdi (2026-12-20).
	var fmtBackup string
	defer func() {
		if err != nil && fmtBackup != "" {
			err = &formatRollbackError{backup: fmtBackup, err: err}
		}
	}()
	// Qatlam yuklanmagan (reg = asos) holatda buzuvçi migratsiya TAQIQLANADI (2026-12-19): asos sxemada mijoz qatlami
	// qöşgan maydonlar yöq, şuning uçun -allow-destructive ularning hammasini maʼlumoti bilan öçirib yuborardi.
	if destructive && layerFallback {
		logf("DIQQAT: -allow-destructive e'tiborga olinmadi: konfiguratsiya qatlami yuklanmagan, asos sxema bo'yicha ustun o'chirish mijoz qo'shgan maydonlarni yo'q qilardi. Avval qatlamni Konfiguratorda tuzating")
		destructive = false
	}
	var stored string
	err = eng.DB().QueryRowContext(ctx, "SELECT value FROM "+metaTable+" WHERE key = ?", metaSchemaVersion).Scan(&stored)
	if err != nil {
		return fmt.Errorf("%s — IRMOQ ilovasi ma'lumotlar fayli emas yoki shikastlangan (sxema versiyasi o'qilmadi): %w", path, err)
	}
	storedFmt, err := checkStorageFormat(ctx, eng, path)
	if err != nil {
		return err
	}
	// Eski reliz yangi bazani ochmaydi (B50a) - tuzilmaga tegishdan OLDIN tekshiriladi.
	if reg.App != nil && reg.App.Version != "" {
		if v, ok, err := eng.Setting(ctx, "app_version"); err == nil && ok && version.Compare(v, reg.App.Version) > 0 {
			return fmt.Errorf("%w: bazada %s, dasturda %s - dasturni %s yoki yangiroq relizga yangilang; baza o'zgartirilmadi", api.ErrAppDowngrade, v, reg.App.Version, v)
		}
	}
	// Tuzilma mosligi saqlaş formatini yangilaşdan OLDIN tekşiriladi (2026-12-19, tekşiruv H7): rad etilgan oçiş
	// bazani hech özgartirmasin - avval format yangilanib qolardi va eski dastur ham bazani oçmasdi. Tekşiruv
	// maʼlumotnoma va hujjat jadvallariga tegmaydi, format qadami esa (4 - hujjat sanasi) faqat ularni özgartiradi;
	// yangi format qadami registr jadvallarini özgartirsa, tekşiruv eski formatdagi körinişni ham tanişi kerak.
	if stored != reg.Version {
		newDims, err := appmigrate.Pending(ctx, eng, reg)
		if err != nil {
			return err
		}
		if diff, err := otherTablesMatch(ctx, eng.DB(), reg, newDims); err != nil {
			return fmt.Errorf("baza tuzilishi tekshirilmadi: %w", err)
		} else if diff != "" && !destructive && !layerFallback {
			return fmt.Errorf("%w: %s boshqa sxema versiyasi bilan yaratilgan (faylda %s, dasturda %s) va bu farq migratsiya qamrovidan tashqarida (%s; avtomatik qo'llanadi faqat yangi obyekt, yangi resurs yoki rekvizit va Ma'lumotnoma/Hujjat o'zgarishlari). Yo'llar: o'zgarishni konfiguratsiyadan qaytaring, registrga yangi o'lchov uchun ma'lumot migratsiyasi (app.yaml migrations, fill_null) yozing, yoki eski faylni zaxiralab dasturni yangi fayl bilan ishga tushiring (-db). Baza o'zgartirilmadi", ErrSchemaIncompatible, path, stored, reg.Version, diff)
		}
	}
	// Platforma yangilangan (B51a): v0.7.0 dan keyingi eski formatdagi baza yangi formatga keltiriladi.
	if have, err := strconv.Atoi(storedFmt); err == nil && have >= baselineStorageFormat {
		if cur, _ := strconv.Atoi(metadata.StorageFormat); have < cur {
			b, err := upgradeStorageFormat(ctx, eng, path, reg, have, cur, formatUpgrades, time.Now(), logf)
			if err != nil {
				return err
			}
			fmtBackup = b
		}
	}
	if stored == reg.Version {
		// 0.44: sxemadagi, lekin bazada yo'q oldindan belgilangan hisoblar (0.43 gacha Konfigurator qayta yuklashi
		// ularni yozmasdi). Mavjudlariga tegilmaydi; kodi dasturda qo'shilgan hisobda band bo'lsa - log.
		skipped, err := sqlite.SeedMissingChartAccounts(ctx, eng.DB(), reg)
		if err != nil {
			return fmt.Errorf("Hisoblar rejasi seed qilishda xato: %w", err)
		}
		if len(skipped) > 0 {
			logf("DIQQAT: oldindan belgilangan hisoblar yozilmadi (kodi dasturda qo'shilgan hisobda band yoki ota hisob yo'q): %s", strings.Join(skipped, ", "))
		}
		// 0.58 gaça ixtiyoriy qilingan maydon ustuni NOT NULL bölib qolardi, versiya esa yangilangan - moslaştiriş qayta
		// işlamaydi. Şunday ustun topilsa (faqat unda) avval zaxira olinadi.
		if !layerFallback {
			relaxed, err := eng.RelaxOptionalColumns(ctx, reg, func() error {
				b, err := updateBackup(ctx, path)
				if err == nil {
					logf("ustunlarni tuzatişdan oldin zaxira: %s", b)
				}
				return err
			})
			if err != nil {
				return fmt.Errorf("%s: ixtiyoriy maydon ustunlari tuzatilmadi, baza özgartirilmadi: %w", path, err)
			}
			for _, c := range relaxed {
				logf("  - %s", c)
			}
		}
		return writeStorageFormat(ctx, eng)
	}
	// Konfiguratsiya yangilanishi (B50c): tuzilma o'zgarishidan oldin avtomatik zaxira (1C "Обновление
	// конфигурации" oldidan nusxa kabi); xatoda tiklash uchun yo'li xabarda.
	// Bitta ötiş (eski versiya -> yangi) uçun bitta zaxira (tekşiruv M10, 2026-12-20): versiya yozilmay qolgan holatda
	// (qatlam yuklanmagan, maʼlumot migratsiyasi yiqilgan) avval har işga tuşişda yangi töliq nusxa olinardi. Birinçi
	// nusxa haqiqiy "yangilaşdan oldingi" holat - qayta işlatiladi; belgi muvaffaqiyatli yangilaşda öçiriladi, nusxa
	// esa belgidan OLDIN olingani uçun undan tiklangan baza belgisiz böladi (keyingi yangilaş yangi nusxa oladi).
	transition := stored + "|" + reg.Version + "|"
	var backup string
	var mark string
	if err := eng.DB().QueryRowContext(ctx, "SELECT value FROM "+metaTable+" WHERE key = ?", metaUpdateBackup).Scan(&mark); err == nil && strings.HasPrefix(mark, transition) {
		if p := strings.TrimPrefix(mark, transition); p != "" {
			if _, statErr := os.Stat(p); statErr == nil {
				backup = p
				logf("yangilashdan oldingi zaxira avval olingan: %s", backup)
			}
		}
	}
	if backup == "" {
		b, err := updateBackup(ctx, path)
		if err != nil {
			return fmt.Errorf("%s: yangilashdan oldin zaxira olinmadi, baza o'zgartirilmadi: %w", path, err)
		}
		backup = b
		logf("yangilashdan oldin zaxira: %s", backup)
		if _, err := eng.DB().ExecContext(ctx, "INSERT INTO "+metaTable+" (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", metaUpdateBackup, transition+backup); err != nil {
			return fmt.Errorf("%s: zaxira belgisi yozilmadi: %w", path, err)
		}
	}
	if layerFallback { // asos sxema qatlamdagi belgilarni bilmaydi: ularni olib taşlaş eski provodka tufayli rad etilardi
		marked := markedAccounts(reg)
		differ, err := eng.KeepChartMarks(ctx, reg)
		if err != nil {
			return err
		}
		// Asos sxemaning öz belgisi ham yozilmay qoldi (yangi reliz qöşgan): ogohlantiriş çiqadi. Yangilaş işlovçilari esa
		// buzuq qatlamda har doim kutadi (api.ApplyAppUpdate).
		if slices.ContainsFunc(marked, func(a *metadata.AccountDef) bool { return !a.OffBalance }) {
			*chartProblems = differ
		}
	}
	have := reg.Version + unfinished
	marker := func(ctx context.Context, tx *sql.Tx) error {
		return putMeta(ctx, tx, map[string]string{metaSchemaVersion: have, metaUpdateBackup: have + "|" + reg.Version + "|" + backup})
	}
	changes, err := sqlite.MigrateSchemaOpts(ctx, eng, reg, false, destructive, marker)
	var marks *storage.ChartMarksError
	if errors.As(err, &marks) {
		differ, kerr := eng.KeepChartMarks(ctx, reg)
		if kerr != nil {
			return kerr
		}
		*chartProblems = append([]string{marks.Error()}, differ...)
		logf("DIQQAT: %s. Dastur bazadagi belgilar bilan oçildi (%s)", marks, strings.Join(differ, "; "))
		changes, err = sqlite.MigrateSchemaOpts(ctx, eng, reg, false, destructive, marker)
	}
	if err != nil {
		return fmt.Errorf("%s sxema migratsiyasi (%s -> %s) muvaffaqiyatsiz, hech narsa saqlanmadi (zaxira: %s): %w", path, stored, reg.Version, backup, err)
	}
	if err := syncStructuralIndexes(ctx, eng, reg); err != nil {
		return fmt.Errorf("%s: indekslarni yangilashda xato (zaxira: %s): %w", path, backup, err)
	}
	// Hisoblar rejasi (B40) ham şu migratsiyada yoziladi: yangi reja (masalan Standart -> Boshqaruv nashri) va sxemada
	// qo'shilgan hisoblar - idempotent. Dasturda qo'shilgan hisobdan faqat guruhdan meros olingan belgi (off_balance) özgaradi.
	if !layerFallback {
		if err := appmigrate.Run(ctx, eng, reg, logf, lang...); err != nil {
			// Tuzilma o'zgarishlari (yangi ustunlar) saqlangan, ma'lumot migratsiyasi bekor qilingan; sxema versiyasi
			// "tugallanmagan" (marker) - keyingi ishga tushishda migratsiya qayta bajariladi.
			return fmt.Errorf("%s ma'lumot migratsiyasi muvaffaqiyatsiz va bekor qilindi; tuzilma o'zgarishlari qo'llangan, keyingi ishga tushishda migratsiya qayta bajariladi (zaxira: %s): %w", path, backup, err)
		}
	}
	if layerFallback || len(*chartProblems) > 0 {
		if layerFallback {
			logf("baza asos konfiguratsiyaga moslashtirildi (%d o'zgarish); qatlam tuzatilgaç yana moslaştiriladi", len(changes))
		}
		return writeStorageFormat(ctx, eng)
	}
	if _, err := eng.DB().ExecContext(ctx, "UPDATE "+metaTable+" SET value = ? WHERE key = ?", reg.Version, metaSchemaVersion); err != nil {
		return fmt.Errorf("sxema versiyasi yangilanmadi: %w", err)
	}
	if _, err := eng.DB().ExecContext(ctx, "DELETE FROM "+metaTable+" WHERE key = ?", metaUpdateBackup); err != nil {
		return fmt.Errorf("zaxira belgisi öçirilmadi: %w", err)
	}
	if err := writeStorageFormat(ctx, eng); err != nil {
		return fmt.Errorf("saqlash formati yangilanmadi: %w", err)
	}
	logf("baza sxemasi moslashtirildi (%s -> %s, %d o'zgarish):", stored, reg.Version, len(changes))
	for _, c := range changes {
		logf("  - %s", c.String())
	}
	return nil
}

// markedAccounts - sxemada balansdan taşqari deb belgilangan hisoblar.
func markedAccounts(reg *metadata.SchemaRegistry) []*metadata.AccountDef {
	var out []*metadata.AccountDef
	for _, c := range reg.ChartsOfAccounts {
		for _, a := range c.Accounts {
			if a.OffBalance {
				out = append(out, a)
			}
		}
	}
	return out
}

// otherTablesMatch — reg'ning Catalog/Document'dan TASHQARIDAGI (Register/
// InformationRegister/ChartOfAccounts/AccountingRegister) har bir jadval/
// indeksi haqiqiy bazadagi bilan BAYTMA-BAYT bir xilligini tekshiradi.
// Konfigurator "Play"dagi `otherDDLChanged`ning bir farqi bilan tengdoshi:
// u yerda ESKI reyestr xotirada bor (server jarayoni davomida), bu yerda
// yo'q (standalone bitta marta ishga tushadi) — shuning uchun ikki reyestrni
// solishtirish o'rniga to'g'ridan-to'g'ri sqlite_master (DB HAQIQATI) bilan
// solishtiramiz. Farq topilsa qisqa tavsif qaytadi (bo'sh — farq yo'q).
func otherTablesMatch(ctx context.Context, db *sql.DB, reg *metadata.SchemaRegistry, newDims bool) (string, error) {
	cp := *reg
	cp.Catalogs = nil
	cp.Documents = nil
	ddl, err := sqlite.GenerateDDL(&cp)
	if err != nil {
		return "", fmt.Errorf("DDL generatsiyasida xato: %w", err)
	}
	check := func(kind, stmt string) (string, error) {
		name := sqliteObjectName(stmt)
		if name == "" {
			return "", nil
		}
		var actual string
		err := db.QueryRowContext(ctx, "SELECT sql FROM sqlite_master WHERE type = ? AND name = ?", kind, name).Scan(&actual)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil // yangi obyekt: migratsiya jadvalni yaratadi (2026-10-02)
		}
		if err != nil {
			return "", err
		}
		if normalizeSQLStmt(actual) != normalizeSQLStmt(stmt) {
			// Jadval matni migratsiyadan keyin (ADD COLUMN, NOT NULL olinişi) boşqaça saqlanadi: tuzilma ustunma-ustun
			// soliştiriladi - tur, kalit, yangi ölçov, ruxsat etilgan qiymatlar (2026-12-19, tekşiruv H3).
			if kind == "table" {
				return tableShapeDiff(ctx, db, reg, name, actual, stmt, newDims)
			}
			// Tuzilma indeksi (registr o'lchovlari, recorder) ma'lumot saqlamaydi: farqi to'siq emas,
			// syncStructuralIndexes uni qayta quradi (2026-12-06; avval faqat P9 migratsiyasi bo'lsa o'tkazilardi).
			if kind == "index" {
				return "", nil
			}
			return name + " tuzilishi o'zgargan", nil
		}
		return "", nil
	}
	for _, stmt := range ddl.CreateTables {
		if diff, err := check("table", stmt); err != nil {
			return "", err
		} else if diff != "" {
			return diff, nil
		}
	}
	for _, stmt := range ddl.CreateIndexes {
		if diff, err := check("index", stmt); err != nil {
			return "", err
		} else if diff != "" {
			return diff, nil
		}
	}
	return "", nil
}

// normalizeSQLStmt — SQLite `sqlite_master.sql` operator matnini bizning
// generatorimiz chiqargan matn bilan solishtirish uchun tayyorlaydi: SQLite
// saqlashda YAKUNIY `;` ni OLIB TASHLAYDI (bu — sinab ANIQLANGAN fakt, taxmin
// emas — `sqlite_master.sql` har doim `;`siz qaytadi), shuning uchun ikkala
// tomonda ham kesib tashlanadi, aks holda bir xil jadval "o'zgargan" deb
// jimgina noto'g'ri topilar edi.
// syncStructuralIndexes - sxemadagi tuzilma indekslari (GenerateDDL) bazadagidan farq qilsa qayta quriladi
// (masalan registrga o'lchov qo'shilganda uning indeksi o'zgaradi). Har indeks o'z tranzaksiyasida:
// yangisi yaratilmasa eskisi ham o'chmaydi. E'lon qilingan indekslar (B66) bu yerda emas - SyncIndexes.
func syncStructuralIndexes(ctx context.Context, eng *sqlite.Engine, reg *metadata.SchemaRegistry) error {
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		return fmt.Errorf("DDL generatsiyasida xato: %w", err)
	}
	for _, stmt := range ddl.CreateIndexes {
		name := sqliteObjectName(stmt)
		if name == "" {
			continue
		}
		var actual string
		err := eng.DB().QueryRowContext(ctx, "SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?", name).Scan(&actual)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && normalizeSQLStmt(actual) == normalizeSQLStmt(stmt)) {
			continue
		}
		if err != nil {
			return err
		}
		tx, err := eng.DB().BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DROP INDEX IF EXISTS "%s"`, name)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("%s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func normalizeSQLStmt(stmt string) string {
	return strings.TrimSuffix(strings.TrimSpace(stmt), ";")
}

// sqliteObjectName — "CREATE TABLE name (" yoki "CREATE INDEX name ON ..."
// operatorining nomini chiqaradi.
func sqliteObjectName(stmt string) string {
	fields := strings.Fields(stmt)
	for i, f := range fields {
		if (strings.EqualFold(f, "TABLE") || strings.EqualFold(f, "INDEX")) && i+1 < len(fields) {
			return strings.TrimSuffix(fields[i+1], "(")
		}
	}
	return ""
}

func removeDBFiles(path string) {
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		_ = os.Remove(p)
	}
}

// Main — generatsiya qilingan main.go'ning yagona chaqiruvi: embedded —
// go:embed FS, dir — undagi sxema papkasi nomi. Qaytadi — jarayon chiqish
// kodi. Flag'lar: -addr (standart DefaultAddr), -db (standart: dastur
// yonida, dastur nomi bilan .db).
func Main(embedded fs.FS, dir string) int { return MainPacked(embedded, dir, false) }

// MainPacked — Main, `irmoq pack` qadog'i uchun: locked - qulflangan (pullik) nashr (B64: Konfiguratorda
// asos fayllari ochilmaydi).
func MainPacked(embedded fs.FS, dir string, locked bool) int {
	if ok, code := selfupdate.RunWatchdogIfRequested(); ok { // B74: yangilash nazoratchisi (eski nusxa)
		return code
	}
	schema, err := fs.Sub(embedded, dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: o'rnatilgan sxema ochilmadi: %v\n", err)
		return 1
	}
	// Windows xizmati (B68): `Savdo.exe service install|uninstall|start|stop|status ...` va xizmat boshqaruvchisi
	// ishga tushirgan `service-run` (oynasiz, jurnal faylga).
	if len(os.Args) > 1 && os.Args[1] == "service" {
		return winsvc.Command(os.Args[2:], nil, os.Stdout)
	}
	if code, ok := winsvc.ServiceMain(os.Args[1:], func(ctx context.Context, args []string) int {
		return mainArgs(ctx, schema, locked, args, true)
	}); ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return mainArgs(ctx, schema, locked, os.Args[1:], false)
}

// mainArgs — buyruq qatori argumentlari bilan ishga tushirish; headless - oynasiz (Windows xizmati).
func mainArgs(ctx context.Context, schema fs.FS, locked bool, argv []string, headless bool) int {
	ctx, stop := context.WithCancel(ctx) // GUI: oyna yopilganda server to'xtatiladi
	defer stop()
	flags := flag.NewFlagSet(filepath.Base(os.Args[0]), flag.ContinueOnError)
	addr := flags.String("addr", DefaultAddr, "HTTP API manzili (standart — faqat shu kompyuter)")
	db := flags.String("db", defaultDBPath(), "SQLite ma'lumotlar fayli (yo'q bo'lsa yaratiladi)")
	lang := flags.String("lang", os.Getenv("IRMOQ_LANG"), "Interfeys tili: ru (standart) | uz-Latn | uz-Cyrl | en | sxemadagi til paketi")
	trustedProxy := flags.String("trusted-proxy", os.Getenv("IRMOQ_TRUSTED_PROXY"), "Dastur oldidagi işonçli proksi yoki tunnel manzili, vergul bilan (masalan 127.0.0.1): kiriş çeklovi mijozning özi manzilini X-Forwarded-For dan oladi")
	transferTo := flags.String("transfer-to", "", "Barcha ma'lumotni BO'SH PostgreSQL bazasiga ko'chiradi (DSN, @fayl yoki env:NOM) va to'xtaydi; ilovani to'xtatib ishlating")
	showVersion := flags.Bool("version", false, "IRMOQ platforma versiyasini chiqarib, to'xtaydi")
	allowDestructive := flags.Bool("allow-destructive", false, "Sxemadan olib tashlangan ustunlarni ma'lumoti bilan O'CHIRADI (avval zaxira oling: -backup)")
	backupTo := flags.String("backup", "", "Zaxira nusxa: fayl yoki papka yo'li (papka bo'lsa nom vaqtdan hosil bo'ladi); bajarilgach to'xtaydi")
	backupKeep := flags.Int("backup-keep", 0, "-backup papkasida eng yangi N nusxani qoldirish (0 — hech narsa o'chirilmaydi)")
	layerExportTo := flags.String("layer-export", "", "Bazadagi konfiguratsiya o'zgarishlarini (qatlam) papkaga chiqaradi va to'xtaydi")
	layerImportFrom := flags.String("layer-import", "", "Konfiguratsiya o'zgarishlarini (qatlam) papkadan bazaga yuklaydi (avvalgisi almashadi) va to'xtaydi; ilovani to'xtatib ishlating")
	backupVerify := flags.String("backup-verify", "", "Zaxira nusxani vaqtinchalik joyga tiklab to'liq tekshiradi (butunlik, jadvallar, tashqi kalitlar, jamlanmalar) va to'xtaydi")
	updateFrom := flags.String("update", "", "Dasturni yangi faylga almashtiradi (yonida <fayl>.update.json - imzolangan tavsif) va to'xtaydi; ilovani to'xtatib ishlating")
	restoreFrom := flags.String("restore", "", "Zaxira fayldan bazani tiklaydi (joriy baza .before-restore-... nomiga suriladi) va to'xtaydi; ilovani to'xtatib ishlating")
	if err := flags.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Println("IRMOQ " + version.Version)
		return 0
	}
	addrFlagGiven := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "addr" {
			addrFlagGiven = true
		}
	})

	if *backupVerify != "" {
		reg, _ := metadata.LoadFS(schema, ".")
		rep, err := sqlite.VerifyRestore(ctx, *backupVerify, reg)
		fmt.Println(rep.File + ": " + rep.Summary())
		if err != nil {
			showErrorBox("IRMOQ - zaxira tekshiruvi", rep.Summary())
			pauseOnWindows()
			return 1
		}
		return 0
	}
	if *updateFrom != "" {
		if err := offlineUpdate(schema, *updateFrom); err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			showErrorBox("IRMOQ - yangilanmadi", err.Error())
			pauseOnWindows()
			return 1
		}
		return 0
	}
	trusted, err := api.ParseTrustedProxies(*trustedProxy)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 2
	}
	updateHost := func(reg *metadata.SchemaRegistry, actual string) *selfupdate.Host {
		exe, err := selfExe()
		if err != nil {
			return nil
		}
		h := &selfupdate.Host{Cur: appCurrent(exe, reg), Health: "http://" + loopbackAddr(actual) + "/healthz"}
		h.Args = append([]string{}, argv...)
		if !addrFlagGiven {
			h.Args = append(h.Args, "-addr", actual)
		}
		if reg.App != nil && reg.App.Update != nil {
			h.URL = reg.App.Update.URL
		}
		switch {
		case headless:
			h.Disabled = "Windows xizmati rejimida dastur o'zini yangilay olmaydi: xizmatni to'xtatib, -update bilan faylni almashtiring"
		case h.Cur.Product == "":
			h.Disabled = "konfiguratsiyada yangilash sozlanmagan (app.yaml: update: {product: ...})"
		}
		h.Exit = func() {
			stop()
			go func() {
				waitUpdateExit(h.Busy, 5*time.Second, updateExitMax)
				os.Exit(0) // oyna (GUI) ochiq qolmasin
			}()
		}
		return h
	}

	if *backupTo != "" || *restoreFrom != "" {
		if err := backupCommand(ctx, *db, *backupTo, *backupKeep, *restoreFrom); err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			pauseOnWindows()
			return 1
		}
		return 0
	}
	if *layerExportTo != "" || *layerImportFrom != "" {
		var n int
		var err error
		if *layerExportTo != "" {
			n, err = layerExport(ctx, *db, *layerExportTo)
		} else {
			n, err = layerImport(ctx, schema, *db, *layerImportFrom, locked)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			pauseOnWindows()
			return 1
		}
		fmt.Printf("konfiguratsiya qatlami: %d fayl\n", n)
		return 0
	}
	if *transferTo != "" {
		dsn, err := secfile.Arg(*transferTo)
		if err == nil {
			err = transferData(ctx, schema, *db, dsn)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			pauseOnWindows()
			return 1
		}
		return 0
	}
	if headless || !nativeWindowSupported() {
		if err := Run(ctx, schema, Options{Addr: *addr, DBPath: *db, Lang: *lang, TrustedProxies: trusted, AllowDestructive: *allowDestructive, LockedConfig: locked, Update: updateHost}); err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			pauseOnWindows()
			return 1
		}
		return 0
	}

	// `-tags webview` bilan yig'ilgan bo'lsa (2026-09-27, OneBase'dagi
	// onebase-gui.exe naqshi — qarang window_webview.go): server FONDA
	// ishga tushadi, tayyor bo'lgach native oyna ASOSIY goroutine'da
	// ochiladi (Win32 talabi) va OYNA YOPILGUNCHA bloklaydi; oyna yopilsa
	// — ctx bekor qilinadi, Run() o'zining odatdagi graceful shutdown
	// yo'lidan o'tadi (o'zgarishsiz, qarang Run()).
	//
	// HAQIQIY topilgan muammo (2026-09-27): `-H windowsgui`da konsol
	// UMUMAN yo'q — `net.Listen` "port band" xatosi (masalan eski nusxa
	// hali ishlab turgani uchun) STDERR'ga yozilardi, lekin buni HECH KIM
	// ko'rmasdi — foydalanuvchi "hech narsa chiqmadi" deb o'ylardi. Endi:
	// (a) xato `showErrorBox` orqali ham (MessageBox, konsolsiz ham
	// ko'rinadi) ko'rsatiladi, (b) agar `-addr` ANIQ berilmagan bo'lsa va
	// xato aynan "port band" bo'lsa — avtomatik DINAMIK portga (127.0.0.1:0)
	// o'tiladi (foydalanuvchi -addr bergan bo'lsa, bu hurmat qilinadi —
	// avtomatik almashtirilmaydi).
	// Brauzer rejimida faollikni kuzatiş (browseridle.go): Run server yaratilgaç uning IdleFor funksiyasini beradi.
	var idleFor func() time.Duration
	setIdle := func(f func() time.Duration) { idleFor = f }
	var uiOpened func() bool
	setUI := func(f func() bool) { uiOpened = f }
	// Bir nusxa (singleinst.go): shu baza bilan dastur allaqaçon işlayotgan bo'lsa - unga oyna oçiladi, yangi server yöq.
	release, first := acquireInstance(*db)
	if !first {
		other := waitOtherInstance(*db, 20*time.Second)
		if other == "" {
			showErrorBox("IRMOQ", "Dastur allaqaçon işga tuşirilgan, lekin javob bermayapti.\n\nBir oz kutib qayta urinib köring yoki Dispetçer zadaç orqali eski nusxani yoping.")
			return 1
		}
		if err := openNativeWindow("http://"+other, windowTitleDefault, *db); err != nil && !errors.Is(err, errAppWindowDetached) {
			openBrowser("http://" + other)
		}
		return 0
	}
	defer release()
	_ = os.Remove(instanceAddrFile(*db)) // avvalgi nusxa majburan yopilgan bo'lsa eski manzil qolgan
	readyAddr, runErrCh := runAndWaitReady(ctx, schema, Options{Addr: *addr, DBPath: *db, Lang: *lang, TrustedProxies: trusted, AllowDestructive: *allowDestructive, LockedConfig: locked, Update: updateHost, IdleProbe: setIdle, UIProbe: setUI})
	if readyAddr == "" {
		err := <-runErrCh
		if !addrFlagGiven && isAddrInUseErr(err) {
			readyAddr, runErrCh = runAndWaitReady(ctx, schema, Options{Addr: "127.0.0.1:0", DBPath: *db, Lang: *lang, TrustedProxies: trusted, AllowDestructive: *allowDestructive, LockedConfig: locked, Update: updateHost, IdleProbe: setIdle, UIProbe: setUI})
			if readyAddr == "" {
				err = <-runErrCh
			}
		}
		// Baza boshqa (mos kelmaydigan) sxema bilan yaratilgan (2026-12-01, Savdo sinovi):
		// konsolsiz foydalanuvchiga texnik xato o'rniga taklif — eski faylni zaxira nomiga
		// o'tkazib (o'chirmasdan), yangi bo'sh baza bilan boshlash.
		if readyAddr == "" && errors.Is(err, ErrSchemaIncompatible) &&
			askYesNo("IRMOQ — baza eski versiyada", "Ma'lumotlar fayli dasturning eski versiyasida yaratilgan va yangi versiyaga avtomatik moslashtirib bo'lmaydi:\n\n"+*db+
				"\n\nEski faylni zaxira nomiga o'tkazib (o'chirilmaydi), yangi bo'sh baza bilan boshlaymi?\n\n\"Yo'q\" — dastur yopiladi, fayl o'zgarmaydi.") {
			if backup, berr := backupDBFiles(*db); berr != nil {
				err = fmt.Errorf("eski faylni zaxiralab bo'lmadi: %w", berr)
			} else {
				fmt.Fprintf(os.Stderr, "eski baza zaxiralandi: %s\n", backup)
				readyAddr, runErrCh = runAndWaitReady(ctx, schema, Options{Addr: *addr, DBPath: *db, Lang: *lang, TrustedProxies: trusted, AllowDestructive: *allowDestructive, LockedConfig: locked, Update: updateHost, IdleProbe: setIdle, UIProbe: setUI})
				if readyAddr == "" {
					err = <-runErrCh
				}
			}
		}
		if readyAddr == "" {
			showErrorBox("IRMOQ — ishga tushmadi", err.Error())
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			pauseOnWindows()
			return 1
		}
	}
	defer writeInstanceAddr(*db, readyAddr)()
	if err := openNativeWindow("http://"+readyAddr, windowTitleDefault, *db); errors.Is(err, errAppWindowDetached) {
		// Edge/Chrome jarayoni darhol tugadi. Oyna mavjud brauzer jarayoniga topşirilgan bo'lişi mumkin - unda sahifa
		// tez orada so'raladi va faollik böyiça kutiladi. Sahifa so'ralmasa - oyna oçilmagan (2026-12-16: mijoz
		// kompyuterida eski Edge 92 bilan dastur köz ilg'amas fonda qolardi): WebView2 taklif qilinadi, bo'lmasa aniq xabar.
		if waitUIOpened(ctx, uiOpened, appWindowGrace) {
			waitBrowserIdle(ctx, idleFor, browserIdleExit)
		} else if ctx.Err() == nil {
			if ferr := openWebViewFallback("http://"+readyAddr, windowTitleDefault); ferr != nil {
				fmt.Fprintf(os.Stderr, "XATO: %v\n", ferr)
				showErrorBox("IRMOQ — oyna oçilmadi", appWindowFailedMessage())
			}
		}
	} else if err != nil {
		msg := fmt.Sprintf("%v\n\nBrauzerda qo'lda oching: http://%s/", err, readyAddr)
		fmt.Fprintf(os.Stderr, "OGOHLANTIRISH: %s\n", msg)
		// WebView2 yöq: foydalanuvçi örnatişdan voz keçgan yoki örnatiş xabari allaqaçon körsatilgan (internal/webview2) -
		// qayta xato oynasi çiqarilmaydi, dastur brauzerda oçiladi.
		if !errors.Is(err, errWebView2Missing) {
			showErrorBox("IRMOQ — brauzerda ochildi", msg)
		}
		openBrowser("http://" + readyAddr)
		waitBrowserIdle(ctx, idleFor, browserIdleExit)
	}
	stop()
	if err := <-runErrCh; err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		pauseOnWindows()
		return 1
	}
	return 0
}

// errWebView2Missing - native oyna oçilmadi, çunki WebView2 komponenti yöq (window_webview.go; 2026-12-12: umumiy
// faylda, Main uni barça yiğmalarda taniydi).
var errWebView2Missing = errors.New("Microsoft Edge WebView2 komponenti örnatilmagan — dastur brauzerda oçildi")

// errAppWindowDetached - Edge/Chrome ilova oynasi jarayoni darhol tugadi (oyna mavjud brauzer jarayoniga topşirilgan,
// appwindow_windows.go): oyna yopilganini kutib bo'lmaydi, çaqiruvçi faollik böyiça kutadi.
var errAppWindowDetached = errors.New("brauzer oynasi boşqa jarayonga topşirildi")

// runAndWaitReady — Run()ni fonda ishga tushiradi va ikkitadan BIRINI
// qaytaradi: server tayyor bo'lgan manzil (`addr != ""`, `runErr` hali
// hech narsa yubormagan — server ishlab turibdi) YOKI ishga tushishda
// darhol muvaffaqiyatsizlik (`addr == ""`, xato `runErr`da BUFERLANGAN,
// darhol o'qib olish mumkin). Faqat GUI (`nativeWindowSupported()`) yo'lida
// ishlatiladi — `Run()`ning o'zi va uning testlari o'zgarmadi.
func runAndWaitReady(ctx context.Context, schema fs.FS, opts Options) (addr string, runErr <-chan error) {
	ready := make(chan string, 1)
	errCh := make(chan error, 1)
	opts.Ready = func(a string) { ready <- a }
	go func() { errCh <- Run(ctx, schema, opts) }()
	select {
	case a := <-ready:
		return a, errCh
	case err := <-errCh:
		out := make(chan error, 1)
		out <- err
		return "", out
	}
}

// transferData — `-transfer-to`: SQLite faylidan PostgreSQL'ga ko'chirish (transfer paketi).
func transferData(ctx context.Context, schema fs.FS, dbPath, pgDSN string) error {
	reg, err := metadata.LoadFS(schema, ".")
	if err != nil {
		return fmt.Errorf("sxema yuklashda xato:\n%w", err)
	}
	// Konfiguratsiya qatlami (B64): qatlam qo'shgan jadvallar ham ko'chirilishi uchun sxema = asos + qatlam.
	if _, statErr := os.Stat(dbPath); statErr == nil {
		eng, err := sqlite.Open(dbPath)
		if err != nil {
			return err
		}
		layered, layerErr, err := effectiveSchema(ctx, eng, schema, reg)
		_ = eng.Close()
		if err != nil {
			return err
		}
		if layerErr != nil {
			return fmt.Errorf("konfiguratsiya qatlami bilan sxema yuklanmadi - avval Konfiguratorda tuzating: %w", layerErr)
		}
		reg = layered
	}
	return transfer.FromFile(ctx, reg, dbPath, pgDSN, log.Printf)
}

// backupCommand — `-backup` / `-restore` (storage/sqlite/backup.go).
func backupCommand(ctx context.Context, dbPath, backupTo string, keep int, restoreFrom string) error {
	if backupTo != "" && restoreFrom != "" {
		return fmt.Errorf("-backup va -restore birga berilmaydi")
	}
	if restoreFrom != "" {
		moved, err := sqlite.Restore(ctx, restoreFrom, dbPath, time.Now())
		if err != nil {
			return err
		}
		if moved != "" {
			log.Printf("eski baza saqlandi: %s", moved)
		}
		if err := restoreAuth(restoreFrom, dbPath); err != nil {
			return err
		}
		log.Printf("baza tiklandi: %s <- %s", dbPath, restoreFrom)
		return nil
	}
	path, removed, err := sqlite.BackupAndRotate(ctx, dbPath, backupTo, keep, time.Now())
	if err != nil {
		return err
	}
	log.Printf("zaxira nusxa tayyor: %s", path)
	if err := backupAuth(dbPath, path); err != nil {
		return err
	}
	for _, r := range removed {
		log.Printf("eski nusxa o'chirildi: %s", r)
		_ = os.Remove(authFilePath(r)) // nusxa bilan birga uning foydalanuvchilar fayli ham
	}
	return nil
}

// authFilePath — baza fayli yonidagi foydalanuvchilar fayli (qarang api.Server.AuthPath).
func authFilePath(dbPath string) string { return dbPath + ".auth.json" }

// backupAuth — zaxira nusxa bilan birga foydalanuvchilar/rollar faylini ham saqlaydi (bo'lsa): usiz
// boshqa kompyuterda tiklangan baza ochiq rejimda qolib, hamma kirib ketardi.
func backupAuth(dbPath, backupPath string) error {
	data, err := os.ReadFile(authFilePath(dbPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("foydalanuvchilar fayli o'qilmadi: %w", err)
	}
	return secfile.WriteLike(authFilePath(backupPath), authFilePath(dbPath), data)
}

// restoreAuth — zaxira yonida foydalanuvchilar fayli bo'lsa uni tiklaydi (joriysi .before-restore nomiga suriladi).
func restoreAuth(backupPath, dbPath string) error {
	data, err := os.ReadFile(authFilePath(backupPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("zaxiradagi foydalanuvchilar fayli o'qilmadi: %w", err)
	}
	dst := authFilePath(dbPath)
	model := dst
	if _, err := os.Stat(dst); err == nil {
		model = dst + ".before-restore-" + time.Now().Format("20060102-150405")
		if err := os.Rename(dst, model); err != nil {
			return err
		}
	}
	log.Printf("foydalanuvchilar fayli tiklandi: %s", dst)
	return secfile.WriteLike(dst, model, data)
}

// ErrSchemaIncompatible — baza fayli mos kelmaydigan (migratsiya qamrovidan tashqari) sxema
// versiyasida yaratilgan (2026-12-01).
var ErrSchemaIncompatible = errors.New("baza boshqa sxema versiyasida")

// backupDBFiles — SQLite fayli va uning -wal/-shm yo'ldoshlarini `<nom>.old-YYYYMMDD-HHMMSS.db`
// nomiga o'tkazadi (o'chirmaydi). Foydalanuvchilar fayli (`<db>.auth.json`) joyida qoladi —
// yangi baza ham shu foydalanuvchilar bilan ishlaydi. Qaytaradi: zaxira fayl yo'li.
func backupDBFiles(path string) (string, error) {
	ext := filepath.Ext(path)
	backup := strings.TrimSuffix(path, ext) + ".old-" + time.Now().Format("20060102-150405") + ext
	if err := os.Rename(path, backup); err != nil {
		return "", err
	}
	for _, suf := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + suf); err == nil {
			if err := os.Rename(path+suf, backup+suf); err != nil {
				return backup, err
			}
		}
	}
	return backup, nil
}

func defaultDBPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "irmoq.db"
	}
	return strings.TrimSuffix(exe, filepath.Ext(exe)) + ".db"
}

// pauseOnWindows — .exe ikki marta bosib ochilganda xato matni konsol
// yopilishidan oldin o'qilishi uchun (cmd/irmoqdemo'dagi kabi).
func pauseOnWindows() {
	if runtime.GOOS != "windows" {
		return
	}
	fmt.Fprint(os.Stderr, "Chiqish uchun Enter tugmasini bosing...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

// windowTitleDefault - dastur oynasining boşlang'iç sarlavhasi; sahifa yuklangaç UI sozlamadagi sarlavhani qöyadi
// (settings/shared/ui/branding.window_title, standarti ham şu).
const windowTitleDefault = "IrmoqDev"
