# packages/period_close - oyni yopiş

Moliyaviy natija hisoblari (daromad, xarajat, tannarx) qoldiğini yakuniy natija hisobiga (masalan 9910)
ötkazadi; yil oxirida natija hisobi qoldiği taqsimlanmagan foyda hisobiga (masalan 8710) ötadi. Yopiş
guruh böyiça: dasturda qoşilgan yangi hisob guruh içida bo'lsa, u ham avtomatik yopiladi.

## Ulaş

```yaml
# app.yaml
packages: [period_close]
```

Paket `Document.PeriodClose` (`YOP-`) va `modules/period_close.tengo` (`close(ctx)`) beradi. Qaysi
registr, qaysi hisoblar rejasi va qaysi guruhlar - dastur `document_extension` orqali aytadi:

```yaml
# extensions/period_close_journal.yaml
kind: document_extension
name: PeriodCloseJournal
extends: PeriodClose
post_ledgers: [Journal]
script_inline: |
  import("period_close").close({query: query, decimal: decimal, reject: reject, ledger: entries.Journal,
      balances: ledger_balances.Journal, chart: "Management", period: period,
      groups: ["acc_9000", "acc_9100", "acc_9400"], result: "acc_9910",
      year_end: header.year_end, retained: "acc_8710"})
```

## close(ctx)

| Maydon | Nima |
|---|---|
| `query`, `decimal`, `reject` | şu nomdagi global'lar (modul global'larni körmaydi) |
| `ledger` | `entries.<Registr>` |
| `balances` | `ledger_balances.<Registr>` |
| `chart` | hisoblar rejasi nomi |
| `period` | hujjat sanasi; şu sanagacha (şu sana ham) qoldiqlar olinadi |
| `groups` | yopiladigan guruhlar (nom yoki kod) |
| `result` | yakuniy natija hisobi; guruh içida bo'lsa ham yopilmaydi |
| `year_end`, `retained` | `true` bo'lsa natija hisobi qoldiği `retained` ga ötadi |
| `resource` | ixtiyoriy, summa resursi (standart `amount`) |

Har hisob qoldiği subkonto böyiça alohida yopiladi: debet qoldiq - Dt natija / Kt hisob, kredit qoldiq -
Dt hisob / Kt natija. Natija: `{entries, result, retained}`.

## Qoidalar

- Hujjat oy oxirgi sanasi bilan ötkaziladi.
- Ötkazilgaç oy qulflanadi (1.1.0, `closes_period: true`): taqiqlaş sanasi hujjat kuniga qöyiladi, şu kungaça bölgan
  hujjat ötmaydi, özgarmaydi va bekor qilinmaydi (409 `period_locked`).
- Ketma-ketlik buzilgan bölsa (orqa sanali hujjatdan keyin) oy yopilmaydi (409 `sequence_broken`): avval uni tiklang
  (`/api/v1/repost`).
- Yopilgan oyni tuzatiş: yopişni bekor qiling (faqat eng oxirgi yopilgan oy), hujjatni tuzating, ketma-ketlikni tiklang,
  oyni qayta yoping.
- Qayta ötkazişdan oldin hujjat bekor qilinadi, şuning uçun öz provodkalarini körmaydi.
- Natija hisobi va taqsimlanmagan foyda hisobi barg hisob bo'lişi kerak.

Eng kiçik namuna: `examples/period-close-mini` (xarajat moddasi hisobi `query.account` bilan, `in_hierarchy`
tanlov filtri, oyni va yilni yopiş testi).
