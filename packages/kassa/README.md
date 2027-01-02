# packages/kassa - tayyor kassa

Kassir ekrani, çek, qaytariş çeki, smena yopiş (Z-hisobot), kassalar, ştrix-kodlar, kassadagi pul,
kassir roli, 80 mm çek. Fiskalizatsiya - [packages/fiscal](../fiscal/README.md). Umumiy tavsif -
[docs/kassa.md](../../docs/kassa.md).

## Ulaş

```yaml
# app.yaml
packages: [kassa]
```

## Şartnoma: dasturda bo'lişi kerak

| Nima | Maydonlar |
|---|---|
| `Catalog.Items` | `title`, `ikpu` (string, 17), `package_code` (string), `vat_rate` (decimal) |
| `Catalog.Warehouses` | - |

Bo'lmasa `irmoq check` aniq xabar beradi. Eng kiçik namuna - `examples/kassa-mini`.

## Paket nima beradi

| Obyekt | Nima |
|---|---|
| `Catalog.PosTerminals` | kassa: ombor, provayder (`test`, `saraf`), manzil, token, çekdagi taşkilot va STIR |
| `InformationRegister.Barcodes` | ştrix-kod -> tovar |
| `Document.PosReceipt` | kassa çeki (`K-`), kassir ekrani `#/pos/PosReceipt`, 80 mm bosma şakl `receipt` |
| `Document.PosReturn` | qaytariş çeki (`KQ-`), `based_on: PosReceipt` (qolgan miqdor) |
| `Document.ShiftClose` | smena yopiş va inkassatsiya (`Z-`) |
| `Register.PosCash` | kassadagi naqd pul |
| `Register.PosReturnable` | çek böyiça qaytarib bölinadigan miqdor |
| `Subsystem.Retail` | menyu bölimi "Касса (розница)" |
| `Role.Cashier` | kassir roli |

Fiskal çekdan **oldin** tekşiriladi (çek çiqib, ötkaziş yiqilmasin): miqdor, tölovlar yiğindisi = çek
summasi, ИКПУ, qaytariş qoldiği, kassadagi naqd, dasturning `check` hooki (masalan ombor qoldiği).

## Dasturga boğliq joylar: `modules/kassa_app.tengo`

Paketda standart fayl bor; dastur öz `modules/kassa_app.tengo` faylini yozib almaştiradi:

```tengo
price := func(ctx) { ... }        // ctx {query, decimal, constants, item, terminal}; undefined - kassir kiritadi
vat_percent := func(ctx) { ... }  // ctx {query, decimal, constants, item, item_vat_rate, op, object, id}
check := func(ctx) { return "" }  // ctx {query, decimal, constants, op, object, rows, doc, id}; matn yoki {til: matn} - rad etiş
export { price: price, vat_percent: vat_percent, check: check }
```

`op` - `sale`, `refund` yoki `close_shift`, `object` - çek sarlavhasi (`terminal`, qaytarişda `receipt`), `id` - çek
idsi: stavka kassa taşkilotiga yoki çek sanasiga boğliq bölsa şulardan olinadi (namuna: `configs/savdo/modules/kassa_app.tengo`).

## Ombor, tannarx, foyda: `document_extension`

Paket dastur registrlarini bilmaydi. Kerak bo'lsa dastur kassa hujjatlarini kengaytiradi:

```yaml
kind: document_extension
name: PosReceiptStock
extends: PosReceipt
post_registers: [Stock, Batches, GrossProfit]
script_inline: |
  // header.terminal -> ombor; rows -> FIFO çiqim ...
```

Savdo namunasi: `configs/savdo/extensions/` (çek - FIFO çiqim, foyda, QQS; qaytariş - asl çek
tannarxi bilan; smena - inkassatsiya asosiy kassaga) va `configs/savdo/modules/kassa_app.tengo`.

## Paket faylini almaştiriş

Dasturda bir xil yöldagi fayl paketnikidan ustun. Masalan öz ştrix-kod registringiz bo'lsa,
`information_registers/barcodes.yaml` ni dasturda yozing (nomi `Barcodes`, maydonlari `barcode`, `item`
- kassir ekrani şularga tayanadi).

## Testlar

- `examples/kassa-mini/tests/kassa.tengo` - sinov provayderi bilan butun oqim (`irmoq test`);
- `api/kassa_package_test.go` - Saraf adapteri soxta Saraf serveri bilan (so'rov formati, rad etiş,
  noma'lum javob, Z-hisobot);
- `configs/savdo/tests/kassa.tengo` - Savdo bilan (FIFO, foyda, qaytariş, inkassatsiya).
