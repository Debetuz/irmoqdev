# IRMOQ platformasida yangi dastur yaratiş: qadamlar va promtlar

[Ўзбекча (кирилл)](qollanma_yangi_dastur.md) · **Özbekça (lotin)**

Bu qöllanma Savdo kabi dasturni (savdo, ombor, xizmat körsatiş, işlab çiqariş va h.k.)
IRMOQ platformasida SI yordamçi (Claude Code yoki `AGENTS.md` faylini öqiydigan boşqa vosita) bilan
qanday quriş mumkinligini körsatadi. Misol sifatida Savdo işlatilgan: u şu yöl bilan taxminan
2 soatda qurilgan (qarang [vaqt va token bahosi](savdo_vaqt_token_bahosi_2026-12-01_0904.html)).

## 1. Nima kerak

| Nima | Nima uçun |
|---|---|
| [Go](https://go.dev/dl/) 1.24 yoki yangiroq | dasturni yiğiş (`irmoq-build`) va sinov serveri |
| [Git](https://git-scm.com/) | repozitoriyni oliş, özgarişlarni saqlaş |
| Claude Code (Pro yoki Max tarif) yoki boşqa SI vosita | konfigurasiyani yoziş |
| C kompilyatori (faqat nativ oyna uçun, Windows) | `-gui` bilan yiğiş; bölmasa dastur brauzerda oçiladi |
| Ixtiyoriy: PostgreSQL | köp foydalanuvçili server varianti |

Repozitoriyni oliş:

```bash
git clone https://github.com/Debetuz/irmoqdev.git
cd irmoqdev
```

## 2. Iş tartibi (umumiy sxema)

```mermaid
flowchart TD
    A["1. Sohani tasvirlaş: nima sotiladi, qanday hujjatlar, qanday hisobotlar"] --> B["2. Papka va app.yaml"]
    B --> C["3. Maʼlumotnomalar: tovar, kontragent, ombor"]
    C --> D["4. Hujjatlar va registrlar: kirim, sotuv, qoldiq"]
    D --> E["5. Hisobotlar, daşbord, bosma şakllar"]
    E --> F["6. Rollar, menyu bölimlari, sozlamalar"]
    F --> G["7. Tekşiriş: -check, sinov serveri, brauzer"]
    G --> H["8. Bitta .exe yiğiş"]
    H --> I["9. Ixtiyoriy: pullik naşr (qatlam)"]
```

Oltin qoida: **bir vaqtda bir bosqiç**. Har bosqiçdan keyin tekşiring va Git repozitoriysida saqlang.
Katta promtni bir marta berganda ham SI işlaydi, lekin xatolarni topiş qiyinlaşadi.

## 3. Qadamlar va tayyor promtlar

Promtlarni Claude Code vositasiga (yoki boşqa vositaga) nusxalab bering. `<...>` içidagini özingizga
moslab özgartiring. Promtlar özbek tilida yozilgan; SI uni tuşunadi.

### 1-qadam. Sohani tasvirlaş

Yozişdan oldin qoğozda (yoki SI bilan suhbatda) javob bering:
- qanday **maʼlumotnomalar** kerak (tovarlar, mijozlar, omborlar, xodimlar...);
- qanday **hujjatlar** böladi (kirim, sotuv, qaytariş, tölov...);
- har hujjat **nimani özgartiradi** (ombor qoldiği, mijoz qarzi, kassa...);
- qanday **hisobotlar** kerak (qoldiq, sotuv, foyda...).

```text
Promt 1 (reja):
Men IRMOQ platformasida <soha: masalan, qurilish mollari dökoni> uçun dastur
qurmoqçiman. Avval AGENTS.md va cmd/irmoqdemo/schema/AGENTS.md ni öqi, misol sifatida
configs/savdo ni körib çiq. Keyin menga reja tuzib ber: maʼlumotnomalar, hujjatlar,
registrlar (har bir hujjat qaysi registrga nima yozadi), hisobotlar va menyu bölimlari.
Kod yozma, faqat rejani körsat va menga savollar ber.
```

### 2-qadam. Papka va app.yaml

```text
Promt 2:
configs/<nomi> papkasini yaratib, app.yaml yoz: dastur nomi (ru, uz-Cyrl, uz-Latn, en
sinonimlari), vendor: <korxonangiz>, version: "1.0.0", copyright. cmd/irmoqdemo/schema/AGENTS.md
ni şu papkaga nusxala. Keyin `go run ./cmd/irmoq-build -schema configs/<nomi> -check` bilan
tekşir.
```

### 3-qadam. Maʼlumotnomalar

```text
Promt 3:
Rejadagi maʼlumotnomalarni yoz: <tovarlar (nomi, artikul, ölçov birligi), kontragentlar
(nomi, STIR, telefon), omborlar>. Har bir maydonga 4 tilda sinonim ber. Narxlar va
miqdorlar faqat decimal. Har fayldan keyin -check bilan tekşir.
```

### 4-qadam. Hujjatlar va registrlar (eng muhim qism)

```text
Promt 4:
Kirim (Purchase) va Sotuv (Sale) hujjatlarini va Stock (ombor qoldiği) registrini yoz.
configs/savdo/documents/purchase.yaml va sale.yaml namuna. Talablar:
- hujjat raqamlaş: kirim "KR-", sotuv "SV-", yillik;
- ötkaziş skriptida miqdor va narx decimal(...) bilan, summa = miqdor x narx (2 xona);
- sotuvda omborda yetarli bölmasa reject("...") bilan rad et;
- registr harakatida movement_kind: "receipt" yoki "expense".
Keyin sinov serverini işga tuşir, ikkita hujjat yaratib ötkaz va qoldiqni tekşir.
```

Tannarx FIFO böyiça kerak bölsa:

```text
Promt 4a:
Sotuvda tannarxni FIFO böyiça hisobla: configs/savdo/modules/fifo.tengo va Batches
registrini özingga nusxala, sale.yaml dagi kabi işlat.
```

### 5-qadam. Hisobotlar, daşbord, bosma şakllar

```text
Promt 5:
Hisobotlar: tovar qoldiği (ombor böyiça), oylik sotuv (diagramma: line), mijozlar
böyiça sotuv (diagramma: pie). Boş sahifa daşbordi: oylik tuşum, qarzlar, ombor qiymati.
Sotuv uçun bosma şakl (hisob-faktura) 4 tilda. configs/savdo/reports va dashboards namuna.
```

### 6-qadam. Rollar, menyu, sozlamalar

```text
Promt 6:
Menyu bölimlari (subsystems): Sotuv, Xarid, Ombor, Hisobotlar, Sozlamalar. Rollar:
sotuvçi (faqat sotuv va mijozlar), omborçi (kirim, köçiriş, qoldiq), buxgalter
(hammasi, faqat öqiş). Konstantalar: taşkilot nomi, asosiy ombor, soliq rejimi.
```

### 7-qadam. Tekşiriş

```bash
# sxema xatosiz ekanini tekşiriş
go run ./cmd/irmoq-build -schema configs/<nomi> -check

# sinov serveri (brauzerda http://127.0.0.1:8080/ va /configurator)
go run ./cmd/irmoqapi -schema configs/<nomi> -backend sqlite -db sinov.db -apply-ddl
```

```text
Promt 7 (tekşiriş):
Sinov serverida töliq ssenariyni ötkaz: maʼlumotnomalarni töldir, kirim, sotuv, qaytariş,
tölov; har bir hisobotni oç va raqamlar hujjatlarga mos ekanini tekşir. Topilgan har bir
xatoni aniq ayt va tuzat. Natijani jadvalda körsat.
```

### 8-qadam. Bitta .exe yiğiş

```bash
go run ./cmd/irmoq-build -schema configs/<nomi> -out <Nomi>.exe -gui   # nativ oyna
go run ./cmd/irmoq-build -schema configs/<nomi> -out <Nomi>.exe        # brauzerda oçiladi
```

`.exe` ni işga tuşirganda yonida maʼlumotlar bazasi (`<Nomi>.db`) yaratiladi. Zaxira:
`<Nomi>.exe -backup zaxira\`.

### 9-qadam (ixtiyoriy). Pullik naşr

Asos konfigurasiyani nusxalamasdan, ustiga qatlam qöyiladi (Savdo "Boşqaruv hisobi" kabi):

```text
Promt 9:
configs/<nomi>-pro qatlamini yasa (AGENTS.md 17-qoida): hisoblar rejasi (BHMS 21),
buxgalteriya registri va har bir hujjatga document_extension orqali provodkalar.
AGENTS.md 17-qoidadagi tavsif asosida. app_edition.yaml da naşr nomi. Keyin
`go run ./cmd/irmoq-build -schema configs/<nomi> -overlay configs/<nomi>-pro -check`.
```

## 4. Tez-tez uçraydigan xatolar

| Xato | Töğrisi |
|---|---|
| Pul yoki miqdor uçun `type: int` yoki float | Har doim `type: decimal` (precision, scale) |
| Skriptda `row.price * row.quantity` | `decimal(row.price) * decimal(row.quantity)` |
| Xatoda `error("...")` | `reject("...")`: faqat şu hujjatni ötkazişni töxtatadi |
| Registr harakatida `movement_kind` yöq | `"receipt"` (kirim) yoki `"expense"` (çiqim) |
| Maydon nomi kirill yoki böş joy bilan | Inglizça, lotin: `price`, `customer_order` |
| Köp narsani bitta promtda | Bir bosqiç - bir promt, keyin `-check` |
| Tuzilma özgargaç eski baza oçilmaydi | Maʼlumotnoma/hujjat maydonlari migrasiya qilinadi; registr özgarsa - yangi baza yoki `-allow-destructive` (avval zaxira) |

## 5. Vaqt va xarajat (möljal)

| | Platformani biladigan foydalanuvçi | Birinçi marta |
|---|---|---|
| Oddiy dastur (Savdo Standart kabi) | 2-4 soat | 1-2 kun |
| + Buxgalteriya (provodkalar, QQS) | +1-2 soat | +1 kun |
| Claude Pro tarifining haftalik uluşi | ~5-10% | ~15-30% |

Batafsil: [vaqt va token bahosi](savdo_vaqt_token_bahosi_2026-12-01_0904.html) (faylni yuklab,
brauzerda oçing).

## 6. Foydali havolalar

- [`AGENTS.md`](../AGENTS.md): SI agentlar uçun platforma qoidalari.
- [`cmd/irmoqdemo/schema/AGENTS.md`](../cmd/irmoqdemo/schema/AGENTS.md): sxema yoziş qoidalari (buxgalter uçun).
- [`configs/savdo`](../configs/savdo): töliq misol (Standart naşr).
- Pullik naşr qatlami (Savdo "Boşqaruv hisobi") - tijoriy, yopiq repozitoriyda; mexanizmi: [`AGENTS.md`](../AGENTS.md) 17-qoida.
- [`docs/query_language.md`](query_language.md): sörov tili.
