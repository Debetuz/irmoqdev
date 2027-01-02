package api

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/Debetuz/irmoqdev/autobackup"
	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"io"
	"io/fs"
	"net/http"
	"net/netip"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"

	"github.com/Debetuz/irmoqdev/version"
)

// Server — HTTP/JSON API uchun bog'liqliklar konteyneri. Bitta Server —
// bitta sxema (metadata.SchemaRegistry) + bitta StorageEngine ulanishiga
// mos (ko'p-tenant/ko'p-sxema hozircha qamrovdan tashqarida, qarang doc.go).
type Server struct {
	// lastSeen - oxirgi HTTP so'rov vaqti (UnixNano; idle.go).
	lastSeen atomic.Int64
	// inFlight - hozir bajarilayotgan HTTP sörovlar soni (yopiliş, shutdown.go).
	inFlight atomic.Int64
	// unused - sörov yuborilmagan ulanişlar (yopiliş, shutdown.go TrackConns).
	unused sync.Map
	// uiOpened - interfeys sahifasi (GET /) kamida bir marta so'ralgan (idle.go UIOpened).
	uiOpened atomic.Bool
	// gate - qayta ötkaziş va boşqa ötkazişlar bir vaqtda işlamasin (postgate.go).
	gate postGate
	// docs - almaşuv ötkazilgan hujjatni vaqtinça bekor qilganda şu hujjatga boşqa amal qilinmasin (docgate.go).
	docs docGate
	// imageGrants - javobda berilgan, lekin yozuvda turmagan rasmlar (image_grant.go).
	imageGrants imageGrants
	// opMu, opLast - oxirgi operativ vaqt (operativeMoment).
	opMu   sync.Mutex
	opLast time.Time
	// RepostPause - faqat test uçun: hujjatlar bekor qilingan, hali qayta ötkazilmagan payt.
	RepostPause func()
	// editPause - faqat test uçun: ötkazilgan hujjat tahririda (tranzaksiya içida) va almaşuvda eski harakatlar olingan,
	// yangisi hali yozilmagan payt.
	editPause func()
	// editWritten - faqat test uçun: yangi mazmun yozilgan, hujjat hali ötkazilmagan payt.
	editWritten func()
	// editTest - faqat test uçun (doc_edit.go).
	editTest editTuning
	// unsureEdits - COMMIT javobi yöqolgan tahrirlar: hujjat ID -> tahrirgaça versiyasi (editLanded).
	unsureEdits sync.Map
	// catalogs - til -> siqilgan tarjima katalogi (*asset, i18n.go).
	catalogs sync.Map
	// loginPause - faqat test uçun: parol tekşirilgan, sessiya hali berilmagan payt.
	loginPause func()
	Reg        *metadata.SchemaRegistry
	Store      storage.Engine

	debug debugRegistry // B53: veb-otladchik sessiyalari

	// AIClient (B33) - SI mijozini yaratuvchi; nil - llm.New (testlar soxta mijoz qo'yadi).
	AIClient aiClientFactory

	// OneCHTTP (2026-12-06) - 1C OData so'rovlari uchun http.Client; nil - onec ichki mijozi.
	OneCHTTP *http.Client
	// ExternalHTTP (K1, 2026-12-12) - post_external server so'rovlari uçun; nil - standart mijoz (testlar almaştiradi).
	ExternalHTTP *http.Client
	// OutboxHTTP (2026-12-07) - outbox yuboruvchisi uchun http.Client; nil - standart (testlar soxta server qo'yadi).
	OutboxHTTP *http.Client
	outboxInit sync.Once
	outbox     *outboxState
	// onecBulk - 1C hujjatlarini ommaviy sinxronlash bir vaqtda bittadan (takroriy hujjatlar bo'lmasin).
	onecBulk sync.Mutex
	// mappingBulk - mapping natijasini nishon leder'ga yoziş bir vaqtda bittadan (tekşiruv №10, 2026-12-20).
	mappingBulk sync.Mutex
	// biObjMu - bazadagi BI obyektlarini yoziş (BI-3, bi_objects.go): versiya tekşiruvi va naşr ketma-ket.
	biObjMu sync.Mutex
	// onecJobs - "Синхронизировать всё" fon ishlari (xotirada, oxirgi onecJobsKeep ta).
	onecJobs onecJobStore
	// approvalMu - kelishuv holatini o'qish-o'zgartirish-yozish ketma-ketligi (2026-12-07, approval.go).
	approvalMu sync.Mutex
	// externalMu - post_external holatini tekşiriş va "pending" yoziş ketma-ket (K1, external.go).
	externalMu sync.Mutex
	// exchangeMu / basePfx — almashuv rejalari (2026-12-07, exchange.go).
	// exchangeMu tarmoq sörovi paytida uşlanmaydi: narigi baza ham şu payt bizga xabar yuborayotgan bölişi mumkin (O84).
	// exchangeSyncMu - /sync va tugun sozlamalari navbati (lockExchangeConfig); xabar qabul qiliş va beriş uni kutmaydi.
	exchangeMu     sync.Mutex
	exchangeSyncMu sync.Mutex
	exchangeAuto   exAutoState // avtomatik sinxronlaş (exchange_auto.go)
	basePfx        basePrefixCache
	// bgJobs - fon ishlari (2026-12-07, bgjobs.go): fon ishlovlari, holati va bekor qilish.
	bgJobs bgJobStore
	// internal - server ichidan foydalanuvchi nomidan API chaqiruvi uchun marshrutlar (2026-12-08, internal_call.go).
	internalOnce sync.Once
	internal     http.Handler
	// TelegramAPI / TelegramHTTP (2026-12-08, telegram.go) - Bot API manzili va mijozi; bo'sh - standart (testlar soxta server qo'yadi).
	TelegramAPI  string
	TelegramHTTP *http.Client
	tgInit       sync.Once
	tgSt         *tgState
	// SecretFile - bazadagi sirlar şifrlanadigan kalit fayli (O148, internal/vault); böş - foydalanuvçi papkasidagisi.
	SecretFile string
	PhoneAI    string // ovozli SI manzili; böş - odatdagi (testlar soxta server beradi)
	phoneInit  sync.Once
	phoneSt    *phoneState // telefon roboti (phone.go)
	// aiActionMu - SI amallarini tasdiqlash ketma-ketligi (2026-12-08, ai_actions.go): bitta amal ikki marta bajarilmasin.
	aiActionMu sync.Mutex

	// Backups — avtomatik zaxira (2026-12-01, B1); nil — sozlanmagan.
	Backups *autobackup.Runner
	// Update - dasturni o'zidan yangilash (2026-12-07, B74; api/update.go); nil - bu rejimda yo'q.
	Update *selfupdate.Host
	// S3HTTP - zaxira S3 mijozi (B77; testlarda almashtiriladi); nil - standart.
	S3HTTP *http.Client

	// Reglament ishlari holati (B28, jobs.go): ishlayotganlar va xotiradagi zaxira sozlamalar.
	jobsOnce sync.Once
	jobsSt   *jobState

	// Jonli hodisalar shinasi (B72, live.go).
	live         liveHub
	authView     authView // liveaccess.go
	liveInitOnce sync.Once
	liveStopOnce sync.Once
	liveStopCh   chan struct{}

	// Now — joriy vaqt manbai (2026-09-16: operativ o'tkazishni aniqlash
	// uchun). nil bo'lsa time.Now; testlar sanani qat'iy belgilash uchun
	// almashtiradi.
	Now func() time.Time

	// SchemaDir — sxema papkasining DISK yo'li (2026-09-18, Konfigurator).
	// Bo'sh bo'lsa — Configurator endpoint'lari o'chirilgan: `standalone`
	// (go:embed, o'qish-uchun-FS) va sinovlarda (fstest.MapFS) bunday yo'l
	// UMUMAN yo'q. Faqat `cmd/irmoqapi -schema <papka>` haqiqiy disk
	// papkasi bilan ishlaganda o'rnatiladi — qarang configurator.go.
	SchemaDir string

	// LayerBase — bazadagi konfiguratsiya qatlami rejimi (B64): SchemaDir bo'sh, dastur ichidagi asos
	// konfiguratsiya (faqat o'qish) shu FS'da, Konfigurator o'zgarishlarni Store'ning
	// `irmoq_config_layer` jadvaliga yozadi (qarang schemafiles.go). LayerLocked — qulflangan (pullik)
	// nashr: asos fayllari qatlamga nusxalanmaydi. Qatlam bilan sxema ishga tushishda yuklanmagan
	// bo'lsa (dastur asos bilan ochilgan) xato SetLayerError bilan beriladi - administratorga ko'rinadi.
	LayerBase   fs.FS
	LayerLocked bool
	layerErr    atomic.Pointer[string]
	ixProblems  atomic.Pointer[[]string] // B66: yoqilmagan noyob indekslar
	markProb    atomic.Pointer[[]string] // bazaga yozilmagan balansdan taşqari belgilar
	layerMu     sync.Mutex
	schemaMu    sync.Mutex // sxema fayllarini öqib-yozadigan sörovlar navbati (schemaWrite)

	// OnSchemaMigrated - "▶" baza tuzilmasini özgartirganda öşa tranzaksiya içida (faqat SQLite): standalone bazaga "sxema töliq
	// qöllanmagan" belgisini yozadi, OnSchemaReloaded uni oxirida oladi. Ixtiyoriy.
	OnSchemaMigrated func(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry) error

	// OnSchemaReloaded — Konfigurator "▶" yangi reyestrni qabul qilgach chaqiriladi (standalone baza
	// faylidagi sxema versiyasini yangilaydi). Ixtiyoriy. ErrRestartNeeded - qadam tugadi, maʼlumot migratsiyasi esa keyingi
	// oçilişni kutadi.
	OnSchemaReloaded func(ctx context.Context, reg *metadata.SchemaRegistry) error

	// PackBase - universal irmoq.exe yo'li (B48d): berilgan bo'lsa Konfiguratorda "Dastur yig'ish" ishlaydi.
	// PackDir - natija papkasi (bo'sh - PackBase yonidagi dist).
	PackBase string
	PackDir  string

	// RunConfigTest - bitta konfiguratsiya testi (`tests/<name>.tengo`) vaqtinçalik bazada (2026-12-26): Konfiguratordagi
	// "Testlar" tugmasi. cmd/irmoq ornatadi (internal/conftest bu paketni import qiladi); nil - tugma yöq.
	RunConfigTest func(ctx context.Context, schemaDir, name string) (any, error)
	testMu        sync.Mutex // testlar ketma-ket

	// AuthPath — foydalanuvchilar/rollar fayli (auth.json). Bo'sh bo'lsa SchemaDir/auth.json; ikkalasi
	// ham bo'lmasa autentifikatsiya yo'q (ochiq rejim). standalone .exe uni baza fayli yoniga qo'yadi.
	AuthPath string

	// TrustedProxies - `-trusted-proxy`: şu manzillardan kelgan X-Forwarded-For ga işoniladi (clientIP).
	TrustedProxies []netip.Prefix
	// DefaultLang — interfeysning standart tili (`-lang` bayrog'i); bo'sh
	// bo'lsa ru (qarang i18n.go). PackFS — qo'shimcha til paketlari (`i18n/
	// <til>.json`) joylashgan FS (sxema papkasi); nil bo'lsa faqat yadro tillari.
	DefaultLang string
	PackFS      fs.FS

	// Backend va DBPath - "Dastur haqida" oynasi uchun (B44): saqlash turi ("sqlite" / "postgres")
	// va SQLite fayl yo'li (PostgreSQL DSN parol saqlashi mumkin - bunda yo'l umuman berilmaydi).
	// Bo'sh bo'lsa about'da tegishli maydon ko'rsatilmaydi.
	Backend string
	DBPath  string

	login loginLimiter // login urinishlari cheklovi (loginlimit.go)
	totp  totpUsed     // TOTP replay himoyasi (totp.go)
	oidc  oidcState    // OIDC oqimi holati (oidc.go)

	// OIDCHTTP — IdP bilan aloqa uchun HTTP mijoz (nil — 10 soniya timeout; testlarda almashtiriladi).
	OIDCHTTP *http.Client

	statsState storageStatsState // baza hajmi keshi (storage_stats.go)

	// regv — issiq qayta yuklangan reyestr (2026-09-24, Konfigurator "Play":
	// POST /api/v1/configurator/reload). Handler'lar reyestrni HAR DOIM reg()
	// orqali oladi — almashtirish boshqa goroutine'da bo'lgani uchun Reg
	// maydonini to'g'ridan-to'g'ri o'qish data race bo'lardi.
	regv atomic.Pointer[metadata.SchemaRegistry]
	// reloadFrom - "▶" bazani moslaştirgan, lekin qolgan qadamlari tugamagan bölsa oldingi reyestr (configurator_reload.go).
	reloadFrom atomic.Pointer[metadata.SchemaRegistry]
	// reloadUnknown - migratsiyaning Commit javobi yöqolgan: baza qaysi sxemada ekani nomaʼlum (keyingi migratsiyagaça).
	reloadUnknown atomic.Bool
	// updateDue - belgilarni yoki qatlam tuzatilişini kutgan yangilaş işlovçilari hali bajarilmagan: keyingi "▶" ham ularni
	// sinaydi.
	updateDue atomic.Bool
}

