# Этап картаси: Ф1.4–Ф1.7 (Ҳисоб-китоблар, Даромад-харажатлар, Счёт хариталаш)

Сана: 2026-12-02. Манба: `E:\Cursor\1С УК 17.1 XML\Documents\РасходнаяНакладная`, `ПриходнаяНакладная`, `Взаимозачет`, `ДополнительныеРасходы`.

## 1. Ҳаракатлар жадвали (УК → IRMOQ)

| Регистр | Тур | Ўлчовлар | Ресурслар | Изоҳ |
|---|---|---|---|---|
| `CustomerSettlements` | balance | `org`, `counterparty`, `contract`, `document` (П10 `Document.*`), `settlement_type` (`debt`/`advance`) | `amount`, `amount_cur` | ЎзР БҲМС 21: 4010 / 6310 |
| `SupplierSettlements` | balance | `org`, `counterparty`, `contract`, `document` (П10 `Document.*`), `settlement_type` (`debt`/`advance`) | `amount`, `amount_cur` | ЎзР БҲМС 21: 6010 / 4310 |
| `IncomeExpenses` | turnover | `org`, `department`, `business_line`, `item_ie` (`IncomeExpenseItems`) | `income`, `expense` | УК `ДоходыИРасходы` ўхшаши |
| `AccountMapping` | info (даврий эмас) | `object_kind`, `object_id` | `account` (`ChartOfAccounts.Accounting`) | И7: счёт хариталаш маълумотда |

## 2. Ўзбекистон нормасига солиштириш
- ҚҚС ставкаси ЎзР Солиқ кодекси 258-моддаси бўйича **12%** (Россиянинг 20% ва 10% ставкалари олинмайди).
- Шартнома ва ҳужжат кесимидаги аванс/қарз ажратилиши (4010 vs 6310, 6010 vs 4310) БҲМС 21 баланс ҳисоботи учун тўғри ажратилган қолдиқни беради.

## 3. Чегара ҳолатлари
- Ҳар бир ҳужжат (`Document.*` П10) ёзилишидан олдин мавжудлиги текширилади.
- `IncomeExpenses` да манфий даромад/харажат ўрнига `movement_kind: expense` (сторно) ишлатилади.
