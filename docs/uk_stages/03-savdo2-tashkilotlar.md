# Bosqiç kartasi: Savdo 2.0, 1-bosqiç - taşkilotlar (reja 0.3, qaror С1(a))

Sana: 2026-12-25. Konfiguratsiya: `configs/savdo` 2.0.0, platforma 0.58.

## 1. Nima qöşildi

| Obyekt | Tafsilot |
|---|---|
| `Catalog.Organizations` | nomi, STIR/JŞŞIR, rahbar, boş hisobçi |
| Konstantalar | `main_organization` (asosiy taşkilot), `use_organizations` (opsiya, standart öçiq) |
| `org` ölçovi | Stock, Batches, Reserves, Cash, CashFlow, CurrencyCash, Settlements, CurrencySettlements, GrossProfit, Losses, VatTurnover, FxDifferences |
| `org` sarlavha maydoni | 12 hujjat; ixtiyoriy, böş bölsa asosiy taşkilot (`modules/org.tengo`) |
| `Warehouses.org` | kassa çeklari qaysi taşkilotniki (kassa -> ombor -> taşkilot) |
| Migratsiya | `migrations/2_0_0.tengo`: yangi bazada asosiy taşkilot yaratiladi |

`OrdersToShip`, `OrdersToReceive`, `Returnable` ga ölçov qöşilmadi: ular hujjat (buyurtma, sotuv) kesimida, hujjatning
özida taşkilot bor.

## 2. Çegara holatlari

- Bitta omborda ikki taşkilot tovari bölişi mumkin: qoldiq, FIFO partiyasi va rezerv faqat öz taşkilotidan olinadi.
- Boşqa taşkilotning buyurtmasi asosida sotuv va boşqa taşkilot sotuviga qaytariş rad etiladi.
- Buyurtma yopilganda rezerv qaysi taşkilotda bölsa, şundan yeçiladi.
- Soliq rejimi taşkilot va sana böyiça (Savdo 2.1: `TaxRegimeSetup` hujjati, `TaxRegimes` registri). QQS faqat QQS tölovçi taşkilotda yoziladi.
- Opsiya öçiq: `org` formada, röyxatda, registrda, hisobot ustuni va filtrida körinmaydi.

## 3. Çeklovlar

- Maʼlumot migratsiyasi dasturda va yangi bazada (`irmoq run -apply-ddl`; 0.61 dan PostgreSQL'da ham) bajariladi. Avvalroq
  yaratilgan PostgreSQL bazasida asosiy taşkilotni qölda yaratib, konstantaga qöyiş kerak.
- Savdo 1.x bazasi 2.0 da oçilmaydi (Ibrohim, 2026-12-25: hali mijoz yöq). Birinçi mijoz paydo bölganda qayta köriladi.
- Taşkilotlar orasida tovar va pul uzatiş hujjati yöq (sotuv va kirim bilan qilinadi).
- Çop etiladigan şakllarda sotuvçi taşkilot hali yöq.
- Pullik naşr (`savdo-boshqaruv`, 1.8.0) Savdo 2.0 bilan işlamaydi: naşr muzlatilgan.

## 4. Tekşiruv

`configs/savdo/tests/organizations.tengo` (29 tekşiruv), `standalone` `TestSavdo_NewDatabase`; haqiqiy `Savdo.exe` da
brauzerda opsiya öçiq va yoqiq holatda körildi.