// reg — joriy sxema reyestri: issiq qayta yuklangani bo'lsa o'sha, aks holda
// NewServer'da berilgani.
func (s *Server) reg() *metadata.SchemaRegistry {
	if p := s.regv.Load(); p != nil {
		return p
	}
	return s.Reg
}

// NewServer — yangi Server yaratadi.
func NewServer(reg *metadata.SchemaRegistry, store storage.Engine) *Server {
	s := &Server{Reg: reg, Store: store}
	s.live.who, s.live.rowGuard = s.liveWho, s.liveRowGuard
	return s
}

// Routes — barcha endpoint'larni bitta http.Handler'ga bog'laydi. Go
// 1.22+dagi net/http'ning o'zi qo'llab-quvvatlaydigan "METOD /yo'l/{param}"
// pattern'lari ishlatiladi (qarang doc.go — tashqi router ATAYLAB yo'q).
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.handleUIIndex)
	mux.HandleFunc("GET /ui/{file}", s.handleUIAsset)
	mux.HandleFunc("GET /ui/monaco/{version}/{path...}", s.handleMonacoAsset)
	mux.HandleFunc("GET /ui/print-font/{name}", s.handlePrintFont)
	// Brauzer har sahifada so'raydi; ikonka yo'q — 204 (konsolda 404 xatosi chiqmasin).
	mux.HandleFunc("GET /healthz", s.handleHealthz)                        // B68
	mux.HandleFunc("POST /api/v1/images", s.withAuth(s.handleImageUpload)) // B69: rasm maydoni
	mux.HandleFunc("GET /api/v1/images/{id}", s.withAuth(s.handleImageGet))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	mux.HandleFunc("GET /api/v1", s.withAuth(s.handleIndex))
	mux.HandleFunc("GET /api/v1/schema", s.withAuth(s.handleSchema))
	mux.HandleFunc("GET /api/v1/metadata", s.withAuth(s.handleMetadata))
	mux.HandleFunc("GET /api/v1/missing-names", s.withAuth(s.handleMissingNames)) // 2026-12-06: nomi yo'q elementlar (faqat admin)
	mux.HandleFunc("GET /api/v1/storage", s.withAuth(s.handleStorage))
	mux.HandleFunc("POST /api/v1/query", s.withAuth(s.handleQuery))
	mux.HandleFunc("POST /api/v1/query/exec", s.withAuth(s.handleQueryExec)) // INSERT/UPDATE/DELETE (2026-12-07)
	mux.HandleFunc("POST /api/v1/documents/{name}/based-on", s.withAuth(s.handleDocumentBasedOn))
	mux.HandleFunc("GET /api/v1/documents/{name}/onec-choices", s.withAuth(s.handleDocumentOneCChoices))
	mux.HandleFunc("POST /api/v1/documents/{name}/onec-sync", s.withAuth(s.handleDocumentOneCSync)) // 2026-12-07, 5-bosqich
	mux.HandleFunc("POST /api/v1/documents/{name}/on-change", s.withAuth(s.handleDocumentOnChange))
	mux.HandleFunc("POST /api/v1/documents/{name}/on-open", s.withAuth(s.handleDocumentOnOpen))
	mux.HandleFunc("POST /api/v1/documents/{name}/compute", s.withAuth(s.handleDocumentCompute))
	mux.HandleFunc("POST /api/v1/documents/{name}/command", s.withAuth(s.handleDocumentCommand))
	mux.HandleFunc("GET /api/v1/documents/{name}/{id}/approval", s.withAuth(s.handleApprovalGet))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/approval/submit", s.withAuth(s.handleApprovalSubmit))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/approval/decide", s.withAuth(s.handleApprovalDecide))
	mux.HandleFunc("GET /api/v1/approvals", s.withAuth(s.handleApprovalsMine))
	mux.HandleFunc("GET /api/v1/documents/{name}/{id}/external", s.withAuth(s.handleExternalGet))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/external/prepare", s.withAuth(s.handleExternalPrepare))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/external/finish", s.withAuth(s.handleExternalFinish))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/external/reset", s.withAuth(s.handleExternalReset))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/external/result", s.withAuth(s.handleExternalResult))
	mux.HandleFunc("GET /api/v1/exchange", s.withAuth(s.handleExchangeList))
	mux.HandleFunc("PUT /api/v1/exchange/base-prefix", s.withAuth(s.handleExchangeBasePrefix))
	mux.HandleFunc("PUT /api/v1/exchange/{plan}/self", s.withAuth(s.handleExchangeSelf))
	mux.HandleFunc("PUT /api/v1/exchange/{plan}/nodes/{code}", s.withAuth(s.handleExchangeNodePut))
	mux.HandleFunc("DELETE /api/v1/exchange/{plan}/nodes/{code}", s.withAuth(s.handleExchangeNodeDelete))
	mux.HandleFunc("DELETE /api/v1/exchange/{plan}/met", s.withAuth(s.handleExchangeMetSeen))
	mux.HandleFunc("DELETE /api/v1/exchange/{plan}/met/{id}", s.withAuth(s.handleExchangeMetSeen))
	mux.HandleFunc("GET /api/v1/exchange/{plan}/nodes/{code}/export", s.withNodeKey(s.handleExchangeExport))
	mux.HandleFunc("POST /api/v1/exchange/{plan}/nodes/{code}/import", s.withNodeKey(s.handleExchangeImport))
	mux.HandleFunc("POST /api/v1/exchange/{plan}/nodes/{code}/sync", s.withAuth(s.handleExchangeSync))
	mux.HandleFunc("POST /api/v1/exchange/{plan}/invites", s.withAuth(s.handleExchangeInvite)) // kod bilan ulaş (exchange_link.go)
	mux.HandleFunc("DELETE /api/v1/exchange/{plan}/invites/{invite}", s.withAuth(s.handleExchangeInviteDelete))
	mux.HandleFunc("POST /api/v1/exchange/join", s.withAuth(s.handleExchangeJoin))
	mux.HandleFunc("POST /api/v1/exchange/{plan}/join", s.handleExchangeAccept) // kirişsiz: kodning özi ruxsat
	mux.HandleFunc("GET /api/v1/constants", s.withAuth(s.handleConstantsGet))
	mux.HandleFunc("GET /api/v1/settings/lock-date", s.withAuth(s.handleLockDateGet))
	mux.HandleFunc("GET /api/v1/settings/user/{scope}/{name}", s.withAuth(s.handleUserSettingGet))
	mux.HandleFunc("PUT /api/v1/settings/user/{scope}/{name}", s.withAuth(s.handleUserSettingPut))
	mux.HandleFunc("GET /api/v1/settings/shared/{scope}/{name}", s.withAuth(s.handleUserSettingGet))
	mux.HandleFunc("PUT /api/v1/settings/shared/{scope}/{name}", s.withAuth(s.handleUserSettingPut))
	mux.HandleFunc("GET /api/v1/backups", s.withAuth(s.handleBackupsGet))
	mux.HandleFunc("POST /api/v1/backups/verify", s.withAuth(s.handleBackupVerify)) // B77
	mux.HandleFunc("POST /api/v1/backups/upload", s.withAuth(s.handleBackupUpload))
	mux.HandleFunc("GET /api/v1/backups/s3", s.withAuth(s.handleBackupS3Get))
	mux.HandleFunc("PUT /api/v1/backups/s3", s.withAuth(s.handleBackupS3Put))
	mux.HandleFunc("DELETE /api/v1/backups/s3", s.withAuth(s.handleBackupS3Delete))
	mux.HandleFunc("POST /api/v1/backups/s3/test", s.withAuth(s.handleBackupS3Test))
	mux.HandleFunc("GET /api/v1/update", s.withAuth(s.handleUpdate("get"))) // B74: dasturni yangilash (faqat admin)
	mux.HandleFunc("GET /api/v1/help", s.withAuth(s.handleHelpList))        // B80: foydalanuvchi qo'llanmasi
	mux.HandleFunc("GET /api/v1/help/index", s.withAuth(s.handleHelpIndex))
	mux.HandleFunc("GET /api/v1/help/{group}/{name}", s.withAuth(s.handleHelpObject))
	mux.HandleFunc("POST /api/v1/update/check", s.withAuth(s.handleUpdate("check")))
	mux.HandleFunc("POST /api/v1/update/install", s.withAuth(s.handleUpdate("install")))
	mux.HandleFunc("POST /api/v1/update/upload", s.withAuth(s.handleUpdate("upload")))
	mux.HandleFunc("GET /api/v1/tokens", s.withAuth(s.handleTokensList))
	mux.HandleFunc("GET /metrics", s.withAuth(s.handleMetrics))
	mux.HandleFunc("GET /api/v1/openapi.json", s.withAuth(s.handleOpenAPI))
	mux.HandleFunc("POST /api/v1/tokens", s.withAuth(s.handleTokenCreate))
	mux.HandleFunc("DELETE /api/v1/tokens/{id}", s.withAuth(s.handleTokenDelete))
	mux.HandleFunc("POST /api/v1/backups", s.withAuth(s.handleBackupsPost))
	mux.HandleFunc("PUT /api/v1/settings/lock-date", s.withAuth(s.handleLockDatePut))
	mux.HandleFunc("PUT /api/v1/constants", s.withAuth(s.handleConstantsPut))
	mux.HandleFunc("GET /api/v1/query/schema", s.withAuth(s.handleQuerySchema))
	mux.HandleFunc("POST /api/v1/configurator/reload", s.schemaWrite(s.handleConfiguratorReload))
	mux.HandleFunc("POST /api/v1/configurator/pack", s.withAuth(s.handleConfiguratorPack))           // B48d
	mux.HandleFunc("GET /api/v1/configurator/langref", s.withAuth(s.handleLangRef))                  // B52: Tengo ma'lumotnomasi
	mux.HandleFunc("POST /api/v1/configurator/format", s.withAuth(s.handleFormatScript))             // O90: skriptni tekislaş
	mux.HandleFunc("POST /api/v1/configurator/query", s.withAuth(s.handleOpenQuery))                 // O91: sörovni konstruktorda oçiş
	mux.HandleFunc("POST /api/v1/configurator/ai", s.withAuth(s.handleConfiguratorAI))               // B56
	mux.HandleFunc("POST /api/v1/configurator/ai/apply", s.schemaWrite(s.handleConfiguratorAIApply)) // B56
	// B55 taşqi kontur (faqat admin - authz ro'yxatida yöq marşrut).
	mux.HandleFunc("GET /api/v1/ext-files", s.withAuth(s.handleExtFileList))
	mux.HandleFunc("POST /api/v1/ext-files", s.schemaWrite(s.handleExtFilePut))
	mux.HandleFunc("GET /api/v1/ext-files/{file}", s.withAuth(s.handleExtFileGet))
	mux.HandleFunc("DELETE /api/v1/ext-files/{file}", s.schemaWrite(s.handleExtFileDelete))
	mux.HandleFunc("POST /api/v1/ext-files/{file}/enabled", s.schemaWrite(s.handleExtFileEnable))
	mux.HandleFunc("GET /api/v1/configurator/layer", s.withAuth(s.handleLayerList)) // B64d: bazadagi qatlam va ziddiyatlar
	mux.HandleFunc("GET /api/v1/configurator/layer/diff", s.withAuth(s.handleLayerDiff))
	mux.HandleFunc("POST /api/v1/configurator/layer/resolve", s.schemaWrite(s.handleLayerResolve))
	mux.HandleFunc("GET /api/v1/configurator/layer/export", s.withAuth(s.handleLayerExport)) // B64e
	mux.HandleFunc("POST /api/v1/configurator/layer/import", s.schemaWrite(s.handleLayerImport))
	mux.HandleFunc("GET /api/v1/configurator/versions", s.withAuth(s.handleVersionsList)) // B54: versiyalar tarixi
	mux.HandleFunc("POST /api/v1/configurator/versions", s.schemaWrite(s.handleVersionsCreate))
	mux.HandleFunc("GET /api/v1/configurator/versions/{id}/diff", s.withAuth(s.handleVersionsDiff))
	mux.HandleFunc("POST /api/v1/configurator/versions/{id}/rollback", s.schemaWrite(s.handleVersionsRollback))
	mux.HandleFunc("GET /api/v1/onec/sources", s.withAuth(s.handleOneCSources)) // 1C ulanishi (2026-12-06), admin
	mux.HandleFunc("PUT /api/v1/onec/sources/{name}", s.withAuth(s.handleOneCSourcePut))
	mux.HandleFunc("POST /api/v1/onec/sources/{name}/check", s.withAuth(s.handleOneCCheck))
	// Outbox (2026-12-07): tashqi tizimlarga xabar navbati - faqat administrator (authz: ro'yxatda yo'q marshrut).
	mux.HandleFunc("GET /api/v1/telegram/bots", s.withAuth(s.handleTGBots)) // 2026-12-08: Telegram botlari (telegram_api.go)
	mux.HandleFunc("PUT /api/v1/telegram/bots/{name}", s.withAuth(s.handleTGBotPut))
	mux.HandleFunc("POST /api/v1/telegram/bots/{name}/test", s.withAuth(s.handleTGBotTest))
	mux.HandleFunc("GET /api/v1/telegram/links", s.withAuth(s.handleTGLinks))
	mux.HandleFunc("DELETE /api/v1/telegram/links/{bot}/{chat}", s.withAuth(s.handleTGLinkDelete))
	mux.HandleFunc("POST /api/v1/telegram/link-code", s.withAuth(s.handleTGLinkCode))
	mux.HandleFunc("GET /api/v1/telegram/me", s.withAuth(s.handleTGMe))
	mux.HandleFunc("POST /api/v1/telegram/me/link-code", s.withAuth(s.handleTGMeLinkCode))
	mux.HandleFunc("GET /api/v1/phone/lines", s.withAuth(s.handlePhoneLines)) // O148: telefon roboti (phone_api.go)
	mux.HandleFunc("PUT /api/v1/phone/lines/{name}", s.withAuth(s.handlePhoneLinePut))
	mux.HandleFunc("POST /api/v1/phone/lines/{name}/test", s.withAuth(s.handlePhoneTest))
	mux.HandleFunc("GET /api/v1/phone/lines/{name}/talk", s.withAuth(s.handlePhoneTalk))
	mux.HandleFunc("GET /api/v1/phone/calls", s.withAuth(s.handlePhoneCalls))
	mux.HandleFunc("GET /api/v1/phone/calls/{id}", s.withAuth(s.handlePhoneCall))
	mux.HandleFunc("GET /api/v1/bi/datasets", s.withAuth(s.handleBIDatasets)) // 0.30 BI-0 (bi.go)
	mux.HandleFunc("GET /api/v1/bi/datasets/{name}", s.withAuth(s.handleBIDataset))
	mux.HandleFunc("POST /api/v1/bi/datasets/{name}/query", s.withAuth(s.handleBIQuery))
	mux.HandleFunc("POST /api/v1/bi/datasets/{name}/refresh", s.withAuth(s.handleBIRefresh))
	mux.HandleFunc("GET /api/v1/bi/datasets/{name}/values", s.withAuth(s.handleBIValues)) // BI-3 slayser qiymatlari
	mux.HandleFunc("GET /api/v1/bi/catalog", s.withAuth(s.handleBICatalog))               // BI-3 (bi_objects.go)
	mux.HandleFunc("GET /api/v1/bi/objects/{kind}/{name}", s.withAuth(s.handleBIObjectGet))
	mux.HandleFunc("PUT /api/v1/bi/objects/{kind}/{name}", s.withAuth(s.handleBIObjectPut))
	mux.HandleFunc("DELETE /api/v1/bi/objects/{kind}/{name}", s.withAuth(s.handleBIObjectDelete))
	mux.HandleFunc("POST /api/v1/bi/objects/{kind}/{name}/publish", s.schemaWrite(s.handleBIObjectPublish))
	mux.HandleFunc("GET /api/v1/bi/dashboards/{name}", s.withAuth(s.handleBIDashboard))
	mux.HandleFunc("GET /api/v1/bi/charts", s.withAuth(s.handleBICharts)) // 0.30 BI-2 (bi_charts.go)
	mux.HandleFunc("POST /api/v1/bi/charts/preview", s.withAuth(s.handleBIChartPreview))
	mux.HandleFunc("GET /api/v1/bi/charts/{name}", s.withAuth(s.handleBIChart))
	mux.HandleFunc("GET /api/v1/bi/charts/{name}/data", s.withAuth(s.handleBIChartData))
	mux.HandleFunc("GET /api/v1/dashboards/{name}/widgets/{i}", s.withAuth(s.handleDashboardWidget)) // 0.30: KPI va trend (dashboard_kpi.go)
	mux.HandleFunc("GET /api/v1/telegram/broadcasts", s.withAuth(s.handleTGBroadcasts))              // 0.30: ommaviy yuboriş (telegram_broadcast.go)
	mux.HandleFunc("POST /api/v1/telegram/broadcasts", s.withAuth(s.handleTGBroadcastCreate))
	mux.HandleFunc("GET /api/v1/telegram/broadcasts/{id}", s.withAuth(s.handleTGBroadcastGet))
	mux.HandleFunc("POST /api/v1/telegram/broadcasts/{id}/{action}", s.withAuth(s.handleTGBroadcastAction))
	mux.HandleFunc("GET /api/v1/mailboxes", s.withAuth(s.handleMailboxes)) // 2026-12-18: kiruvchi pochta (admin)
	mux.HandleFunc("PUT /api/v1/mailboxes/{name}", s.withAuth(s.handleMailboxPut))
	mux.HandleFunc("POST /api/v1/mailboxes/{name}/check", s.withAuth(s.handleMailboxCheck))
	mux.HandleFunc("GET /api/v1/http-endpoints", s.withAuth(s.handleHTTPEndpoints)) // 2026-12-08: nomli tashqi manzillar (admin)
	mux.HandleFunc("PUT /api/v1/http-endpoints/{name}", s.withAuth(s.handleHTTPEndpointPut))
	mux.HandleFunc("GET /api/v1/outbox/endpoints", s.withAuth(s.handleOutboxEndpoints))
	mux.HandleFunc("PUT /api/v1/outbox/endpoints/{name}", s.withAuth(s.handleOutboxEndpointPut))
	mux.HandleFunc("GET /api/v1/outbox", s.withAuth(s.handleOutboxList))
	mux.HandleFunc("POST /api/v1/outbox/deliver", s.withAuth(s.handleOutboxDeliver))
	mux.HandleFunc("GET /api/v1/outbox/{id}", s.withAuth(s.handleOutboxGet))
	mux.HandleFunc("POST /api/v1/outbox/{id}/{action}", s.withAuth(s.handleOutboxAction))
	mux.HandleFunc("GET /api/v1/onec/sources/{name}/sync-plan", s.withAuth(s.handleOneCSyncPlan)) // 2026-12-07: hammasini sinxronlash
	mux.HandleFunc("POST /api/v1/onec/sources/{name}/sync-all", s.withAuth(s.handleOneCSyncAll))
	mux.HandleFunc("GET /api/v1/onec/sync-all/{job}", s.withAuth(s.handleOneCSyncAllStatus))
	mux.HandleFunc("GET /api/v1/ai/settings", s.withAuth(s.handleAISettingsGet)) // B33: SI yordamchi
	mux.HandleFunc("PUT /api/v1/ai/settings", s.withAuth(s.handleAISettingsPut))
	mux.HandleFunc("POST /api/v1/ai/settings/test", s.withAuth(s.handleAISettingsTest))
	mux.HandleFunc("POST /api/v1/ai/chat", s.withAuth(s.handleAIChat))
	mux.HandleFunc("GET /api/v1/ai/actions/{id}", s.withAuth(s.handleAIActionGet)) // 2026-12-08: tasdiqlanadigan SI amallari
	mux.HandleFunc("POST /api/v1/ai/actions/{id}/{action}", s.withAuth(s.handleAIAction))
	mux.HandleFunc("POST /api/v1/configurator/debug", s.withAuth(s.handleDebugStart)) // B53: veb-otladchik
	mux.HandleFunc("GET /api/v1/configurator/debug/source", s.withAuth(s.handleDebugSource))
	mux.HandleFunc("GET /api/v1/configurator/debug/input", s.withAuth(s.handleDebugInput))
	mux.HandleFunc("GET /api/v1/configurator/debug/{sid}", s.withAuth(s.handleDebugState))
	mux.HandleFunc("GET /api/v1/configurator/debug/{sid}/vars", s.withAuth(s.handleDebugVars))
	mux.HandleFunc("POST /api/v1/configurator/debug/{sid}/command", s.withAuth(s.handleDebugCommand))
	mux.HandleFunc("POST /api/v1/configurator/debug/{sid}/eval", s.withAuth(s.handleDebugEval))
	// Interfeys tillari (2026-09-19) — autentifikatsiyasiz: parol so'rovi ham tarjima qilinadi.
	mux.HandleFunc("GET /api/v1/i18n", s.handleI18nIndex)
	mux.HandleFunc("GET /api/v1/i18n/{file}", s.handleI18nCatalog)
	mux.HandleFunc("GET /api/v1/app/{kind}", s.handleAppImage) // logo/icon (B44), ochiq

	// Auth (ochiq)
	mux.HandleFunc("POST /api/v1/auth/setup", s.handleSetupAuth)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", s.withAuth(s.handleMe))
	mux.HandleFunc("GET /api/v1/support/info", s.withAuth(s.handleSupportInfo)) // B47, har bir kirgan foydalanuvchi
	for _, base := range []string{"documents", "catalogs"} {                    // bosma şakllar (printKind)
		base = "GET /api/v1/" + base + "/{name}/{id}/"
		mux.HandleFunc(base+"print/{form}", s.withAuth(s.handlePrintXLSX))   // B30: Excel blank
		mux.HandleFunc(base+"print-values", s.withAuth(s.handlePrintValues)) // 2026-12-07
		mux.HandleFunc(base+"print-sheet", s.withAuth(s.handlePrintSheet))   // maket (2026-12-07, B76)
		mux.HandleFunc(base+"print.pdf", s.withAuth(s.handlePrintPDF))
		mux.HandleFunc(base+"print.html", s.withAuth(s.handlePrintHTML)) // muallif HTML shabloni (2026-12-07, 4b)
	}
	mux.HandleFunc("GET /api/v1/documents/{name}/{id}/form-html/{block}", s.withAuth(s.handleDocumentFormHTML))
	mux.HandleFunc("GET /api/v1/catalogs/{name}/{id}/form-html/{block}", s.withAuth(s.handleCatalogFormHTML))
	// Ilova fayllar (B29): obyekt yo'lida - ruxsat va RLS obyektnikidek.
	for _, kind := range []string{"catalogs", "documents", "tasks"} {
		base := "/api/v1/" + kind + "/{name}/{id}/attachments"
		mux.HandleFunc("GET "+base, s.withAuth(s.handleAttachmentList))
		mux.HandleFunc("POST "+base, s.withAuth(s.handleAttachmentUpload))
		mux.HandleFunc("GET "+base+"/{aid}", s.withAuth(s.handleAttachmentGet))
		mux.HandleFunc("DELETE "+base+"/{aid}", s.withAuth(s.handleAttachmentDelete))
	}
	mux.HandleFunc("GET /api/v1/jobs", s.withAuth(s.handleJobsList)) // B28, faqat admin
	mux.HandleFunc("GET /api/v1/jobs/{name}", s.withAuth(s.handleJobGet))
	mux.HandleFunc("POST /api/v1/jobs/{name}/run", s.withAuth(s.handleJobRun))
	mux.HandleFunc("PUT /api/v1/jobs/{name}", s.withAuth(s.handleJobUpdate))
	mux.HandleFunc("POST /api/v1/auth/password", s.withAuth(s.handleChangePassword))
	mux.HandleFunc("GET /api/v1/auth/oidc/status", s.handleOIDCStatus)
	mux.HandleFunc("GET /api/v1/auth/oidc/login", s.handleOIDCLogin)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.handleOIDCCallback)
	mux.HandleFunc("POST /api/v1/auth/oidc/session", s.handleOIDCSession)
	mux.HandleFunc("POST /api/v1/auth/totp/setup", s.withAuth(s.handleTOTPSetup))
	mux.HandleFunc("POST /api/v1/auth/totp/enable", s.withAuth(s.handleTOTPEnable))
	mux.HandleFunc("POST /api/v1/auth/totp/disable", s.withAuth(s.handleTOTPDisable))

	// Foydalanuvchilar va rollar (2026-10-01, RBAC) — faqat admin (authz.go), users.go.
	mux.HandleFunc("GET /api/v1/users", s.withAuth(s.handleUserList))
	mux.HandleFunc("POST /api/v1/users", s.withAuth(s.handleUserCreate))
	mux.HandleFunc("PUT /api/v1/users/{name}", s.withAuth(s.handleUserUpdate))
	mux.HandleFunc("DELETE /api/v1/users/{name}", s.withAuth(s.handleUserDelete))
	mux.HandleFunc("GET /api/v1/roles", s.withAuth(s.handleRoleList))

	mux.HandleFunc("GET /api/v1/chart-mappings/{name}", s.withAuth(s.handleMappingGet))
	mux.HandleFunc("GET /api/v1/chart-mappings/{name}/translate", s.withAuth(s.handleMappingTranslate))
	mux.HandleFunc("POST /api/v1/chart-mappings/{name}/materialize", s.withAuth(s.handleMappingMaterialize))
	mux.HandleFunc("GET /api/v1/calc-registers/{name}", s.withAuth(s.handleCalcRegisterFind))
	mux.HandleFunc("GET /api/v1/calc-registers/{name}/effective", s.withAuth(s.handleCalcRegisterEffective))
	mux.HandleFunc("GET /api/v1/calc-registers/{name}/base", s.withAuth(s.handleCalcRegisterBase))
	mux.HandleFunc("POST /api/v1/calc-registers/{name}/recalculate", s.withAuth(s.handleCalcRegisterRecalculate))
	mux.HandleFunc("POST /api/v1/calc-registers/{name}/evaluate", s.withAuth(s.handleCalcRegisterEvaluate))
	mux.HandleFunc("POST /api/v1/processors/{name}/run", s.withAuth(s.handleProcessorRun))
	mux.HandleFunc("GET /api/v1/background", s.withAuth(s.handleBgJobsList))
	mux.HandleFunc("GET /api/v1/background/{id}", s.withAuth(s.handleBgJobGet))
	mux.HandleFunc("POST /api/v1/background/{id}/cancel", s.withAuth(s.handleBgJobCancel))
	mux.HandleFunc("GET /api/v1/background/{id}/file", s.withAuth(s.handleBgJobFile))      // B75: tayyor eksport fayli
	mux.HandleFunc("POST /api/v1/reports/{name}/export", s.withAuth(s.handleReportExport)) // B75: fonda Excel eksport
	mux.HandleFunc("GET /api/v1/repost", s.withAuth(s.handleRepostStatus))
	mux.HandleFunc("GET /api/v1/history/{kind}/{name}/{id}", s.withAuth(s.handleHistory))
	mux.HandleFunc("GET /api/v1/history/{kind}/{name}/{id}/versions", s.withAuth(s.handleVersions))
	mux.HandleFunc("GET /api/v1/history/{kind}/{name}/{id}/versions/{n}", s.withAuth(s.handleVersion))
	// Savat va belgilanganlarni o'chirish (B39) - faqat admin (authz ro'yxatida yo'q marshrut).
	mux.HandleFunc("GET /api/v1/trash", s.withAuth(s.handleTrashList))
	mux.HandleFunc("POST /api/v1/trash/delete", s.withAuth(s.handleTrashDelete))
	mux.HandleFunc("GET /api/v1/trash/images", s.withAuth(s.handleUnusedImages)) // O167: heç bir yozuvda turmagan rasmlar
	mux.HandleFunc("POST /api/v1/trash/images/delete", s.withAuth(s.handleUnusedImagesDelete))
	mux.HandleFunc("POST /api/v1/import/parse", s.withAuth(s.handleImportParse))
	mux.HandleFunc("POST /api/v1/import/bank-statement", s.withAuth(s.handleBankStatementImport))
	mux.HandleFunc("POST /api/v1/catalogs/{name}/import", s.withAuth(s.handleCatalogImport))
	mux.HandleFunc("POST /api/v1/catalogs/{name}/onec-sync", s.withAuth(s.handleCatalogOneCSync)) // 2026-12-07, 1C bilan sinxronlash
	mux.HandleFunc("POST /api/v1/documents/{name}/import-rows", s.withAuth(s.handleDocumentImportRows))
	mux.HandleFunc("POST /api/v1/info-registers/{name}/import", s.withAuth(s.handleInfoRegisterImport))
	mux.HandleFunc("POST /api/v1/repost", s.withAuth(s.handleRepost))
	mux.HandleFunc("POST /api/v1/bulk-post", s.withAuth(s.handleBulkPost)) // 0.59: qoralamalarni davr va tur böyiça
	mux.HandleFunc("POST /api/v1/repost/clear", s.withAuth(s.handleRepostClear))
	mux.HandleFunc("/hs/{service}/{rest...}", s.withAuth(s.handleHTTPService))
	mux.HandleFunc("/hs/{service}", s.withAuth(s.handleHTTPService))
	mux.HandleFunc("POST /api/v1/tasks/{name}", s.withAuth(s.livePub("task", "create", s.handleTaskCreate)))
	mux.HandleFunc("GET /api/v1/tasks/{name}", s.withAuth(s.handleTaskList))
	mux.HandleFunc("GET /api/v1/tasks/{name}/{id}", s.withAuth(s.handleTaskGet))
	mux.HandleFunc("PUT /api/v1/tasks/{name}/{id}", s.withAuth(s.livePub("task", "update", s.handleTaskUpdate)))
	mux.HandleFunc("POST /api/v1/tasks/{name}/{id}/complete", s.withAuth(s.livePub("task", "complete", s.handleTaskComplete)))
	mux.HandleFunc("POST /api/v1/tasks/{name}/{id}/deletion-mark", s.withAuth(s.livePub("task", "mark", s.handleTaskDeletionMark)))
	mux.HandleFunc("POST /api/v1/catalogs/{name}", s.withAuth(s.logged("catalog", "create", s.handleCatalogCreate)))
	mux.HandleFunc("GET /api/v1/catalogs/{name}", s.withAuth(s.handleCatalogList))
	mux.HandleFunc("GET /api/v1/catalogs/{name}/count", s.withAuth(s.handleCatalogCount))
	mux.HandleFunc("GET /api/v1/catalogs/{name}/{id}", s.withAuth(s.handleCatalogGet))
	mux.HandleFunc("PUT /api/v1/catalogs/{name}/{id}", s.withAuth(s.logged("catalog", "update", s.handleCatalogUpdate)))
	mux.HandleFunc("POST /api/v1/catalogs/{name}/{id}/deletion-mark", s.withAuth(s.logged("catalog", "mark", s.handleCatalogDeletionMark)))

	mux.HandleFunc("GET /api/v1/registers/{name}", s.withAuth(s.handleRegisterFind))
	mux.HandleFunc("POST /api/v1/registers/{name}/balances", s.withAuth(s.handleRegisterBalances))
	mux.HandleFunc("GET /api/v1/registers/{name}/balances", s.withAuth(s.handleRegisterBalancesList))
	mux.HandleFunc("GET /api/v1/registers/{name}/turnover", s.withAuth(s.handleRegisterTurnover))
	mux.HandleFunc("GET /api/v1/registers/{name}/period-turnover", s.withAuth(s.handleRegisterPeriodTurnover))

	mux.HandleFunc("POST /api/v1/documents/{name}", s.withAuth(s.logged("document", "create", s.handleDocumentCreate)))
	mux.HandleFunc("GET /api/v1/documents/{name}", s.withAuth(s.handleDocumentList))
	mux.HandleFunc("GET /api/v1/documents/{name}/counts", s.withAuth(s.handleDocumentCounts))
	mux.HandleFunc("GET /api/v1/documents/{name}/stages", s.withAuth(s.handleDocumentStages))
	mux.HandleFunc("GET /api/v1/events", s.withAuth(s.handleEvents))
	mux.HandleFunc("GET /api/v1/documents/{name}/{id}", s.withAuth(s.handleDocumentGet))
	mux.HandleFunc("GET /api/v1/documents/{name}/{id}/structure", s.withAuth(s.handleDocumentStructure)) // 2026-12-25: hujjatlar bog'lanişi
	mux.HandleFunc("PUT /api/v1/documents/{name}/{id}", s.withAuth(s.logged("document", "update", s.handleDocumentUpdate)))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/post", s.withAuth(s.logged("document", "post", s.handleDocumentPost)))
	mux.HandleFunc("GET /api/v1/documents/{name}/{id}/unpost-log", s.withAuth(s.handleUnpostLog)) // B60: faqat admin
	mux.HandleFunc("GET /api/v1/unpost-log", s.withAuth(s.handleUnpostLog))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/unpost", s.withAuth(s.logged("document", "unpost", s.handleDocumentUnpost)))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/repost", s.withAuth(s.logged("document", "post", s.handleDocumentRepost))) // 0.56: o'tkazilgan hujjatni tahrirlab qayta o'tkazish
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/deletion-mark", s.withAuth(s.logged("document", "mark", s.handleDocumentDeletionMark)))
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/editing", s.withAuth(s.handleDocumentEditing)) // 0.59: "hozir falonçi tahrirlamoqda"
	mux.HandleFunc("POST /api/v1/documents/{name}/{id}/state", s.withAuth(s.logged("document", "state", s.handleDocumentState)))

	mux.HandleFunc("GET /api/v1/charts/{name}", s.withAuth(s.handleChartList))
	mux.HandleFunc("GET /api/v1/charts/{name}/{account}", s.withAuth(s.handleChartAccountGet))
	mux.HandleFunc("POST /api/v1/charts/{name}", s.withAuth(s.handleChartAccountCreate))
	mux.HandleFunc("PUT /api/v1/charts/{name}/{account}", s.withAuth(s.handleChartAccountUpdate))

	mux.HandleFunc("GET /api/v1/reports/{name}", s.withAuth(s.handleReportRun))
	mux.HandleFunc("GET /api/v1/ledgers/{name}", s.withAuth(s.handleLedgerFind))
	mux.HandleFunc("POST /api/v1/ledgers/{name}/balances", s.withAuth(s.handleLedgerBalances))
	mux.HandleFunc("POST /api/v1/ledgers/{name}/turnover", s.withAuth(s.handleLedgerTurnover))

	mux.HandleFunc("GET /api/v1/info-registers/{name}/audit", s.withAuth(s.handleInfoRegisterAudit))
	mux.HandleFunc("GET /api/v1/info-registers/{name}", s.withAuth(s.handleInfoRegisterFind))
	mux.HandleFunc("POST /api/v1/info-registers/{name}", s.withAuth(s.livePub("info", "write", s.handleInfoRegisterWrite)))
	mux.HandleFunc("POST /api/v1/info-registers/{name}/slice-last", s.withAuth(s.handleInfoRegisterSliceLast))

	// Konfigurator (2026-09-18) - qarang configurator.go. Sahifaning o'zi
	// SchemaDir'siz ham ochiladi (foydali xato xabari ko'rsatish uchun);
	// API chaqiruvlari SchemaDir bo'sh bo'lsa 501 qaytaradi.
	mux.HandleFunc("GET /configurator", s.handleConfiguratorIndex)
	mux.HandleFunc("GET /api/v1/configurator/tree", s.withAuth(s.handleConfiguratorTree))
	mux.HandleFunc("POST /api/v1/configurator/catalogs", s.schemaWrite(s.handleConfiguratorNewCatalog))
	mux.HandleFunc("POST /api/v1/configurator/documents", s.schemaWrite(s.handleConfiguratorNewDocument))
	mux.HandleFunc("POST /api/v1/configurator/objects", s.schemaWrite(s.handleConfiguratorNewObject))
	mux.HandleFunc("GET /api/v1/configurator/file", s.withAuth(s.handleConfiguratorFileGet))
	mux.HandleFunc("PUT /api/v1/configurator/file", s.schemaWrite(s.handleConfiguratorFilePut))
	mux.HandleFunc("POST /api/v1/configurator/check", s.withAuth(s.handleConfiguratorCheck)) // 2026-12-26: xatolar qatori bilan
	mux.HandleFunc("GET /api/v1/configurator/tests", s.withAuth(s.handleConfiguratorTests))
	mux.HandleFunc("POST /api/v1/configurator/tests/{name}/run", s.withAuth(s.handleConfiguratorTestRun))
	// Forma dizayneri (2026-09-18) - qarang configurator_form.go. Struktura-
	// langan JSON, xom YAML matn emas (front-endda YAML parser yo'q).
	// Hisobot konstruktori (2026-09-18) - qarang configurator_report.go.
	mux.HandleFunc("GET /api/v1/configurator/help", s.withAuth(s.handleConfiguratorHelpGet)) // B80
	mux.HandleFunc("PUT /api/v1/configurator/help", s.schemaWrite(s.handleConfiguratorHelpPut))
	mux.HandleFunc("GET /api/v1/configurator/roles/{name}", s.withAuth(s.handleConfiguratorRoleGet))
	mux.HandleFunc("PUT /api/v1/configurator/roles/{name}", s.schemaWrite(s.handleConfiguratorRolePut))
	mux.HandleFunc("GET /api/v1/configurator/fields/{kind}/{name}", s.withAuth(s.handleConfiguratorFieldsGet))
	mux.HandleFunc("PUT /api/v1/configurator/fields/{kind}/{name}", s.schemaWrite(s.handleConfiguratorFieldsPut))
	// Obyekt ustida amallar va qidiruv (2026-12-26, configurator_refs.go)
	mux.HandleFunc("GET /api/v1/configurator/files", s.withAuth(s.handleConfiguratorFiles))
	mux.HandleFunc("GET /api/v1/configurator/search", s.withAuth(s.handleConfiguratorSearch))
	mux.HandleFunc("GET /api/v1/configurator/relations", s.withAuth(s.handleConfiguratorRelations))
	mux.HandleFunc("GET /api/v1/configurator/objects/{kind}/{name}/usages", s.withAuth(s.handleObjectUsages))
	mux.HandleFunc("POST /api/v1/configurator/objects/{kind}/{name}/copy", s.schemaWrite(s.handleObjectCopy))
	mux.HandleFunc("POST /api/v1/configurator/objects/{kind}/{name}/rename", s.schemaWrite(s.handleObjectRename))
	mux.HandleFunc("DELETE /api/v1/configurator/objects/{kind}/{name}", s.schemaWrite(s.handleObjectDelete))
	mux.HandleFunc("GET /api/v1/configurator/object/{kind}/{name}", s.withAuth(s.handleConfiguratorObjectGet))
	mux.HandleFunc("PUT /api/v1/configurator/object/{kind}/{name}", s.schemaWrite(s.handleConfiguratorObjectPut))
	mux.HandleFunc("GET /api/v1/configurator/scripts/{kind}/{name}", s.withAuth(s.handleConfiguratorScriptsGet))
	mux.HandleFunc("PUT /api/v1/configurator/scripts/{kind}/{name}", s.schemaWrite(s.handleConfiguratorScriptsPut))
	mux.HandleFunc("POST /api/v1/configurator/assets", s.schemaWrite(s.handleConfiguratorAsset))
	mux.HandleFunc("GET /api/v1/configurator/assets", s.withAuth(s.handleConfiguratorAssetFile))
	mux.HandleFunc("POST /api/v1/configurator/print-layout/{kind}/{name}", s.withAuth(s.handlePrintLayoutDraft))
	mux.HandleFunc("POST /api/v1/configurator/print-preview/{kind}/{name}/{id}", s.withAuth(s.handlePrintPreview))
	mux.HandleFunc("POST /api/v1/configurator/journals/{name}/preview", s.withAuth(s.handleConfiguratorJournalPreview))
	mux.HandleFunc("POST /api/v1/configurator/reports/{name}/preview", s.withAuth(s.handleReportPreview))
	mux.HandleFunc("GET /api/v1/configurator/app-ui", s.withAuth(s.handleConfiguratorAppUIGet)) // 2026-12-07: menyu uslubi va boshqalar
	mux.HandleFunc("PUT /api/v1/configurator/app-ui", s.schemaWrite(s.handleConfiguratorAppUIPut))
	mux.HandleFunc("GET /api/v1/configurator/reports/{name}", s.withAuth(s.handleConfiguratorReportGet))
	mux.HandleFunc("PUT /api/v1/configurator/reports/{name}", s.schemaWrite(s.handleConfiguratorReportPut))
	mux.HandleFunc("DELETE /api/v1/configurator/reports/{name}", s.schemaWrite(s.handleConfiguratorReportDelete))
	mux.HandleFunc("GET /api/v1/configurator/catalogs/{name}/form", s.withAuth(func(w http.ResponseWriter, r *http.Request) {
		s.handleConfiguratorFormGet(w, r, "catalog")
	}))
	mux.HandleFunc("GET /api/v1/configurator/documents/{name}/form", s.withAuth(func(w http.ResponseWriter, r *http.Request) {
		s.handleConfiguratorFormGet(w, r, "document")
	}))
	mux.HandleFunc("PUT /api/v1/configurator/catalogs/{name}/form", s.schemaWrite(func(w http.ResponseWriter, r *http.Request) {
		s.handleConfiguratorForm(w, r, "catalogs")
	}))
	mux.HandleFunc("DELETE /api/v1/configurator/catalogs/{name}/form", s.schemaWrite(func(w http.ResponseWriter, r *http.Request) {
		s.handleConfiguratorForm(w, r, "catalogs")
	}))
	mux.HandleFunc("PUT /api/v1/configurator/documents/{name}/form", s.schemaWrite(func(w http.ResponseWriter, r *http.Request) {
		s.handleConfiguratorForm(w, r, "documents")
	}))
	mux.HandleFunc("DELETE /api/v1/configurator/documents/{name}/form", s.schemaWrite(func(w http.ResponseWriter, r *http.Request) {
		s.handleConfiguratorForm(w, r, "documents")
	}))

	return s.touchMiddleware(drainMiddleware(recoverMiddleware(logMiddleware(s.lanGuard(sameOriginMiddleware(s.basePrefixMiddleware(bodyLimitMiddleware(urlTextMiddleware(mux)))))))))
}

