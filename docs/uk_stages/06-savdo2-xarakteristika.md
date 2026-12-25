# Bosqiç kartasi: Savdo 2.0, 1-bosqiç - tovar xarakteristikalari (reja 1.1)

Sana: 2026-12-25. Konfiguratsiya: `configs/savdo` 2.0.0, platforma 0.58.

## 1. Nima qöşildi

| Obyekt | Tafsilot |
|---|---|
| `Catalog.ItemVariants` | `owner: Items`; nomi. Bitta tovarda nom takrorlanmaydi |
| `variant` maydoni | sakkizta hujjat qatorida: kirim, sotuv, qaytariş, ikkala buyurtma, köçiriş, hisobdan çiqariş, inventarizatsiya |
| `variant` ölçovi | `Stock`, `Batches`, `Reserves`, `OrdersToShip`, `OrdersToReceive`, `Returnable`, `GrossProfit`, `Losses` |
| Hisobotlar | qoldiq, rezerv, jönatiladigan buyurtmalar, yalpi foyda - xarakteristika ustuni |
| Konstanta | `use_variants` (opsiya, standart öçiq) |
| `modules/variants.tengo` | `lines` (ötkazişda tekşiruv va kalit), `total`, `name`, `own`, `with_variants`, `used` |

## 2. Çegara holatlari

- Tovarda xarakteristika bor, qatorda tanlanmagan yoki begonasi tanlangan - ötkaziş rad etiladi.
- FIFO tannarx, rezerv va buyurtma qoldiği har xarakteristika uçun alohida: qizil rezervi kökni bloklamaydi.
- Xarakteristikasiz eski qoldiq bitta inventarizatsiya bilan bölinadi (böş qator faqat 0 miqdor bilan).
- Xarakteristika sotuvdan keyin qöşilgan bölsa ham qaytariş işlaydi: omborga tanlangan xarakteristika kiradi.
- Tuzatildi (oldindan bor edi): buyurtma asosidagi sotuv yoki kirimda bitta tovar bir neçta qatorda va buyurtmadagidan köp
  bölsa, buyurtma qoldiği manfiy bölardi.

## 3. Çeklovlar

- Narx tovar böyiça bitta (`Prices` da xarakteristika ölçovi yöq), qatorda qölda özgartiriladi.
- Kassada xarakteristikali tovar sotilmaydi (fiskal çekdan oldin rad etiladi); ştrix-kod - reja 1.12.
- Telegram bot va `/hs/Shop` buyurtmasi qoralama böladi, xarakteristikani menejer tanlaydi.
- Xarakteristika qöşilişidan oldingi oçiq buyurtma "Buyurtmani yopiş" bilan yopiladi va qayta kiritiladi.
- Xarakteristika qöşilgandan keyin tovarning eski hujjatini qayta ötkazişda ham tanlaş söraladi.

## 4. Tekşiruv

`configs/savdo/tests/variants.tengo`, `kassa.tengo`; `api/savdo_variants_test.go` va `storage/*/totals_optional_test.go` -
SQLite va PostgreSQL.
