# Bosqiç kartasi: Savdo 2.0, 1-bosqiç - öramlar (reja 1.2)

Sana: 2026-12-25. Konfiguratsiya: `configs/savdo` 2.0.0, platforma 0.58.

## 1. Nima qöşildi

| Obyekt | Tafsilot |
|---|---|
| `Catalog.ItemUnits` | `owner: Items`; nomi va öramdagi asosiy birliklar soni (`ratio`) |
| `pack` maydoni | `Purchase`, `Sale`, `CustomerReturn`, `CustomerOrder`, `SupplierOrder`, `Transfer`, `WriteOff` qatorlarida |
| Konstanta | `use_packs` (opsiya, standart öçiq) |
| `modules/units.tengo` | `base` (ötkazişda asosiy birlikdagi miqdor), `rest_lines` (buyurtmaning qolgan qismi), `own`, `ratio`, `used` |

Qatordagi miqdor, narx va buyurtma rezervi öramda; registrlar doim asosiy birlikda. Summa = miqdor x narx (öramda),
şuning uçun dona narxiga böliş yaxlitlaşi summaga tuşmaydi.

## 2. Çegara holatlari

- Begona tovar örami, nol miqdor, asosiy birlikda 3 xonadan ortiq kasr - ötkaziş rad etiladi.
- Qatorda tovar almaşsa öram tozalanadi; öram almaşsa narx yangi öramniki böladi (sotuv, ikkala buyurtma).
- Buyurtma asosida: qatorlar öz örami va narxi bilan; quti qisman jönatilgan bölsa qolgani asosiy birlikda.
- Işlatilgan öramning miqdori va tovari özgarmaydi (qoralamada bölsa ham).
- Oxirgi kirim narxi öramdan asosiy birlikka keltiriladi - ustama va "Narxlarni belgilaş" töğri işlaydi.

## 3. Çeklovlar

- Öramning alohida narxi yöq: quti narxi = dona narxi x 12 (hujjatda qölda özgartiriladi).
- Inventarizatsiya, kassa va Telegram bot asosiy birlikda. Quti ştrix-kodi - reja 1.12.
- Opsiya öçirilsa ustun yaşirinadi, lekin eski hujjatdagi miqdor öramda qoladi.

## 4. Tekşiruv

`configs/savdo/tests/packs.tengo` (45 tekşiruv); `api/savdo_packs_test.go` - SQLite va PostgreSQL.
