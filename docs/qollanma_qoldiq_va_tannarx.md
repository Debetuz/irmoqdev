# Қолдиқ назорати ва таннарх: дастур тузувчи учун қўлланма

Бу қўлланма IRMOQ платформасида омбор, савдо ёки касса дастурини тузаётганлар учун. Унда икки савол ечилади: товар ёки пул
етмаса ҳужжатни қандай тўхтатиш ва сотилган товарнинг таннархини қандай ҳисоблаш. Ҳамма намуна синов конфигурациясида
ишга туширилган.

Ҳамма етишмовчилик битта хабарда чиқиши IRMOQ 0.61.0 дан бошлаб ишлайди. 0.60 да фақат биринчиси кўринади, қолган ҳаммаси
бир хил.

## 1. Икки савол, икки ечим

| Савол | Ечим | Қаерда ёзилади |
|---|---|---|
| Товар (пул) **етадими**? | `non_negative: true` | регистр YAML файлида, битта қатор |
| Сотилган товар **неча сўмга тушган**? | ФИФО партиялари ёки ўртача қиймат | ҳужжатнинг ўтказиш скриптида |

Бу икки иш бир-бирининг ўрнини босмайди. Миқдорни платформа текширади, таннархни эса скрипт ҳисоблайди.

Янги қолдиқ регистри қўшаётганда шу схема бўйича танланг:

```mermaid
flowchart TD
    A{"Қолдиқ манфий бўлиши мумкинми?"} -->|"ҳа: қарз, ҳисоб-китоб"| B["non_negative: false"]
    A -->|"йўқ: товар, касса, банк"| C{"Таннарх ҳисобланадими?"}
    C -->|"йўқ"| D["non_negative: true<br>скриптда текширув йўқ"]
    C -->|"ҳа"| E["non_negative: true<br>+ ФИФО ёки ўртача скрипти"]
```

## 2. Миқдор назорати: битта қатор

```yaml
# registers/stock.yaml
kind: register
name: Stock
type: balance
dimensions:
  - {name: item, type: ref, ref: Catalog.Items}
  - {name: warehouse, type: ref, ref: Catalog.Warehouses}
lock_order: [item, warehouse]
resources:
  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}
```

| Қиймат | Маъноси | Қачон |
|---|---|---|
| `non_negative: true` | қолдиқ манфий бўлса, амал рад этилади | товар, касса, банк, партия |
| `non_negative: false` | назорат йўқ, бу онгли танлов | қарзлар, ҳисоб-китоблар |
| `non_negative: {unless: <константа>}` | мантиқий (`bool`) константа ёқилса, назорат ўчади | "минусга рухсат" созламаси керак бўлса |

Ҳеч нарса ёзилмаса, назорат бўлмайди. Бундай ресурсларни `irmoq check` рўйхат қилиб кўрсатади.

### Платформа нима қилади

```mermaid
flowchart LR
    A["Скрипт<br>ҳаракатлар рўйхатини тузади"] --> B["Калитларни қулфлаш<br>(товар, омбор)"]
    B --> C["Ҳаракатни ёзиш"]
    C --> D{"Манфий қолдиқ борми?"}
    D -->|"йўқ"| E["Сақлаш"]
    D -->|"бор"| F["Ҳаммасини бекор қилиш,<br>етмаганларни айтиш"]
```

Аввал ҳаракат ёзилади, кейин натижа текширилади. Ҳаммаси битта транзакцияда: қолдиқ етмаса, ҳужжатдан ҳеч нарса
ёзилиб қолмайди.

- **Уч ҳолатда ишлайди:** ўтказишда, ўтказишни бекор қилишда ва ўтказилган ҳужжатни таҳрирлашда. Масалан, сотиб бўлинган
  товарнинг киримини бекор қилиб бўлмайди.
- **Фақат шу амал камайтирган қолдиқ текширилади.** Базада эски манфий қолдиқ бўлса ҳам, уни тўғрилайдиган кирим ўтади.
- **Бир вақтда икки сотувчи** охирги донани сотса, биттаси ўтади, иккинчиси рад этилади.
- **Орқа санали ҳужжат** ҳозирги қолдиқ бўйича текширилади. Ҳозир етса, лекин ўша санада етмаган бўлса, ҳужжат ўтади ва
  фойдаланувчи огоҳлантириш кўради: кирим вақтини текшириш керак.