// indexEndpoints — GET /api/v1 javobidagi yo'nalishlar ro'yxati (Routes bilan
// bir xil tartibda).
var indexEndpoints = []string{
	"GET  /  (veb-interfeys)",
	"GET  /api/v1/schema",
	"GET  /api/v1/metadata",
	"GET  /api/v1/missing-names",
	"GET  /api/v1/support/info?incident=E-XXXXXX  (xato haqida hisobot uchun muhit va xato tafsiloti)",
	"GET|POST /api/v1/{catalogs|documents|tasks}/{name}/{id}/attachments | GET|DELETE .../attachments/{aid}  (ilova fayllar, 20 MB gacha)",
	"GET  /api/v1/jobs | GET /api/v1/jobs/{name} | POST /api/v1/jobs/{name}/run | PUT /api/v1/jobs/{name} {enabled}  (reglament ishlari, admin)",
	"GET  /api/v1/storage  (baza hajmi va serverga o'tish ogohlantirishi)",
	"POST /api/v1/query  {query, params, max_rows} — so'rov tili (faqat o'qish; docs/query_language.md)",
	"GET  /api/v1/chart-mappings/{name}",
	"GET  /api/v1/chart-mappings/{name}/translate?ledger=..&from=..&to=..&aggregate=true",
	"POST /api/v1/chart-mappings/{name}/materialize   (tarjimani nishon leder'ga yozadi; faqat admin)",
	"GET  /api/v1/calc-registers/{name}?<maydon>=..&limit=N&offset=M",
	"GET  /api/v1/calc-registers/{name}/effective?from=..&to=..&registered_before=..&<rekvizit>=..",
	"GET  /api/v1/calc-registers/{name}/base?from=..&to=..&by=a,b&calculation_types=T1,T2&resources=r",
	"POST /api/v1/calc-registers/{name}/evaluate",
	"POST /api/v1/calc-registers/{name}/recalculate   {registration_period?, from?, to?}  (Перерасчет: prorate turlar uchun tuzatish yozuvlari; registration_period yopilgan bölsa 409 period_locked; faqat admin)",
	"POST /api/v1/processors/{name}/run  (background: true -> 202 {job})",
	"GET  /api/v1/background, GET /api/v1/background/{id}, POST /api/v1/background/{id}/cancel, GET /api/v1/background/{id}/file",
	"POST /api/v1/reports/{name}/export  (fonda Excel -> 202 {job})",
	"GET  /api/v1/documents/{name}/{id}/approval, POST .../approval/submit, POST .../approval/decide {decision, comment, version}; GET /api/v1/approvals",
	"GET  /api/v1/documents/{name}/{id}/external; POST .../external/prepare, .../external/finish {status, body | error}, .../external/reset, .../external/result {maydon: qiymat} (faqat admin)",
	"GET  /api/v1/exchange; PUT /api/v1/exchange/base-prefix; PUT /api/v1/exchange/{plan}/self; PUT|DELETE /api/v1/exchange/{plan}/nodes/{code}; DELETE /api/v1/exchange/{plan}/met[/{id}]; GET .../export[?full=true]; POST .../import; POST .../sync  (almashuv rejalari, admin)",
	"GET  /api/v1/repost  (ketma-ketlik buzilgan sana, navbat, running va oxirgi natija)",
	"GET  /api/v1/history/{catalog|document}/{name}/{id}  (obyekt tarixi: kim, qachon, nima)",
	"GET  /api/v1/history/{catalog|document}/{name}/{id}/versions[/{n}]  (history: true - to'liq versiyalar va farqlar)",
	"POST /api/v1/import/parse  (xlsx/CSV fayl -> {rows: matn jadvali, formatted: CSV})",
	"POST /api/v1/catalogs/{name}/import  {rows, key?, dry_run?, group?, decimal?}  (\"50,000\" ikki xil öqilsa 400 ambiguous_number - decimal bilan takrorlang)",
	"POST /api/v1/catalogs/{name}/onec-sync  {dry_run?}",
	"POST /api/v1/documents/{name}/onec-sync  {onec, object, from, to, defaults?, dry_run?, post?}",
	"POST /api/v1/onec/sources/{name}/sync-all  {from, to, defaults?, post?, dry_run?} -> {job}; GET /api/v1/onec/sync-all/{job}",
	"POST /api/v1/documents/{name}/import-rows  {section, rows, partial?, group?, decimal?}",
	"POST /api/v1/bulk-post  {from?, to?, documents, dry_run?} -> 202 {job} (qoralamalarni ötkaziş; faqat admin)",
	"POST /api/v1/repost  {from?, to?, all?, continue?} — hujjatlarni qayta o'tkazish (FIFO tannarx; faqat admin); POST /api/v1/repost/clear {reason}",
	"*    /hs/{servis}/{yo'l}   (HTTP servislar: kind: http_service, Tengo ishlovchi)",
	"POST /api/v1/tasks/{name}",
	"GET  /api/v1/tasks/{name}?<maydon>=<qiymat>&completed=true&include_deleted=true&limit=N&offset=M",
	"GET  /api/v1/tasks/{name}/{id}",
	"PUT  /api/v1/tasks/{name}/{id}",
	"POST /api/v1/tasks/{name}/{id}/complete",
	"POST /api/v1/tasks/{name}/{id}/deletion-mark",
	"POST /api/v1/catalogs/{name}",
	"GET  /api/v1/catalogs/{name}?<maydon>=<qiymat>&include_deleted=true&limit=N&offset=M",
	"GET  /api/v1/catalogs/{name}/count?<ro'yxat filtrlari>",
	"GET  /api/v1/catalogs/{name}/{id}",
	"PUT  /api/v1/catalogs/{name}/{id}",
	"POST /api/v1/catalogs/{name}/{id}/deletion-mark",
	"GET  /api/v1/{documents|catalogs}/{name}/{id}/{print.pdf|print.html|print-sheet|print-values|print/<şakl>.xlsx}?form=&lang=  (bosma şakllar)",
	"GET  /api/v1/registers/{name}?limit=N&offset=M",
	"POST /api/v1/registers/{name}/balances",
	"GET  /api/v1/registers/{name}/balances?limit=N&offset=M&as_of=..&hide_zero=true&<o'lchov>=<qiymat>",
	"GET  /api/v1/registers/{name}/turnover?from=..&to=..&hide_zero=true&limit=N&offset=M&<o'lchov>=<qiymat>",
	"GET  /api/v1/registers/{name}/period-turnover?period=day|week|month|quarter|year|recorder&by=<o'lchov,..>&from=..&to=..",
	"POST /api/v1/documents/{name}",
	"GET  /api/v1/documents/{name}?<sarlavha maydoni>=<qiymat>&posted=true&include_deleted=true&limit=N&offset=M",
	"GET  /api/v1/documents/{name}/counts?<ro'yxat filtrlari>",
	"GET  /api/v1/documents/{name}/stages",
	"GET  /api/v1/events (SSE: change, notify, editing)",
	"GET  /api/v1/documents/{name}/{id}",
	"PUT  /api/v1/documents/{name}/{id}",
	"POST /api/v1/documents/{name}/{id}/post",
	"POST /api/v1/documents/{name}/{id}/unpost",
	"POST /api/v1/documents/{name}/{id}/repost",
	"POST /api/v1/documents/{name}/{id}/deletion-mark",
	"POST /api/v1/documents/{name}/{id}/state",
	"POST /api/v1/documents/{name}/{id}/editing  {state: open|edit|leave} -> {editors}",
	"GET  /api/v1/charts/{name}",
	"GET  /api/v1/charts/{name}/{account}",
	"POST /api/v1/charts/{name}",
	"PUT  /api/v1/charts/{name}/{account}",
	"GET  /api/v1/ledgers/{name}?limit=N&offset=M",
	"POST /api/v1/ledgers/{name}/balances",
	"POST /api/v1/ledgers/{name}/turnover",
	"GET  /api/v1/info-registers/{name}?limit=N&offset=M",
	"GET  /api/v1/info-registers/{name}/audit?limit=N&offset=M   (audit_trail: true bo'lsa; faqat admin)",
	"POST /api/v1/info-registers/{name}",
	"POST /api/v1/info-registers/{name}/slice-last",
	"GET  /api/v1/reports/{name}?<maydon>=<qiymat>  (hisobotni bajarish)",
	"GET  /configurator  (sxema muharriri — faqat -schema disk papkasi bilan)",
}

