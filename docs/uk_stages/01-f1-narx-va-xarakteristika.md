# Этап картаси: Ф1.1–Ф1.3 (Характеристика, Ўлчов бирликлари, Нарх турлари)

Сана: 2026-12-02. Манба: `E:\Cursor\1С УК 17.1 XML\Documents\РасходнаяНакладная`, `ПриходнаяНакладная`, `УстановкаЦенНоменклатуры`.

## 1. Ҳаракатлар жадвали (УК → IRMOQ)

| Объект | УК'да | IRMOQ (`configs/korxona`) |
|---|---|---|
| `ItemVariants` | `Справочник.ХарактеристикиНоменклатуры` (`owner: Номенклатура`) | `Catalog.ItemVariants` (`owner: Catalog.Items`) |
| `ItemUnits` | `Справочник.ЕдиницыИзмерения` (`owner: Номенклатура`, `Коэффициент`) | `Catalog.ItemUnits` (`owner: Catalog.Items`, `ratio`) |
| `PriceTypes` | `Справочник.ВидыЦен` | `Catalog.PriceTypes` (`currency`, `vat_included`) |
| `Prices` | `РегистрСведений.ЦеныНоменклатуры` (даврий) | `InformationRegister.Prices` (`periodic: true`, `price_type × item × variant → price`) |
| `PriceSetup` | `Документ.УстановкаЦенНоменклатуры` | `Document.PriceSetup` (`post_info_registers: [Prices]`) |

## 2. Бошқарув проводкалари
Нарх белгилаш ва характеристика маълумотномалари бухгалтерия проводкасини яратмайди (`post_ledgers: []`).

## 3. Чегара ҳолатлари
- `ItemUnits.ratio` ≤ 0 бўлиши мумкин эмас (асосий бирликка коэффициент доим мусбат).
- `PriceSetup` да манфий нархга йўл қўйилмайди (`price < 0` → `reject`).
- `AdditionalExpenses` тақсимлашда `allocate(expense, bases)` (П11) орқали яхлитлаш қолдиғи охирги қаторга тушади.
