package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ushbu fayl — Hisoblar rejasi (ChartOfAccounts) uchun "seed" (boshlang'ich
// ma'lumot yozish) qatlami (Bosqich B, 2026-09-05).
//
// NEGA KERAK: `chart_<Nom>` jadvalining `id` ustuni UUID PRIMARY KEY
// (ddl.go, chartDDL), va `ledger_<Nom>` jadvalidagi debit_account/
// credit_account ustunlari SHU `id`ga FK (accountingRegisterDDL). Lekin
// skript (`entries.<Ledger>.add({debit: "acc_10_01", ...})`, qarang
// businesslogic/ledger.go) hisobni YAML'dagi barqaror `AccountDef.Name`
// orqali ko'rsatadi — Catalog/Document'dan farqli, ChartOfAccounts
// qatorlari FOYDALANUVCHI MA'LUMOTI emas, SXEMANING O'ZI (YAML orqali
// e'lon qilinadi), shuning uchun ular oddiy runtime CRUD orqali emas, DEPLOY
// vaqtida "seed" qilinishi kerak — xuddi DDL'ning o'zi kabi.
//
// `metadata.ChartOfAccountsDef.AccountID(name)` (2026-09-05, qarang
// metadata/accounting.go) — ChartOfAccountsDef.Name + AccountDef.Name'dan
// DETERMINISTIK (UUIDv5, bazaga murojaatsiz) UUID hisoblaydi. SeedChartOfAccounts
// aynan shu UUID'lar bilan chart_<Nom> jadvaliga IDEMPOTENT
// (`INSERT ... ON CONFLICT (id) DO UPDATE`) yozadi — natijada:
//
//  1. `posting` paketi (ledger_<Nom>ga Entry yozayotganda) Entry.
//     DebitAccount/CreditAccount (Name, matn)ni HECH QANDAY qo'shimcha
//     bazaga so'rovsiz, to'g'ridan-to'g'ri `chart.AccountID(name)` orqali
//     UUID'ga aylantiradi.
//  2. Seed operatsiyasi necha marta qayta ishga tushirilmasin (masalan
//     `cmd/irmoqdemo` har -db bilan chaqirilganda) — natija BIR XIL:
//     mavjud qator yangilanadi (o'chirilmaydi/ikkilanmaydi).
//
// BILIB TURILGAN CHEKLOV: agar YAML'da AccountDef.Name (identifikator,
// Code emas) O'ZGARTIRILSA — bu YANGI UUID (yangi qator) degani, eski
// qator bazada "yetim" qolib ketadi (avtomatik o'chirilmaydi). Bu —
// ATAYLAB qabul qilingan: hisob identifikatorini o'zgartirish 1C'da ham
// og'ir, kam uchraydigan operatsiya, va avtomatik "eskisini o'chirish"
// mavjud ledger_* yozuvlarini yetim FK bilan qoldirish xavfini keltirib
// chiqarardi. Kerak bo'lsa, bu holat alohida "migratsiya" vositasi sifatida
// kelajakda ko'rib chiqiladi.

// SeedChartOfAccounts — bitta ChartOfAccountsDef'dagi barcha hisoblarni
// `chart_<Nom>` jadvaliga yozadi (mavjud bo'lsa — yangilaydi). `conn` —
// `*sql.DB` yoki tranzaksiya (`*sql.Tx`) bo'lishi mumkin (execQuerier
// interfeysi orqali, qarang postgres.go) — DDL bilan bir vaqtda, bitta
// tranzaksiyada chaqirilishi ham mumkin.
//
// Hisoblar OTA-BOLA tartibida yoziladi (avval ildiz, keyin bolalar) —
// `parent_id` FK (onDelete RESTRICT) bola qatori yozilganda ota ALLAQACHON
// mavjud bo'lishini talab qiladi.
func SeedChartOfAccounts(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	table := ChartTable(chart.Name)
	q := fmt.Sprintf(`INSERT INTO %s (id, name, code, title, is_group, is_active, parent_id, predefined, required_subconto)
VALUES ($1, $2, $3, $4, $5, $6, $7, true, $8)
ON CONFLICT (id) DO UPDATE SET
	name = EXCLUDED.name,
	code = EXCLUDED.code,
	title = EXCLUDED.title,
	is_group = EXCLUDED.is_group,
	is_active = EXCLUDED.is_active,
	parent_id = EXCLUDED.parent_id,
	predefined = true,
	required_subconto = EXCLUDED.required_subconto,
	updated_at = now()`, table)

	for _, acc := range parentFirstOrder(chart) {
		id := chart.AccountID(acc.Name)
		var parentID any
		if p, ok := acc.Parent(); ok {
			pid := chart.AccountID(p.Name)
			parentID = pid.String()
		}
		subJSON, err := requiredSubcontoJSON(acc)
		if err != nil {
			return fmt.Errorf("postgres: SeedChartOfAccounts: ChartOfAccounts.%s: %w", chart.Name, err)
		}
		if _, err := conn.ExecContext(ctx, q, id.String(), acc.Name, acc.Code, acc.Title, acc.IsGroup, acc.IsActive, parentID, subJSON); err != nil {
			return fmt.Errorf("postgres: SeedChartOfAccounts: ChartOfAccounts.%s: hisob %q yozilmadi: %w", chart.Name, acc.Name, err)
		}
	}
	return nil
}

// requiredSubcontoJSON — hisobning subkonto turlari nomlari, e'lon qilingan
// tartibda, JSON massiv matni sifatida (nil emas — "[]").
func requiredSubcontoJSON(acc *metadata.AccountDef) (string, error) {
	names := acc.RequiredSubconto
	if names == nil {
		names = []string{}
	}
	b, err := json.Marshal(names)
	if err != nil {
		return "", fmt.Errorf("hisob %q: required_subconto: %w", acc.Name, err)
	}
	return string(b), nil
}

// SeedAllChartsOfAccounts — SchemaRegistry'dagi BARCHA ChartOfAccounts'ni
// (agar birortasi ham bo'lmasa — hech narsa qilmaydi, pay-as-you-go
// tamoyiliga mos) deterministik (nom bo'yicha saralangan) tartibda seed
// qiladi. `cmd/irmoqdemo`ning `ApplyDDL`dan KEYINGI qadami sifatida
// mo'ljallangan.
func SeedAllChartsOfAccounts(ctx context.Context, conn execQuerier, reg *metadata.SchemaRegistry) error {
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		if err := SeedChartOfAccounts(ctx, conn, reg.ChartsOfAccounts[name]); err != nil {
			return err
		}
	}
	return nil
}