### Фойдаланувчи нима кўради

Етмаган ҳамма товар битта хабарда, ҳар бири алоҳида қаторда чиқади:

```text
«Қаҳва», «Асосий омбор»да етмайди: Миқдор, етишмаяпти 2
«Шакар», «Асосий омбор»да етмайди: Миқдор, етишмаяпти 2
```

Номлар `synonyms` дан олинади ва фойдаланувчи тилида чиқади. Ўнтадан ортиғи "яна N та" деб қисқартирилади. API да шу рўйхат
`info.shortages` майдонида, жами сони `info.shortages_total` да.

## 3. Скриптда миқдор текширувини ёзманг

```go
// Ортиқча: платформа шуни ўзи қилади
bal := balances.Stock.get({item: row.item, warehouse: header.warehouse})
if bal.quantity < qty { reject("Қолдиқ етмайди") }
```

Бундай текширувнинг уч камчилиги бор:

- ўтказишни бекор қилишда скрипт ишламайди, демак текширув ҳам йўқ;
- `reject` биринчи товарда тўхтайди, қолган етмаганлар кўринмайди;
- бир товар икки қаторда келса, миқдорларни олдин ўзингиз йиғишингиз керак.

Скриптда текширув фақат қоида қолдиқдан кенгроқ бўлса керак: масалан, бошқа буюртмага резерв қилинган товарни сотмаслик ёки
мижознинг кредит лимити. Савдо конфигурацияси сотувда айнан резерв учун текширади (`configs/savdo/documents/sale.yaml`).

## 4. Таннарх: ФИФО

Энг эски партия биринчи сотилади. Партия кирим санаси билан ажратилади, шунинг учун алоҳида регистр керак:

```yaml
# registers/batches.yaml
kind: register
name: Batches
type: balance
dimensions:
  - {name: item, type: ref, ref: Catalog.Items}
  - {name: warehouse, type: ref, ref: Catalog.Warehouses}
  - {name: batch_date, type: timestamp}
lock_order: [item, warehouse, batch_date]
lock_by: [item, warehouse]        # скрипт товарнинг ҳамма партиясини ўқийди, қулф ҳам шу даражада
resources:
  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}
  - {name: amount, type: decimal, precision: 18, scale: 2, non_negative: true}
```

Кирим ҳужжати `Stock` га миқдорни, `Batches` га миқдор, сумма ва `batch_date: period` ни ёзади. Сотув ҳужжати:

```go
// documents/sale.yaml, post_registers: [Stock, Batches, Profit]
zero := decimal("0")
lots := {}
for row in rows {
    qty := decimal(row.quantity)
    // 1) Миқдор: текширув йўқ, платформа ўзи текширади (non_negative).
    movements.Stock.add({movement_kind: "expense", item: row.item, warehouse: header.warehouse, quantity: qty})
    // 2) Партиялар, энг эскиси биринчи. Бир товар икки қаторда келса, рўйхат давом этади.
    if is_undefined(lots[row.item]) {
        list := []
        for p in balances.Batches.list({item: row.item, warehouse: header.warehouse}) {
            if p.quantity > zero { list = append(list, {batch_date: p.batch_date, quantity: p.quantity, amount: p.amount}) }
        }
        lots[row.item] = list
    }
    left := qty
    cost := zero
    for p in lots[row.item] {
        if left.is_zero() { break }
        if p.quantity.is_zero() { continue }
        q := p.quantity
        a := p.amount                 // партия охиригача олинса, қолган сумма тўлиқ кетади
        if q > left {
            q = left
            a = (p.amount * q / p.quantity).round(2)
        }
        movements.Batches.add({movement_kind: "expense", item: row.item, warehouse: header.warehouse,
            batch_date: p.batch_date, quantity: q, amount: a})
        p.quantity = p.quantity - q
        p.amount = p.amount - a
        cost = cost + a
        left = left - q
    }
    movements.Profit.add({movement_kind: "receipt", item: row.item, cost: cost})
}
```

**Партия етмаса нима бўлади?** Скрипт борини олади ва тўхтамайди. `Stock` га эса тўлиқ миқдор ёзилган, шунинг учун платформа
ҳужжатни рад этади ва етмаган ҳамма товарни айтади.

