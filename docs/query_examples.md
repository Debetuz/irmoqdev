# Сўров мисоллари: 1С — OneBase — IRMOQ

Учта оддий сўров, ҳар бири тўртта кўринишда:

1. **1С** — хотирадан ёзилган, ЭТИБОР: текширилмаган.
2. **OneBase** — кодидан ва тестларидан текширилган (`_git_backup/ext/onebase`).
3. **IRMOQ тилсиз** — сўров тилини ишлатмайдиган усул (`source:` манбали ҳисобот YAML ёки API).
4. **IRMOQ тил** — сўров тили (`docs/query_language.md`). Сўровлар консолида, `query:` манбали ҳисоботда ва скриптда (`query.run`)
   бажарилади; `query/docs_test.go` шу файлдаги ` ```irmoq ` блокларини демо схемада SQLite ва PostgreSQL'да бажариб кўради.

Демо схема: `Catalog.Items` (title, unit, price), `Catalog.Counterparties` (title, tin), `Register.Stock`
(ўлчов `item`, ресурс `quantity`), `Document.Expense` (supplier, account, amount).

---

## 1-мисол. Оддий танлаш: нархи берилгандан юқори товарлар

**1С**
```text
ВЫБРАТЬ
    Номенклатура.Наименование КАК Наименование,
    Номенклатура.Цена КАК Цена
ИЗ
    Справочник.Номенклатура КАК Номенклатура
ГДЕ
    Номенклатура.Цена >= &МинЦена
УПОРЯДОЧИТЬ ПО
    Номенклатура.Наименование
```

**OneBase** — худди шундай, лекин тақсимот қисқароқ: майдонни жадвал номисиз ёзиш мумкин
(`examples/callcenter/src/Телефония.page.os`: `ВЫБРАТЬ Ссылка КАК Ид, Наименование, Телефон ИЗ Справочник.Клиент УПОРЯДОЧИТЬ ПО Наименование`).
```text
ВЫБРАТЬ Наименование, Цена
ИЗ Справочник.Номенклатура
ГДЕ Цена >= &МинЦена
УПОРЯДОЧИТЬ ПО Наименование
```

**IRMOQ тилсиз** — `source:` ҳисобот YAML. Шарт (`Цена >= …`) ЙЎҚ: бу йўлда decimal бўйича оралиқ фильтр йўқ, фақат тенглик.
```yaml
kind: report
name: ItemPrices
source: Catalog.Items
columns: [title, price]
sort:
  - field: price
    desc: true
```

**IRMOQ тил**
```irmoq
SELECT i.title, i.price
FROM Catalog.Items AS i
WHERE i.price >= &MinPrice
ORDER BY i.title
```

---

## 2-мисол. Санага қолдиқ (виртуал жадвал)

**1С**
```text
ВЫБРАТЬ
    Остатки.Номенклатура КАК Номенклатура,
    Остатки.КоличествоОстаток КАК Остаток
ИЗ
    РегистрНакопления.ТоварыНаСкладах.Остатки(&НаДату) КАК Остатки
ГДЕ
    Остатки.КоличествоОстаток > 0
```

**OneBase** — виртуал жадвал шу шаклда (`docs/dsl-reference.md`: «поля-ресурсы получают суффикс Остаток»):
```text
ВЫБРАТЬ Номенклатура, КоличествоОстаток
ИЗ РегистрНакопления.ОстаткиТоваров.Остатки(&НаДату)
ГДЕ КоличествоОстаток > 0
```

**IRMOQ тилсиз** — API. `hide_zero` фақат нол қолдиқларни яширади, «> 0» шартини (манфийларни ҳам) бу йўлда бера олмаймиз.
```text
GET /api/v1/registers/Stock/balances?as_of=2026-09-30T23:59:59Z&hide_zero=true
```

**IRMOQ тил** — виртуал жадвал ягона қолдиқ генераторига (жамланмалар билан) уланган. Устун номи `<ресурс>_balance`
(OneBase'даги «суффикс» қоидаси).
```irmoq
SELECT s.item, s.quantity_balance AS balance
FROM Register.Stock.Balance(&AsOf) AS s
WHERE s.quantity_balance > 0
```

---

## 3-мисол. JOIN + гуруҳлаш + якун: таъминотчилар бўйича харажат

**1С**
```text
ВЫБРАТЬ
    Контрагенты.Наименование КАК Поставщик,
    СУММА(Расход.Сумма) КАК Итого
ИЗ
    Документ.Расход КАК Расход
        ВНУТРЕННЕЕ СОЕДИНЕНИЕ Справочник.Контрагенты КАК Контрагенты
        ПО Расход.Поставщик = Контрагенты.Ссылка
ГДЕ
    Расход.Проведен
СГРУППИРОВАТЬ ПО
    Контрагенты.Наименование
ИМЕЮЩИЕ
    СУММА(Расход.Сумма) > 0
УПОРЯДОЧИТЬ ПО
    Итого УБЫВ
ИТОГИ
    СУММА(Итого)
ПО
    ОБЩИЕ
```

**OneBase** — JOIN, агрегатлар, `ИМЕЮЩИЕ` бор (`internal/query/query_test.go`). **`ИТОГИ` йўқ**: `query.go`да умуман учрамайди;
якунлар сўровда эмас, ҳисобот қатламида («лайт-СКД», `Plans/59`). `Проведен` майдони номи текширилмади, шунинг учун ГДЕ'сиз:
```text
ВЫБРАТЬ
    Контрагент.Наименование КАК Поставщик,
    СУММА(Расход.Сумма) КАК Итого
