# Bosqiç kartasi: Savdo 2.0, 1-bosqiç - narx turlari (reja 1.3)

Sana: 2026-12-25. Konfiguratsiya: `configs/savdo` 2.0.0, platforma 0.58.

## 1. Nima qöşildi

| Obyekt | Tafsilot |
|---|---|
| `Catalog.PriceTypes` | nomi; hisoblanadigan tur uçun asos, foiz (+/-), yaxlitlaş birligi |
| `InformationRegister.Prices` | `price_type x item -> price`, davriy, faqat hujjat yozadi |
| `Document.PriceSetup` | "Narxlarni belgilaş": oxirgi kirim narxi, amaldagi va yangi narx; tugmalar - hamma tovar, foizga özgartiriş, kirim narxi + foiz; kirim asosida; bosma narxlar röyxati |
| `Report.PriceList` | amaldagi narxlar, hisoblanadigan turlar ham |
| Konstantalar | `main_price_type`, `pos_price_type` (kassa), `use_price_types` (opsiya, standart öçiq) |
| `price_type` maydoni | `Counterparties`, `Contracts`, `Sale`, `CustomerOrder` |

Narx tartibi: hujjatdagi tur (şartnoma -> xaridor -> asosiy) -> registrdagi narx hujjat sanasiga -> faqat asosiy turda
oxirgi kirim narxi + standart ustama. Kod - `modules/pricing.tengo`.

## 2. Çegara holatlari

- Xaridor yoki şartnoma almaşganda qatorlar faqat narx turi boşqa bölsa qayta hisoblanadi (qölda kiritilgan narx saqlanadi).
- Buyurtma asosidagi sotuvda narx buyurtmadagiça qoladi.
- 0 narx - narx bekor qilingan. Manfiy narx, takror tovar, hisoblanadigan turga narx rad etiladi.
- Valyutadagi hujjatda söm narxi hujjat kursiga bölinadi.
- Opsiya öçiq: tur maydonlari yaşirin, faqat asosiy tur işlaydi (xaridordagi tur ham hisobga olinmaydi).

## 3. Çeklovlar

- Narxlar faqat sömda (turning öz valyutasi yöq).
- Sotuvçi narxni qölda özgartira oladi; eng past narx nazorati yöq.
- Narx taşkilot böyiça farqlanmaydi.

## 4. Tekşiruv

`configs/savdo/tests/price_types.tengo` (62 tekşiruv).
