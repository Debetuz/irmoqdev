# Tovar sotuvi

Hujjat xaridorga tovar sotilişini rasmiylaştiradi. Raqam avtomatik beriladi (`SOT-...`).

## Qanday töldiriş

1. **Xaridor** va **Ombor**ni tanlang (asosiy ombor sozlamalardan olinadi).
2. Sotuv buyurtma böyiça bölsa - **Xaridor buyurtmasi**ni körsating: zaxiradagi tovar zaxiradan çiqariladi.
3. **Tovarlar** jadvalida tovar, miqdor va narxni kiriting. Summa va QQS tovar stavkasi böyiça hisoblanadi.
4. **Saqlaş va ötkaziş** tugmasini bosing.

## Ötkaziş nima qiladi

- Tovarni ombordan **FIFO** usulida (avval eng eski partiyalar) hisobdan çiqaradi va tannarxni hisoblaydi.
- Xaridor qarzini oşiradi va yalpi foydani yozadi.
- Ombordagi miqdordan ortiqça sotişga yöl qöymaydi (boşqa buyurtmalar zaxirasi hisobga olinadi, joriy kun hujjatlari uçun).

## Köp uçraydigan xatolar

- **Omborda yetarli emas** - omborda kerakli miqdor yöq; qoldiq va zaxiralarni tekşiring. Bir neçta tovar yetmasa, xabarda hammasi sanab ötiladi.
- **Aylanmadan soliq rejimida QQS bölmaydi** - taşkilot hujjat sanasida aylanmadan soliqda. **QQSni qayta hisoblaş** tugmasini bosing.
- **Qatorda QQS stavkasi yöq** - taşkilot hujjat sanasida QQS tölovçi. **QQSni qayta hisoblaş** tugmasini bosing; QQSsiz tovarga 0 yozing.
- **Soliq rejimi belgilanmagan** - **Sozlamalar** bölimida **Soliq rejimini belgilaş** hujjatini kiriting.

Bosma şakllar: **Çiqim yuk xati** va **Hisob-faktura**. Kirim yoki buyurtma asosida sotuvni manba hujjat formasidagi **Asosida kiritiş** tugmasi bilan yaratiş mumkin.
