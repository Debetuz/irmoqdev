// Package document — IRMOQ Document Lifecycle qatlami (2026-09-05 qarori,
// qarang: ROADMAP.md §2.1, CLAUDE.md "Unpost va Append-Only qoidasi").
//
// `posting` paketi (PostDocument orkestratsiyasi) ATAYLAB "hujjat allaqachon
// bazada mavjud" deb fараз qilgan edi — uni yaratish, tahrirlash va
// "ўтказилган" holatini bekor qilish (Unpost) mexanizmi umuman yo'q edi. Bu
// paket aynan shu tешикni yopadi: Create/Update/Unpost — sof storage-darajali
// operatsiyalar, Tengo skript ijrosi bilan ISH KO'RMAYDI (shuning uchun bu
// paket `businesslogic`ni IMPORT QILMAYDI — faqat `metadata` va `storage`ga
// bog'liq, `posting`ning "tengdoshi", ustidagi qatlam emas).
//
// # Nega Post()ning o'zi bu paketda emas
//
// `posting.Post()` allaqachon mavjud va ishlaydi (Tengo + Lock + micro-check +
// Smart Retry) — uni bu yerga ko'chirish yoki bu paketdan chaqirish
// (`document` -> `posting` bog'lanish) HECH QANDAY foyda bermas edi, aksincha
// import siklining oldini olish uchun keraksiz murakkablik qo'shar edi.
// Buning o'rniga: `posting.Post()`ning o'zi (2026-09-05'da) muvaffaqiyatli
// Commit'dan OLDIN, Movement'lar bilan BIR XIL tranzaksiyada, hujjatni
// "posted=true" deb belgilaydi (`storage.Tx.Update`) — bu ikki paket
// o'rtasidagi YAGONA integratsiya nuqtasi, va u `posting` tomonida yashaydi.
//
// # Create
//
// Header + tabular sections'ni BIR XIL tranzaksiyada yozadi (atomik: yoki
// hammasi, yoki hech narsa). Har bir maydon Document.HeaderFields/
// TabularSections'ga qat'iy solishtiriladi (nomi, turi) — noma'lum yoki
// yetishmayotgan maydon DARHOL, aniq xato bilan rad etiladi (AI-generatsiya
// qilingan skriptlardagi tipografik xatolarni erta ushlash uchun).
//
// # Update
//
// FAQAT `posted == false` bo'lgan hujjatni tahrirlashga ruxsat beradi (1С'dagi
// "ўтказилган ҳужжат таҳрирланмайди" qoidasi). Header — QISMAN yangilanadi
// (faqat berilgan maydonlar, optimistic concurrency bilan); tabular sections —
// TO'LIQ almashtiriladi (berilgan bo'lim uchun eski qatorlar o'chirilib,
// yangilari yoziladi — DeleteWhere + BulkInsert, bitta tranzaksiyada).
//
// # Unpost
//
// Qarang: CLAUDE.md, "Unpost va Append-Only qoidasi" (2026-09-05, avvalgi
// "faqat сторно" qarorining ONGLI ravishda bekor qilinishi). Xavfsizlik
// sharti: ushbu hujjat yozgan HAR BIR (registr, kalit) uchun, undan KEYIN
// (`period` bo'yicha) BOSHQA hech qanday hujjat yozmagan bo'lishi kerak —
// aks holda rad etiladi, aynan QAYSI hujjatni oldin bekor qilish kerakligi
// ko'rsatilgan holda (`storage.LaterMovement.BlockingRecorderID`). Shart
// bajarilsa: Lock (Deterministic Lock Ordering) -> DeleteWhere (faqat shu
// recorder_id) -> Document.posted=false, hammasi BITTA tranzaksiyada.
package document
