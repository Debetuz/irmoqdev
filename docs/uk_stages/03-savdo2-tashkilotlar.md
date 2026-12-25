# Bosqiç kartasi: Savdo 2.0, 1-bosqiç - taşkilotlar (reja 0.3, qaror С1(a))

Sana: 2026-12-25. Konfiguratsiya: `configs/savdo` 2.0.0, platforma 0.58.

## 1. Nima qöşildi

| Obyekt | Tafsilot |
|---|---|
| `Catalog.Organizations` | nomi, STIR/JŞŞIR, soliq rejimi (böş - konstanta), rahbar, boş hisobçi |
| Konstantalar | `main_organization` (asosiy taşkilot), `use_organizations` (opsiya, standart öçiq) |
| `org` ölçovi | Stock, Batches, Reserves, Cash, CashFlow, CurrencyCash, Settlements, CurrencySettlements, GrossProfit, Losses, VatTurnover, FxDifferences |
| `org` sarlavha maydoni | 12 hujjat; ixtiyoriy, böş bölsa asosiy taşkilot (`modules/org.tengo`) |
| `Warehouses.org` | kassa çeklari qaysi taşkilotniki (kassa -> ombor -> taşkilot) |
| Migratsiya | `migrations/2_0_0.tengo`: taşkilot yaratiladi, eski harakat va hujjatlar unga yoziladi |

`OrdersToShip`, `OrdersToReceive`, `Returnable` ga ölçov qöşilmadi: ular hujjat (buyurtma, sotuv) kesimida, hujjatning
özida taşkilot bor.

## 2. Çegara holatlari

- Bitta omborda ikki taşkilot tovari bölişi mumkin: qoldiq, FIFO partiyasi va rezerv faqat öz taşkilotidan olinadi.
- Boşqa taşkilotning buyurtmasi asosida sotuv va boşqa taşkilot sotuviga qaytariş rad etiladi.
- Buyurtma yopilganda rezerv qaysi taşkilotda bölsa, şundan yeçiladi.
- Soliq rejimi taşkilotdan, unda körsatilmagan bölsa konstantadan. QQS faqat QQS tölovçi taşkilotda yoziladi.
- Opsiya öçiq: `org` formada, röyxatda, registrda, hisobot ustuni va filtrida körinmaydi.

## 3. Çeklovlar

- Maʼlumot migratsiyasi faqat SQLite'da (dastur va `irmoq run -apply-ddl`). PostgreSQL'da yangi bazada asosiy taşkilotni
  qölda yaratib, konstantaga qöyiş kerak; mavjud 1.8.0 PostgreSQL bazasini 2.0.0 ga ötkaziş yöli hali yöq.
- Taşkilotlar orasida tovar va pul uzatiş hujjati yöq (sotuv va kirim bilan qilinadi).
- Çop etiladigan şakllarda sotuvçi taşkilot hali yöq.
- Pullik naşr (`savdo-boshqaruv`, 1.8.0) Savdo 2.0 bilan işlamaydi: naşr muzlatilgan.

## 4. Tekşiruv

`configs/savdo/tests/organizations.tengo` (28 tekşiruv), `standalone` moslik namunalari (Savdo 1.0.0 - 1.8.0 bazalari
oçiladi), 1.8.0 bazasi haqiqiy `Savdo.exe` da oçilib, brauzerda opsiya öçiq va yoqiq holatda körildi.