// GET /api/v1 (2026-09-14) — API yo'nalishlari ro'yxati. Bazaviy manzil (/)
// endi veb-interfeysni beradi (ui.go).
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":      "IRMOQ HTTP/JSON API",
		"version":   version.Version,
		"note":      "Veb-interfeys: / . Sxemadagi obyektlar: /api/v1/schema, maydonlari bilan: /api/v1/metadata",
		"endpoints": indexEndpoints,
	})
}

// recoverMiddleware — bitta so'rovdagi panic butun serverni yiqitmasligi
// uchun: ushlab, 500 + JSON xato sifatida qaytaradi.
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				writeErrorStack(w, fmt.Errorf("%w (panic): %v", errInternal, rec), string(debug.Stack()))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

const (
	drainLimit = 8 << 20
	drainWait  = 5 * time.Second
)

// drainMiddleware - yöl öqimagan tanani öqib taşlaydi. Mijoz `Connection: close` yuborsa net/http tanani öqimay ulanişni
// yopadi, operatsion tizim esa öqilmagan maʼlumotli ulanişni uzadi (RST) va javob mijozga yetmay qolişi mumkin. Oddiy
// (keep-alive) ulanişda buni net/http özi hal qiladi. `Expect: 100-continue` da öqiş mijozdan tanani söragan bölardi.
func drainMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := r.Body // yöl r.Body ni çegaralangani bilan almaştirişi mumkin
		next.ServeHTTP(w, r)
		if !r.Close || body == nil || body == http.NoBody || r.Header.Get("Expect") != "" {
			return
		}
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(drainWait))
		_, _ = io.CopyN(io.Discard, body, drainLimit)
	})
}

// logMiddleware — observability.go (2026-12-01, B7: slog + metrikalar).