**Диққат.** Бу усул `Stock` да `non_negative: true` турганда тўғри. Уни `false` қилсангиз, ортиқча сотув ўтиб кетади ва таннарх
хабарсиз кам ёзилади.

Ўрам, характеристика ва бир нечта ташкилот билан тўлиқ намуна: `configs/savdo/modules/fifo.tengo`.

## 5. Таннарх: ўртача қиймат

Партия ўлчови керак эмас, товар ва омбор бўйича битта қолдиқ етади:

```yaml
# registers/avgcost.yaml
kind: register
name: AvgCost
type: balance
sequence: true                    # натижа ҳужжатлар тартибига боғлиқ
dimensions:
  - {name: item, type: ref, ref: Catalog.Items}
  - {name: warehouse, type: ref, ref: Catalog.Warehouses}
lock_order: [item, warehouse]
resources:
  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}
  - {name: amount, type: decimal, precision: 18, scale: 2, non_negative: true}
```

```go
// сотув ҳужжати, post_registers: [AvgCost, Profit]
rest := {}
for row in rows {
    qty := decimal(row.quantity)
    if is_undefined(rest[row.item]) {
        b := balances.AvgCost.get({item: row.item, warehouse: header.warehouse})
        rest[row.item] = {quantity: b.quantity, amount: b.amount}
    }
    r := rest[row.item]
    cost := r.amount                  // охиригача сотилса, қолган сумма тўлиқ кетади
    if r.quantity > qty { cost = (r.amount * qty / r.quantity).round(2) }
    movements.AvgCost.add({movement_kind: "expense", item: row.item, warehouse: header.warehouse, quantity: qty, amount: cost})
    movements.Profit.add({movement_kind: "receipt", item: row.item, cost: cost})
    r.quantity = r.quantity - qty
    r.amount = r.amount - cost
}
```

## 6. ФИФО ёки ўртача: қайси бири

Мисол: биринчи кирим 10 дона, 100 сўмдан; иккинчи кирим 10 дона, 120 сўмдан. 15 дона сотилди.

| | ФИФО | Ўртача |
|---|---|---|
| Сотув таннархи | 10 x 100 + 5 x 120 = **1 600** | 15 x 110 = **1 650** |
| Қолган 5 дона қиймати | 5 x 120 = **600** | 5 x 110 = **550** |
| Жами | 2 200 | 2 200 |

Жами сумма бир хил, фарқ фойда қайси даврда кўринишида. Нарх ўсаётганда ФИФО таннархни пастроқ, фойдани юқорироқ кўрсатади.

| Мезон | ФИФО | Ўртача |
|---|---|---|
| Регистр ҳажми | каттароқ: ҳар кирим алоҳида партия | кичикроқ |
| Скрипт | узунроқ | қисқароқ |
| Қачон мос | партия нархи муҳим, нарх тез ўзгаради | мижоз бухгалтерияси ҳам ўртача қийматда юритилади |

**Стандартлар.** БХМС №4 иккала усулга ҳам рухсат беради (62-банд). Бир гуруҳ товарга йил давомида бир усул қўлланади
(63-банд) ва у ҳисоб сиёсатида ёзилади (67-банд). МСФО ҳам иккаласига рухсат беради, ЛИФО га эса йўқ. Шунинг учун усулни
ҳужжатда ёки товар карточкасида эркин танланадиган қилманг: у бутун дастур учун битта бўлсин. Стандартлар ўзгариши
мумкин, амалдаги матнни мижоз бухгалтери билан текширинг.

## 7. Орқа санали ҳужжат

Орқа сана билан кирим киритилса, ундан кейинги сотувларнинг таннархи эскиради. Платформа буни ўзи сезади ва "Ҳужжатлар
кетма-кетлиги бузилган" деб огоҳлантиради; администратор кейинги ҳужжатларни қайта ўтказади.

Сизнинг вазифангиз - қайси регистр тартибга боғлиқлигини айтиш:

- `lock_by` ёзилган регистр (ФИФО партиялари) ўзи тартибга боғлиқ ҳисобланади;
- `lock_by` йўқ, лекин таннарх шу регистрдан ҳисобланса (ўртача қиймат), `sequence: true` ёзинг;
- оддий қолдиққа (касса, қарз, `Stock`) ҳеч нарса керак эмас.

