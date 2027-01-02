# `launcher` — IRMOQ Launcher (2026-09-18)

1C'ning "Список информационных баз" (ma'lumot bazalari ro'yxati) oynasiga
tengdosh: bitta veb-sahifa orqali bir nechta IRMOQ **bazasi** (sxema
papkasi + saqlash backend'i + manzil kombinatsiyasi) ro'yxatlanadi,
ishga tushiriladi/to'xtatiladi. `api`, `standalone`, `document`,
`posting`ning hech birini import qilmaydi — ular ustidan emas, ULARDAN
TASHQARIDA, alohida jarayon sifatida ishlaydi.

```
Store (~/.irmoq/launcher.json) ──► ro'yxat: Base{Name, SchemaDir, Backend, DB, Addr}
Manager (os/exec)               ──► Start(b): child `irmoqapi -schema ... -backend ... -addr ...`
                                     Stop(id): faqat OʻZI ishga tushirgan jarayonlar uchun
IsRunning(addr)                 ──► GET http://<addr>/api/v1 — PID emas, HTTP health-check
```

## Nega HTTP health-check, PID emas

`IsRunning` PID xotirasiga emas, haqiqiy HTTP so'rovga tayanadi: Launcher
qayta ishga tushirilsa (jarayon xotirasi yo'qolsa) ham, yoki baza
Launcher'dan TASHQARIDA (qo'lda, boshqa terminalda) ishga tushirilgan
bo'lsa ham, holat to'g'ri aniqlanadi. `Manager.TrackedByMe(id)` esa
alohida — FAQAT shu Launcher jarayoni o'zi Start qilgan bazalar uchun
`true`, "To'xtatish" tugmasi faqat shularda faol (boshqa jarayon
boshqargan bazani tasodifan o'chirib qo'ymaslik uchun).

## Konfiguratsiya joyi

`~/.irmoq/launcher.json` (`os.UserHomeDir()`) — repo/loyiha papkasidan
MUSTAQIL, chunki Launcher bitta kompyuterdagi bir nechta TURLI loyihaning
(turli sxema repozitoriysi) bazalarini bitta ro'yxatda ko'rsatishi kerak
(1C launcher ham xuddi shunday — foydalanuvchi profilida saqlaydi).

## Ishga tushirish

```
go build -o irmoq-launcher.exe ./cmd/irmoq-launcher
./irmoq-launcher.exe -addr 127.0.0.1:9000
```

`irmoqapi(.exe)` shu binariy bilan BIR XIL papkada bo'lishi shart
(`resolveIrmoqAPIPath`, `launcher/process.go`) — Launcher uni child
jarayon sifatida ishga tushiradi.

## Testlar

`store_test.go`, `process_test.go`, `server_test.go` — barchasi haqiqiy
jarayon integratsiyasi (mock `exec.Cmd` YO'Q): `process_test.go` bitta
marta `go build ./cmd/irmoqapi` bilan haqiqiy binariy quradi va
`Manager.Start`/`Stop`ni SHU binariy ustida sinaydi (jumladan mavjud
bo'lmagan sxema papkasi bilan xato berishini). Server yozilmagan.

## Qolgan imkoniyatlar

- Bazani qöşiş, tahrirlaş (`PUT /api/bases/{id}`), röyxatdan olib taşlaş;
  jarayon jurnali (`GET /api/bases/{id}/logs`).
- Kiriş paroli (`auth.go`, `~/.irmoq/launcher_auth.json`): parol qöyilgaç
  hamma `/api/...` sörovi token talab qiladi, notöğri urinişlar çeklangan
  (`loginlimit.go`). Fayl buzilgan bölsa kiriş yopiq qoladi. Parol hali
  qöyilmagan bölsa faqat şu kompyuterdan boşqariladi, tarmoqdan 403
  `lan_auth_required` (O218).
- Bazani lokal tarmoqqa oçiş (`lan.go`), Windows bilan birga işga tuşiş
  (`autostart_windows.go`), platformani yangilaş (`update.go`).
