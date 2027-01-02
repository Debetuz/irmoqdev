# `standalone` + `cmd/irmoq-build` — IRMOQ: sxema → bitta dastur (Bosqich D, 2026-09-14)

ROADMAP.md §2.4: buxgalter (yoki uning IT-yordamchisi) o'z sxema papkasini
(YAML + Tengo) **bitta, serversiz** dasturga yig'adi — PostgreSQL o'rnatish
shart emas, dastur o'z yonidagi SQLite faylida ishlaydi.

```
go run ./cmd/irmoq-build -schema ./my-schema -check                   # faqat tekshirish
go run ./cmd/irmoq-build -schema ./my-schema -out MyAccounting.exe    # yig'ish

MyAccounting.exe                                  # brauzerda: http://127.0.0.1:8080/
MyAccounting.exe -addr 127.0.0.1:9000 -db D:\buxgalteriya\2026.db
```

## `irmoq-build` flag'lari

| Flag | Standart | Nima |
|---|---|---|
| `-schema` | — (majburiy) | Sxema papkasi |
| `-check` | `false` | Faqat tekshirish: fayl/papka nomlari go:embed qoidasiga (masalan apostrof `'` taqiqlangan), sxema yuklanadi (Parse → Link → Finalize) va SQLite DDL generatsiya qilinadi; dastur yig'ilmaydi |
| `-out` | papka nomi (`.exe` Windows uchun, boshqa OS'da `-app`) | Natijaviy fayl |
| `-core` | joriy papkadan (keyin irmoq-build joylashgan papkadan) yuqoriga qidiriladi | IRMOQ yadro repozitoriysi (`go.mod`da `github.com/Debetuz/irmoqdev`) |
| `-goos`, `-goarch` | joriy tizim | Boshqa OS uchun yig'ish (`CGO_ENABLED=0` tufayli kross-kompilyatsiya ishlaydi) |

## Natijaviy dastur

| Flag | Standart | Nima |
|---|---|---|
| `-addr` | `127.0.0.1:8080` | Veb-interfeys (`/`) va HTTP/JSON API (`/api/v1`) manzili |
| `-db` | dastur yonida, dastur nomi bilan (`MyAccounting.db`) | SQLite ma'lumotlar fayli |
| `-backup`, `-backup-keep`, `-backup-verify`, `-restore` | - | Zaxira oliş, tekşiriş va tiklaş; bajarilgaç töxtaydi |
| `-transfer-to` | - | Hamma maʼlumotni böş PostgreSQL bazasiga köçiradi va töxtaydi |
| `-allow-destructive` | `false` | Sxemada yöq ustunlarni maʼlumoti bilan öçiradi |

Qolgan flag'lar - `MyAccounting.exe -h`.

- **Birinchi ishga tushish** (fayl yo'q): DDL + Hisoblar rejasi seed + sxema
  versiyasi (`irmoq_meta` xizmat jadvali) yoziladi. Biror qadam xato bersa,
  chala fayl o'chiriladi.
- **Keyingi ishga tushishlar**: sxema versiyasi solishtiriladi; mos bo'lsa
  ishlaydi.
- **Sxema özgargan** (dastur yangi sxema bilan qayta yig'ilgan, fayl eski):
  avtomatik zaxira olinadi va baza yangi sxemaga moslaştiriladi. Nima özi
  qöllaniladi, nima rad etiladi - `AGENTS.md`, 15-qoida. Ustunni maʼlumoti
  bilan öçiriş va turini almaştiriş faqat `-allow-destructive` bilan. Rad
  etilsa (`ErrSchemaIncompatible`) baza özgarmaydi, xato matnida yöllar bor.
- **Maʼlumot migratsiyasi** (`app.yaml` `migrations:`) tuzilma özgargandan
  keyin, `internal/appmigrate` da bajariladi.
- **Eski dastur yangi bazani oçmaydi**: bazadagi dastur relizi yoki saqlaş
  formati yangiroq bölsa, işga tuşiş rad etiladi.
- **Begona SQLite fayli** (`irmoq_meta` yo'q) — rad etiladi.
- **Kiriş**: foydalanuvçilar va rollar baza yonidagi `auth.json` da. Birinçi
  administrator yaratilmaguniça API ochiq, şuning uçun standart manzil faqat
  shu kompyuter (`127.0.0.1`). Tarmoqqa (`-addr 0.0.0.0:...`) oçişdan oldin
  administrator yarating; internetga proksi orqali çiqsa `-trusted-proxy`
  ham bering. Brauzerda oçilgan boşqa saytlarning yaşirin özgartiruvçi
  sörovlari 403 bilan rad etiladi (`api/ui.go`, `sameOriginMiddleware`).
- Windows'da ishga tushish xatosida konsol "Enter" kutadi (ikki marta bosib
  ochilganda xato matni yo'qolmasligi uchun).

## Qanday ishlaydi

`irmoq-build` vaqtinchalik Go modul papkasini tayyorlaydi va `go build`ni
ishga tushiradi:

```
<temp>/go.mod    module irmoqapp; go <yadroniki>; require github.com/Debetuz/irmoqdev v0.0.0
                 replace github.com/Debetuz/irmoqdev => "<yadro papkasi>"
<temp>/go.sum    yadroning go.sum nusxasi (bog'liqliklar bir xil)
<temp>/main.go   //go:embed all:schema  +  os.Exit(standalone.Main(schemaFS, "schema"))
<temp>/schema/   sxema nusxasi (nuqta bilan boshlanuvchi fayl/papkalar — .git va h.k. — o'tkazib yuboriladi)
```

`go build -trimpath` (`CGO_ENABLED=0`, `GOFLAGS=-mod=mod`, `GOWORK=off`).
Generatsiya qilingan kod ATAYLAB 5 qatorli — butun mantiq `standalone`
paketida, oddiy Go testlari bilan tekshiriladi.

## Talablar (ROADMAP.md §3.2, A varianti — lokal CLI)

- Go toolchain (`go` PATH'da) — `https://go.dev/dl`.
- IRMOQ yadro manba kodi (shu repozitoriy). Birinchi yig'ish sekinroq
  (`modernc.org/sqlite` kompilyatsiyasi), keyingilari keshdan.

Hosting qilingan yig'ish xizmati (B varianti) — qurilmagan, ROADMAP.md §3.2.

## Testlar

- `standalone/*_test.go` - yangi fayl + API + qayta ishga tushirishda
  ma'lumot saqlanishi, sxema özgarganda moslaştiriş va rad etiş, noto'g'ri
  sxemada fayl yaratilmasligi, begona SQLite fayli rad etilishi.
- `cmd/irmoq-build/main_test.go` — `go.mod` tahlili, yadro qidirish, modul
  tayyorlash (`.git` nusxalanmasligi), `-check`, va uchidan-uchiga:
  demo sxemadan HAQIQIY dastur yig'ib, ishga tushirib, API javobini
  tekshirish (`go test -short`da o'tkazib yuboriladi).

## Çegaralar

- Maʼlumot bazasi faqat SQLite. PostgreSQL uçun server - `cmd/irmoqapi`;
  mavjud bazani köçiriş - `-transfer-to`.
- Dastur nomi, belgisi va versiyasi `app.yaml` dan olinadi (`exe_icon` -
  `irmoq pack`, `internal/pack`).