Товар одатда шу куннинг ўзида келиб сотилса, кирим ҳужжатига `time_of_day: start` ёзинг: кечқурун киритилган кечаги кирим
кечаги сотувлардан олдин туради.

## 8. "Минусга рухсат" созламаси

Мижоз "кассада вақтинча минус бўлиши мумкин" деса, константа қўшинг ва назоратни унга боғланг:

```yaml
# constants/main.yaml
kind: constants
constants:
  - {name: allow_negative_cash, type: bool, default: false}

# registers/cash.yaml, resources:
  - {name: amount, type: decimal, precision: 18, scale: 2, non_negative: {unless: allow_negative_cash}}
```

Таннарх ҳисобланадиган товарда бу созламани қўйманг: кирими йўқ товарнинг таннархи номаълум, фойда нотўғри чиқади.

## 9. Текшириш

1. `irmoq check -schema <папка>` - YAML хатолари ва `non_negative` ёзилмаган ресурслар рўйхати.
2. `irmoq test -schema <папка>` - ҳақиқий ўтказиш билан синов, ҳар тест янги вақтинчалик базада.

`build-app.cmd <Ном>` дастурни йиғишдан олдин хатоларни ҳам, `tests/` даги синовларни ҳам ўзи текширади. Синовда энг
камида шу уч ҳолат бўлсин:

```go
// tests/qoldiq.tengo: a дан 20 дона (10 та 100 дан, 10 та 120 дан), b дан 3 дона кирим қилинган, p1 - a нинг биринчи кирими

// 1) етмаса, ҳеч нарса ёзилмайди
s := documents.Sale.create({warehouse: wh}, {rows: [{item: a, quantity: "15"}, {item: b, quantity: "5"}]})
assert.fails(documents.Sale.post(s), "", "b етмайди")
assert.equal(registers.Stock.balance({item: a}).quantity, 20, "қолдиқ ўзгармаган")

// 2) бир товар икки қаторда, таннарх икки партиядан
s = documents.Sale.create({warehouse: wh}, {rows: [{item: a, quantity: "12"}, {item: a, quantity: "3"}]})
assert.ok(documents.Sale.post(s), "сотув")
assert.equal(registers.Batches.balance({item: a}).amount, 600, "қолган партия суммаси")

// 3) сотилган киримни бекор қилиб бўлмайди
assert.fails(documents.Purchase.unpost(p1), "", "сотилган кирим")
```

## 10. Кўп учрайдиган хатолар

| Хато | Оқибати | Тўғриси |
|---|---|---|
| `non_negative` умуман ёзилмаган | ортиқча сотув ўтади | `true` ёки `false` ни аниқ ёзинг |
| Текширув фақат скриптда | киримни бекор қилиш қолдиқни манфий қилади | `non_negative: true` |
| Скриптда `if operative { ... }` ичида текшириш | орқа санали сотув текширилмайди | `non_negative: true` |
| ФИФО регистрида `lock_by` йўқ | `balances.<Регистр>.list` ишламайди | `lock_by: [item, warehouse]` |
| Ҳар қаторда партиялар қайтадан ўқилади | бир товар икки қаторда келса, битта партия икки марта олинади | партиялар рўйхатини товар бўйича сақланг |
| Қисман олинган суммани ҳар доим пропорция билан ҳисоблаш | миқдор 0, сумма бир неча тийин бўлиб қолади | охирги қисмда қолган суммани тўлиқ олинг |
| Қарз регистрига `true` | олдиндан тўлов ўтмайди | `non_negative: false` |

## 11. Топширишдан олдин

- [ ] ҳар бир қолдиқ ресурсида `non_negative` ёзилган, `irmoq check` маслаҳат бермайди;
- [ ] скриптда миқдор текширувининг такрори йўқ;
- [ ] таннарх регистрида `lock_by` ёки `sequence: true` бор;
- [ ] синовда етишмовчилик, икки қаторли товар ва киримни бекор қилиш бор;
- [ ] таннарх усули мижознинг ҳисоб сиёсатига мос.

Давоми: [янги дастур тузиш](qollanma_yangi_dastur.md), [конфигурация тестлари](config_tests.md),
[сўров тили](query_language.md), [BUILD_APP.md](BUILD_APP.md).
