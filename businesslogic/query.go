package businesslogic

// So'rov tili skriptda (2026-09-23, 7-bosqich — docs/query_language.md).
//
//	rows := query.run("SELECT i.title AS t, i.price AS p FROM Catalog.Items AS i WHERE i.price >= &Min", {Min: "100.00"})
//	for r in rows { total = total + r.p }   // p — Decimal, tabiiy operatorlar ishlaydi
//
// businesslogic na bazani, na so'rov tilini biladi (storage'ni ham, query'ni ham
// import qilmaydi — qarang doc.go, "Decoupled Engine"): so'rovni bajarish
// chaqiruvchidan (posting) callback sifatida keladi, xuddi BalanceReader kabi.
//
// Til FAQAT O'QIYDI (SELECT), shuning uchun skriptga yozish imkoni ochilmaydi.
//
// MUHIM cheklov (posting'da hujjatlangan): so'rov TRANZAKSIYADAN OLDIN, skript
// ijrosi paytida bajariladi va qulflanmaydi — natija "suratga olingan holat".
// Qoldiq nazorati uchun `balances.<Registr>.get(...)` ishlatiladi (u qulfdan
// keyin qayta o'qiladi va farq bo'lsa Smart Retry bo'ladi), `query.run` emas.

// QueryRow — bitta natija qatori: ustun nomi -> qiymat. Qiymatlar kanonik Go
// shaklida: decimal — `decimal.Decimal` (skriptda Decimal bo'ladi), butun —
// int64, mantiqiy — bool, vaqt — `time.Time`, matn/uuid — string, NULL — nil.
type QueryRow map[string]interface{}

// QueryRunner — `query.run(src, args)` chaqiruvini bajaradigan callback.
// nil bo'lsa — skript `query.run` chaqirsa aniq xato beradi (jim bo'sh natija
// EMAS). args: parametr nomi -> qiymat (decimal — matn, AGENTS.md qoida 1).
type QueryRunner func(src string, args map[string]interface{}) ([]QueryRow, error)
