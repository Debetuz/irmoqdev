# packages/fiscal - fiskal provayder adapterlari

Konfiguratsiyaga boğliq emas: kassa hujjatingiz qanday bo'lmasin, fiskal çekni şu adapterlar orqali
çiqarasiz. Umumiy tavsif - [docs/kassa.md](../../docs/kassa.md).

## Neytral çek

```
{provider: "saraf" | "test",
 settings: {url, token, company_name, company_inn, staff_name},
 order: "K-000012",
 items: [{name, barcode, ikpu, package_code, label, quantity, amount, discount, vat_percent}],
 cash, card,
 refund: {terminal, seq, time, sign}}          // faqat qaytarişda: asl çek natijasi
```

`quantity`, `amount`, `discount`, `vat_percent`, `cash`, `card` - Decimal. `amount` - qator summasi
çegirmagaça. Amallar: `sale`, `refund`, `close_shift`.

```tengo
fiscal := import("fiscal")
p := fiscal.prepare(decimal, "sale", cek)        // {request} | {result} | {fail}
f := fiscal.parse(provayder, "sale", response)   // {ok, result} | {fail} | {unknown}
// result: {terminal, seq, time, sign, qr} yoki close_shift uçun {report}
```

`fail` - tizim rad etdi (qayta yuboriş xavfsiz), `unknown` - çek çiqqan-çiqmagani aniq emas.
(`error` kaliti ataylab işlatilmaydi: Tengo kalit sözi.)

## Adapterlar

| Provayder | Fayl | Izoh |
|---|---|---|
| `test` | `modules/fiscal_test.tengo` | so'rovsiz, belgi `TEST-<raqam>`. Haqiqiy çek çiqmaydi |
| `saraf` | `modules/fiscal_saraf.tengo` | Saraf Fiscal lokal API, docs.saraf.uz/fiscal |

### Saraf Fiscal

- `POST http://127.0.0.1:8350/api/v1/receipt` (port Saraf Fiscal sozlamasida özgaradi), `method`:
  `sale`, `refund`, `closeZreport`. Token - tanada `token`.
- Pul - tiyinda, miqdor - mingdan birda, butun son (`.to_int()`); `price` - qator summasi (narx emas);
  `vat` - çegirmadan keyingi summadan QQS (summa QQS bilan): `summa * stavka / (100 + stavka)`.
- Javob doim HTTP 200: `{"error": false, "message": {terminalId, receiptSeq, dateTime, fiscalSign,
  qrCodeURL}}` yoki `{"error": true, "message": "..."}`.
- Qaytariş: `refundInfo` - asl çek javobidagi 4 qiymat.
- Hujjatda takroriy so'rovdan himoya yöq: javob kelmasa natija noma'lum (docs/kassa.md).

## Yangi provayder qöşiş

1. `modules/fiscal_<nom>.tengo`: `prepare(decimal, op, cek)` va `parse(op, response)` - yuqoridagi
   natija şakllari bilan.
2. `modules/fiscal.tengo` dagi `adapter()` ga bitta qator.
3. Kassa kartoçkasidagi `provider` röyxatiga qiymat (packages/kassa).
4. Soxta server bilan Go testi: `api/kassa_package_test.go` namunasi.
