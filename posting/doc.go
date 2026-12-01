// Package posting — IRMOQ'ning "PostDocument orkestratsiyasi" qatlami: hujjat
// harakatlarini (businesslogic.Run() natijasi) HAQIQIY bazaga, tranzaksiya
// ichida, Deterministic Lock Ordering va Smart Retry bilan yozadi.
//
// Bu paket businesslogic (Run/Movement/Engine) va storage (Engine/Tx/Record)
// ikkalasiga ham bog'liq — ikkalasi ham "lider qavat" bo'lgani va bir-birini
// import qilmagani uchun (qarang: businesslogic/doc.go, "Decoupled Engine"),
// ularni bog'laydigan kod UCHINCHI, alohida paketda yashashi kerak edi
// (2026-09-05 qarori, foydalanuvchi bilan AskUserQuestion orqali tasdiqlangan
// — muqobillar: businesslogic'ni storage'ga bog'liq qilish yoki aksincha,
// ikkalasi ham RAD ETILDI, chunki ikkala paket ham "faqat bitta narsani
// biladi" tamoyilini (Business Logic / Metadata / Storage uch qavatli
// arxitektura, CLAUDE.md) buzgan bo'lardi).
//
// # Kanonik oqim (storage/README.md'da oldindan yozilgan reja, endi amalga
// oshirilgan)
//
//	prefetch -> Tengo -> BeginTx -> Lock -> micro-check -> BulkInsert ->
//	Commit, Smart Retry bilan (ErrStaleState -> BUTUN oqim qaytadan)
//
// Har bir qadam:
//
//  1. Prefetch — Input.Prefetch'dagi har bir storage.BalanceQuery
//     store.BatchGetBalances() orqali (tranzaksiyasiz, Engine darajasida)
//     o'qiladi. HAR BIR urinishda (shu jumladan Smart Retry qaytarishlarida)
//     QAYTADAN bajariladi — aks holda qayta urinishning ma'nosi yo'q edi
//     (eskirgan ma'lumot bilan qayta urinish hech narsani tuzatmaydi).
//  2. Tengo — businesslogic.Engine.Run() chaqiriladi, natijadagi prefetch
//     qiymatlar ScriptContext.Prefetch orqali skriptga beriladi (qarang:
//     balancesToScriptValue). Skript xato bilan tugasa (masalan "qoldiq
//     yetarli emas" degan holatda `reject("...")` chaqiruvi bilan — DIQQAT:
//     Tengo'ning o'z `error(msg)` BUILTIN'i bu uchun ISHLAMAYDI, chunki u
//     shunchaki Error QIYMATI yaratadi, ijroni to'xtatmaydi — buni SINAB
//     ko'rib aniqlandi, qarang: businesslogic/adapter.go, newRejectFunction)
//     — bu xato DARHOL chaqiruvchiga qaytadi, RETRY QILINMAYDI (business
//     xato bilan tizim xatosini Smart Retry farqlamaydi — buni FARQLASH
//     skriptning o'z vazifasi, qarang pastda "Ataylab qurilmagan").
//  3. BeginTx — storage.Engine.BeginTx().
//  4. Lock — Run() natijasidagi HAR BIR Movement'ning (Register, Dimensions)
//     juftligidan storage.LockKey yig'iladi va BITTA tx.Lock() chaqiruvida
//     qulflanadi (Deterministic Lock Ordering — tartiblash storage/postgres
//     ichida, BalanceKey.Hash() bo'yicha).
//  5. Micro-check — Input.Prefetch'dagi HAR BIR so'rov endi tx.BatchGetBalances
//     orqali (Lock()dan KEYIN, demak boshqa parallel tranzaksiyalardan
//     himoyalangan holda) QAYTA o'qiladi va 1-qadamdagi natija bilan
//     solishtiriladi. Farq topilsa — demak prefetch paytidan beri boshqa
//     tranzaksiya shu balansni o'zgartirgan — tranzaksiya bekor qilinadi
//     (Rollback) va BUTUN oqim (1-qadamdan) qaytadan boshlanadi.
//  6. BulkInsert — Movement'lar storage.Record'ga aylantiriladi (engine
//     implicit maydonlar: id — UUIDv7, recorder_id/recorder_type/period —
//     Input'dan, line_no — REGISTR ICHIDA ketma-ket, 1'dan boshlab) va
//     registr bo'yicha guruhlab, tx.BulkInsert() bilan yoziladi.
//  7. Commit. Xato bo'lsa — Rollback, aks holda muvaffaqiyatli natija.
//
// # Nega storage.ErrInsufficientStock bu paketda Go kodida TEKSHIRILMAYDI
//
// AGENTS.md qoida 3: "Country- yoki business-specific qoidalar Go'da
// qattiq yozilmaydi". Balans manfiy bo'lishi mumkin emasligi — bu HAR
// register uchun universal haqiqat emas (masalan RegisterDef.Kind ==
// KindTurnover — oddiy aylanma, "qoldiq" tushunchasining o'zi yo'q; hatto
// Balance turidagi registr uchun ham ba'zi sxemalarda vaqtincha manfiy
// qoldiqqa ataylab ruxsat berilishi mumkin — masalan "kelajakdagi
// yetkazib berishdan rezerv"). Shu sababli "qoldiq yetarli emasmi" tekshiruvi
// BU YERDA emas, TENGO SKRIPTINING O'ZIDA (prefetch qiymatlaridan foydalanib,
// `reject("...")` chaqiruvi bilan — qarang: businesslogic/adapter.go,
// newRejectFunction) bo'lishi kerak — bu ATAYLAB qurilmagan business
// qoidani Go'ga singdirib qo'ymaslik uchun. storage.ErrInsufficientStock
// o'zi HOZIRCHA bu paketdan qaytmaydi (reject() orqali qaytgan xato oddiy
// Go error sifatida o'raladi, storage.ErrInsufficientStock bilan turdosh
// EMAS — buni birlashtirish, agar kerak bo'lsa, kelajakdagi ish).
//
// # Nega jadval nomlash uchun storage/postgres to'g'ridan-to'g'ri import qilingan
//
// storage.Engine/Tx BulkInsert/Insert/Find metodlari "table" nomini XOM
// matn sifatida kutadi — bu nomni to'g'ri backend-formatga o'tkazish
// chaqiruvchining vazifasi (bu YANGI cheklov EMAS: cmd/irmoqdemo ham xuddi
// shunday, postgres.CatalogTable() orqali). storage.Engine interfeysining
// o'zi "qanday nomlash kerak"ni bilmaydi — bu FAQAT postgres paketida bor.
// 2026-09-14 (SQLite backend, Bosqich C): `storage/sqlite` AYNAN bir xil
// jadval nomlarini beradi (`TestGenerateDDL_TableNamesMatchPostgres`
// qo'riqlaydi), shuning uchun `posting` o'zgarishsiz SQLite Engine bilan
// ham ishlaydi — `api/sqlite_integration_test.go`da uchidan-uchiga
// tasdiqlangan (Create -> Post -> Unpost). Backend-neytral nomlash
// interfeysi hamon ATAYLAB qurilmagan: nomlar bir xil ekan, u faqat import
// grafigini "tozalardi" (postgres paketi lib/pq'ni ham tortadi, u ham pure
// Go), xatti-harakatni o'zgartirmasdi.
//
// # O'chirish belgisi (2026-09-18)
//
// 0-qadamda hujjat qatori o'qilganda `deleted=true` bo'lsa —
// ErrMarkedForDeletion (skript ishga tushmaydi, hech narsa yozilmaydi): 1C'dagi
// kabi o'chirishga belgilangan hujjatni o'tkazib bo'lmaydi. Belgini qo'yish/
// olib tashlash — document.SetDeletionMark.
//
// # Ataylab qurilmagan (keyingi qadamlar)
//
//   - AccountingRegisterDef (provodka, ikki tomonlama yozuv) posting'i —
//     hozircha faqat oddiy RegisterDef (businesslogic/adapter.go bilan bir
//     xil chegara).
//   - `reject(msg)` (businesslogic/adapter.go, newRejectFunction) — skript
//     "bu ANIQ business xato" deb ATAYLAB signal bera oladi (darhol
//     to'xtatish, retry yo'q). 2026-09-14'dan u `businesslogic.ErrRejected`
//     sentinelini o'raydi va chin skript xatosi/bug'idan `errors.Is` bilan
//     farqlanadi (api: 422 va 400) — bu band endi QURILGAN.
//   - O'tkazilgan hujjatni qayta Post (2026-09-14): ErrAlreadyPosted bilan
//     rad etiladi (avval harakatlarni IKKILANTIRARDI); posted=true yozuvi
//     o'qilgan version bilan (parallel ikkinchi Post — storage.ErrStaleState).
//     1C'dagi "qayta o'tkazish" (Unpost + Post bitta amalda) — QURILMAGAN,
//     chaqiruvchi avval document.Unpost qiladi.
//   - "ANIQ shu qatorning balansi" (2026-09-16 — QURILDI): skript
//     `balances.<Registr>.get(dims)` bilan joriy qoldiqni o'qiydi
//     (balances.go). O'qilgan kalitlar 4-qadamda qulflanadi va 5-qadamda
//     qayta o'qiladi (Prefetch bilan bir xil kafolat). Input.Operative
//     skriptga `operative` sifatida beriladi — 1C'dagidek nazorat odatda
//     faqat operativ o'tkazishda. Eski Input.Prefetch (hash kalitli) hamon
//     ishlaydi. Hali yo'q: sanaga (AsOf) ko'ra o'qish, bir nechta kalitni
//     bitta so'rovda o'qish.
//   - Deterministic Lock Ordering endi ISHLAYDI (PostgreSQL advisory lock,
//     storage/postgres/postgres.go), lekin bu FAQAT shu backend'ga xos —
//     boshqa backend (masalan kelajakdagi SQLite) o'zining mos mexanizmini
//     (yoki butunlay boshqa strategiyani, chunki SQLite'da haqiqiy parallel
//     yozuvchilar bo'lmaydi) tanlashi kerak bo'ladi.
package posting
