// Package api — IRMOQ'ning Bosqich E: HTTP/JSON API qatlami.
//
// AGENTS.md'da oldindan e'lon qilingan niyat: "bitta toza HTTP/JSON API,
// sayt/Telegram bot esa shu API ustidagi yupqa klientlar" — bu paket aynan
// shu API'ning o'zi. FAQAT mavjud, allaqachon qurilgan va musaffo qatlamlar
// (metadata, storage.Engine — storage/postgres yoki 2026-09-14'dan
// storage/sqlite, businesslogic, posting, document) ustiga yupqa HTTP qobiq
// quradi — bu yerda YANGI biznes qoida yo'q, faqat
// JSON<->Go tarjimasi va routing.
//
// # Nega faqat Go standart kutubxonasi (net/http), tashqi router YO'Q
//
// Bu sessiyada (2026-09-06'da Bosqich C paytida SINAB TASDIQLANGAN, qarang
// storage/sqlite/README.md) YANGI Go modulini (masalan go-chi/chi) tarmoq
// orqali yuklab bo'lmaydi (proxy.golang.org — "Host not in allowlist").
// Demak router tanlovi — na afzallik, na kelishuv masalasi, balki QATTIQ
// texnik cheklov: `net/http`ning o'zi (Go 1.22+dagi `"METOD /yo'l/{param}"`
// pattern + `r.PathValue`) yetarli va hech qanday yangi bog'liqlik
// qo'shmaydi — AGENTS.md rule 2 ("Pure Go, no CGo")ning ruhiga ham mos:
// minimal, tashqi qaramlikdan xoli.
//
// # Qamrov
//
// Qaysi `kind:` ning qanday endpoint'i bor - README.md, «Qamrov» jadvali (TestReadme_KindTable uni yuklagiç va
// server.go bilan soliştiradi). Registr va provodka faqat öqiladi: harakatni Document.Post yozadi.
//
// # Document.Post — Period/Prefetch NEGA so'rov tanasida talab qilinadi
//
// `posting.Input`ning o'z hujjatida (posting/post.go) ATAYLAB yozilgan:
// "Period va DocumentID... Document.HeaderFields'dan avtomatik... TOPILMAYDI"
// — chunki metadata darajasida "qaysi header maydon sanani bildiradi" degan
// alohida construct hali yo'q. Demak HTTP qatlami ham buni O'ZI chiqarib
// ololmaydi — POST .../post so'rovining tanasida `period` va `prefetch`
// ANIQ berilishi SHART (qarang documents.go, PostRequest). Bu — mavjud,
// muzlatilgan `posting.Input` shartnomasini SODIQ aks ettirish, yangi
// dizayn qarori EMAS.
//
// # Pagination (2026-09-14) — offset asosida, cursor EMAS
//
// Ro'yxat endpoint'lari (GET /catalogs/{name}, /registers/{name},
// /ledgers/{name}) `limit` bilan birga `offset` query-parametrini qabul
// qiladi (storage.Query.Offset). Javob shakli O'ZGARMADI — hamon oddiy JSON
// massiv (mavjud mijozlar buzilmaydi); oxirgi sahifa belgisi — qaytgan
// elementlar soni `limit`dan kam bo'lishi (oxiridan keyingi offset — 200 +
// bo'sh massiv, 404 emas).
//
// Barqaror sahifalar uchun har bir ro'yxat TO'LIQ (unikal) tartibga ega:
// catalog — "id" (UUIDv7 — yaratilish tartibi), registr/ledger — "period",
// so'ng "id" (bitta hujjatning barcha harakatlari bir xil period'ga ega,
// tie-breaker'siz sahifa chegarasi beqaror bo'lardi). Bu tartib catalog
// ro'yxatiga ILGARI umuman yo'q edi (PostgreSQL ixtiyoriy tartib qaytarardi).
//
// Nega offset, cursor (keyset) emas — foydalanuvchi "tinimsiz davom et"
// rejimida bo'lgani uchun AskUserQuestion o'rniga eng kichik, qaytariladigan
// variant tanlandi: (1) storage kontraktiga faqat bitta `Offset int` maydoni
// qo'shiladi — keyset esa `storage.Condition`ning hozirgi FAQAT-AND
// modelida ifodalab bo'lmaydigan kompozit `(period, id) > ($1, $2)`
// taqqoslashini talab qilardi (yangi kontrakt konstruktsiyasi); (2) SQLite
// backend'iga ham to'g'ridan-to'g'ri ko'chadi; (3) maqsadli foydalanish
// ("yakka buxgalter, o'z kompyuterida") uchun katta OFFSET narxi amaliy
// muammo emas. Offset'ning ma'lum kamchiligi — sahifalar orasida yangi qator
// qo'shilsa (masalan yangi hujjat o'tkazilsa) elementlar siljishi mumkin.
// Cursor keyinroq alohida `cursor` parametri sifatida, mavjud `offset`ni
// buzmasdan qo'shilishi mumkin.
//
// # Autentifikatsiya
//
// Foydalanuvçilar va rollar auth.json da (Server.AuthPath; standart - sxema papkasida, standalone dasturda baza
// yonida). Fayl yöq bölsa API ochiq va interfeys birinçi administratorni yaratişni taklif qiladi; fayl bor, lekin
// öqilmasa API yopiq qoladi. Kiriş - POST /auth/login, keyin `Authorization: Bearer <token>`; taşqi dasturlar uçun
// doimiy API kalitlari (/tokens), OIDC va TOTP ham bor. Yangi marşrut authz.go röyxatiga yozilmasa, u faqat
// administratorga ochiq.
//
// # Veb-interfeys (2026-09-14)
//
// ui.go: go:embed qilingan api/ui/ (index.html, app.js, style.css) — GET /
// va GET /ui/{file}; endpoint ro'yxati — GET /api/v1. Interfeys FAQAT shu
// API'ni chaqiradi, formalarni GET /api/v1/metadata'dan quradi (yangi biznes
// qoida yo'q). Dastur brauzerda ochiq turgani uchun sameOriginMiddleware
// boshqa manbadan (sayt yoki boshqa port) kelgan o'zgartiruvchi so'rovlarni
// 403 bilan rad etadi (CSRF). Batafsil: CLAUDE.md, "O'rnatilgan
// veb-interfeys QURILDI".
//
// # Hisoblar rejasi — 1C modeli (2026-09-18)
//
// charts.go: ro'yxat BAZADAN (oldindan belgilangan + dasturda qo'shilgan);
// POST /charts/{name} — hisob qo'shish (faqat guruh ostiga), PUT
// /charts/{name}/{account} — faqat dasturda qo'shilgan hisob (code, title,
// is_active, version). Ledger balansi hisobni posting.NewAccountResolver
// orqali (nom, kod yoki ID) topadi. Avvalgi "hisoblar rejasi faqat
// METADATA'dan o'qiladi" qarori (2026-09-09) foydalanuvchi talabi bilan
// bekor qilindi — CLAUDE.md'ga qarang.
//
// # Konfigurator — sxema muharriri (2026-09-18)
//
// configurator.go: `GET /configurator` + `/api/v1/configurator/{tree,
// catalogs, documents, file}` — `Server.SchemaDir` (disk papkasi, faqat
// `cmd/irmoqapi -schema`) bo'lganda ishlaydi, `standalone`da 501. Manba
// hamon YAML fayllar (bazaga yozilmaydi), yozilgan o'zgarish darhol kuchga
// kirmaydi. Kod muharriri — Monaco, dastur içida (`ui/monaco`), faqat shu
// sahifada. Batafsil: api/README.md, CLAUDE.md.
//
// # O'chirish belgisi (2026-09-18)
//
// deletion.go: POST .../catalogs/{name}/{id}/deletion-mark va
// .../documents/{name}/{id}/deletion-mark {"deleted": bool} — 1C'dagi
// "пометка удаления", jismoniy o'chirish EMAS. Hujjat uchun
// document.SetDeletionMark (o'tkazilgan hujjat bitta tranzaksiyada avval
// o'tkazishdan chiqariladi). Ro'yxatlar standart holda belgilanganlarni
// ko'rsatmaydi, `include_deleted=true` — hammasi (query.go,
// dropDeletedFilter). Belgilangan hujjatni Post — 409
// (posting.ErrMarkedForDeletion).
//
// # Hujjat raqami (2026-09-17)
//
// Sxemada `numbering:` e'lon qilingan hujjatlarda `number` sarlavha bilan
// birga qaytadi va `?number=` bo'yicha filtrlanadi; so'rovda berib bo'lmaydi
// (engine to'ldiradi — document.Create, bitta tranzaksiyada). GET
// /api/v1/metadata har hujjat uchun "numbered" bayrog'ini beradi. Raqam
// hujjat YARATILGANDA beriladi (1C uslubi, foydalanuvchi qarori) — demak
// o'chirilgan hujjat raqami bo'sh qoladi; uzilişsiz ketma-ketlik uçun
// `assign: post` (raqam ötkazişda beriladi, metadata/numbering.go).
//
// # Hali ochiq (kelajakdagi qadamlar)
//
//   - Cursor (keyset) pagination — offset 2026-09-14'da qo'shildi (yuqoriga
//     qarang), cursor esa katta jadval/parallel yozuv sharoitida kerak
//     bo'lsa alohida qadam.
package api