// parentFirstOrder — chart.OrderedAccounts()ni (kod/nom bo'yicha
// deterministik, lekin ota-bola tartibini KAFOLATLAMAYDIGAN) ota-bola
// bo'yicha to'g'ri tartibga soladi: har bir hisob o'z otasidan KEYIN
// (yoki ildiz bo'lsa — istalgan vaqtda) chiqadi. Kahn algoritmi uslubidagi
// oddiy iterativ "hozircha joylashtirib bo'lmaydiganlarni keyingi
// bosqichga qoldirish" — chart hajmlari kichik (odatda o'nlab-yuzlab
// hisob) bo'lgani uchun O(n^2) yomon holat ham amalda ahamiyatsiz.
//
// DIQQAT: metadata.link() bosqichida ierarxik sikl ALLAQACHON rad etiladi
// (loader.go, "ierarxiyada sikl bor" xatosi) — demak bu yerda cheksiz
// tsikl NAZARIY JIHATDAN yetib bo'lmaydigan holat, lekin himoya sifatida
// "ilgarilash bo'lmasa qolganlarni tartib buzmasdan qo'shish" yo'li bilan
// yopiq qoldirilgan (Seed hech qachon abadiy tsiklga kirmasligi uchun).
func parentFirstOrder(chart *metadata.ChartOfAccountsDef) []*metadata.AccountDef {
	remaining := chart.OrderedAccounts()
	placed := make(map[string]bool, len(remaining))
	out := make([]*metadata.AccountDef, 0, len(remaining))

	for len(remaining) > 0 {
		var next []*metadata.AccountDef
		progressed := false
		for _, a := range remaining {
			if p, ok := a.Parent(); ok && !placed[p.Name] {
				next = append(next, a)
				continue
			}
			out = append(out, a)
			placed[a.Name] = true
			progressed = true
		}
		if !progressed {
			out = append(out, next...)
			break
		}
		remaining = next
	}
	return out
}