ИЗ Документ.Расход КАК Расход
    ВНУТРЕННЕЕ СОЕДИНЕНИЕ Справочник.Контрагент КАК Контрагент
    ПО Расход.Поставщик = Контрагент.Ссылка
СГРУППИРОВАТЬ ПО Контрагент.Наименование
ИМЕЮЩИЕ СУММА(Расход.Сумма) > 0
УПОРЯДОЧИТЬ ПО Итого УБЫВ
```

**IRMOQ тилсиз** — `source:` ҳисобот YAML. Таъминотчи номи ҳавола сифатида автоматик кўринади, лекин бу йўлда JOIN, `HAVING` ва
«ўтказилган» (`posted`) бўйича фильтр йўқ (манбада ҳужжатнинг фақат сарлавҳа майдонлари бор) — булар керак бўлса `query:` ҳисобот ёзилади. «Жами» қатори — `totals` дан.
```yaml
kind: report
name: ExpenseBySupplier
source: Document.Expense
group_by: [supplier]
totals: [amount]
sort:
  - field: amount
    desc: true
```

**IRMOQ тил** — тўлиқ шакл (JOIN билан):
```irmoq
SELECT c.title AS supplier, SUM(e.amount) AS total
FROM Document.Expense AS e
  INNER JOIN Catalog.Counterparties AS c ON e.supplier = c.id
WHERE e.posted
GROUP BY c.title
HAVING SUM(e.amount) > 0
ORDER BY total DESC
TOTALS SUM(total) BY OVERALL
```

Қисқа шакл — ҳавола бўйлаб нуқта билан ўтиш (яширин JOIN, кўп погонали ҳам бўлади: `e.supplier.group.title`):
```irmoq
SELECT e.supplier.title AS supplier, SUM(e.amount) AS total
FROM Document.Expense AS e
WHERE e.posted
GROUP BY e.supplier.title
```

---

## Хулоса

| | 1С | OneBase | IRMOQ тилсиз | IRMOQ тил |
|---|---|---|---|---|
| Калит сўзлар | русча | русча (+ инглизча «ўтказиш») | — | инглизча |
| JOIN, ички сўров, UNION | ҳа | ҳа | йўқ | ҳа |
| Ҳавола бўйлаб нуқта | кўп погона | **бир погона** | ҳисоботда ном автоматик | кўп погона |
| Виртуал жадваллар | ҳа | ҳа | API'да қолдиқ/айланма | ҳа (мавжуд генераторлар) |
| `ИТОГИ` (`TOTALS`) | ҳа | йўқ | ҳисобот «Жами» | ҳа |
| Decimal аниқлиги | аниқ | SQLite'да float хавфи | аниқ | аниқ (мажбурий) |
| Кимга SQL кўринади | йўқ | йўқ (лекин SQL сатрини ясайди) | йўқ | йўқ (нейтрал дарахт) |

## Қабул қилинган қарорлар (2026-09-20, тилнинг ўзида бажарилган)

1. **Ўчириш белгиси (`deleted`)** — 1С'дагидек КЎРИНАДИ: сўров уни автоматик яширмайди, керак бўлса `WHERE NOT x.deleted` ёзилади
   (ҳисоботнинг `source:` йўли эса ҳамон автоматик яширади — у бошқа қатлам).
2. **Қолдиқ устуни номи** — `<ресурс>_balance` (OneBase суффикси).
3. **Ҳужжат тизим майдонлари** — `e.posted`, `e.deleted`, `e.number`, `e.state` номи билан очиқ.

## Қўшимча мисол: «Қолдиқ ва айланмалар» (1С `ОстаткиИОбороты`, 2026-09-24)

Бир сўровда бошланғич қолдиқ, давр кирими/чиқими ва охирги қолдиқ — жамланма (`totals`) ёқилган бўлса ундан, бўлмаса
ҳаракатлардан ҳисобланади (натижа бир хил):

```irmoq
SELECT i.title AS tovar,
       r.quantity_opening AS boshi,
       r.quantity_receipt AS kirim,
       r.quantity_expense AS chiqim,
       r.quantity_closing AS oxiri
FROM Register.Stock.BalanceAndTurnover(&From, &To) AS r
JOIN Catalog.Items AS i ON r.item = i.id
ORDER BY tovar
TOTALS SUM(kirim) AS jami_kirim, SUM(chiqim) AS jami_chiqim BY OVERALL
```

## Қўшимча мисол: ҳужжат қаторларини қолдиқ билан солиштириш (1С'да `ПОМЕСТИТЬ` қилинган жадвал параметри, 2026-12-31)

`&Rows` - скрипт ёки API берган қаторлар (`{Rows: rows, AsOf: ...}`). Устун турлари сўровнинг ўзида ёзилади:

```irmoq
SELECT r.item.title AS tovar, r.qty AS kerak, COALESCE(b.quantity_balance, 0) AS bor
FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r
  LEFT JOIN Register.Stock.Balance(&AsOf, item IN (SELECT x.item FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS x)) AS b ON b.item = r.item
WHERE COALESCE(b.quantity_balance, 0) < r.qty
ORDER BY tovar
```
