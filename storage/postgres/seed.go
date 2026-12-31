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
	return seedChart(ctx, conn, chart, false)
}

// SeedMissingChartAccounts — faqat bazada YO'Q oldindan belgilangan hisoblarni qo'shadi (0.43), mavjudlari
// o'zgarmaydi (sqlite tengdoshi bilan bir xil).
func SeedMissingChartAccounts(ctx context.Context, conn execQuerier, reg *metadata.SchemaRegistry) ([]string, error) {
	var skipped []string
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		chart := reg.ChartsOfAccounts[name]
		for _, acc := range parentFirstOrder(chart) {
			ok, err := seedAccount(ctx, conn, chart, acc, true)
			if err != nil {
				return skipped, err
			}
			if !ok {
				skipped = append(skipped, chart.Name+"."+acc.Name)
			}
		}
	}
	return skipped, nil
}

func seedChart(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef, _ bool) error {
	for _, acc := range parentFirstOrder(chart) {
		if _, err := seedAccount(ctx, conn, chart, acc, false); err != nil {
			return err
		}
	}
	return inheritOffBalance(ctx, conn, chart)
}

// inheritOffBalance - dasturda qöşilgan hisob otasining belgisini oladi (metadata bilan bir xil qoida): guruh sxemada
// keyin balansdan taşqari qilinsa, uning ostidagilar eski belgi bilan qolmaydi. Har ötiş bir pogʼona pastga tuşadi.
func inheritOffBalance(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	if !chart.HasOffBalance() {
		return nil
	}
	table := ChartTable(chart.Name)
	q := fmt.Sprintf(`UPDATE %[1]s SET off_balance = NOT off_balance WHERE predefined = false AND EXISTS
(SELECT 1 FROM %[1]s p WHERE p.id = %[1]s.parent_id AND p.off_balance <> %[1]s.off_balance)`, table)
	for {
		res, err := conn.ExecContext(ctx, q)
		if err != nil {
			return fmt.Errorf("postgres: ChartOfAccounts.%s: balansdan taşqari belgisi: %w", chart.Name, translateError(err))
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
	}
}

// seedAccount — bitta oldindan belgilangan hisob (sqlite tengdoshi bilan bir xil semantika).
func seedAccount(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef, acc *metadata.AccountDef, onlyMissing bool) (bool, error) {
	table := ChartTable(chart.Name)
	conflict := `ON CONFLICT (id) DO UPDATE SET
	name = EXCLUDED.name,
	code = EXCLUDED.code,
	title = EXCLUDED.title,
	is_group = EXCLUDED.is_group,
	is_active = EXCLUDED.is_active,
	parent_id = EXCLUDED.parent_id,
	predefined = true,
	required_subconto = EXCLUDED.required_subconto,
	updated_at = now()`
	offCol, offVal := "", ""
	if chart.HasOffBalance() {
		offCol, offVal = ", off_balance", ", $9"
		conflict += ",\n\toff_balance = EXCLUDED.off_balance"
	}
	if onlyMissing {
		conflict = `ON CONFLICT DO NOTHING`
	}
	q := fmt.Sprintf(`INSERT INTO %s (id, name, code, title, is_group, is_active, parent_id, predefined, required_subconto%s)
VALUES ($1, $2, $3, $4, $5, $6, $7, true, $8%s)
%s`, table, offCol, offVal, conflict)
	id := chart.AccountID(acc.Name).String()
	var parentID any
	if p, ok := acc.Parent(); ok {
		parentID = chart.AccountID(p.Name).String()
	}
	if onlyMissing {
		var n int
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE id = $1", id).Scan(&n); err != nil {
			return false, fmt.Errorf("postgres: ChartOfAccounts.%s: hisob %q o'qilmadi: %w", chart.Name, acc.Name, err)
		}
		if n > 0 {
			return true, nil
		}
		if parentID != nil {
			if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE id = $1", parentID).Scan(&n); err != nil {
				return false, fmt.Errorf("postgres: ChartOfAccounts.%s: hisob %q o'qilmadi: %w", chart.Name, acc.Name, err)
			}
			if n == 0 {
				return false, nil
			}
		}
	}
	subJSON, err := requiredSubcontoJSON(acc)
	if err != nil {
		return false, fmt.Errorf("postgres: SeedChartOfAccounts: ChartOfAccounts.%s: %w", chart.Name, err)
	}
	args := []any{id, acc.Name, acc.Code, acc.Title, acc.IsGroup, acc.IsActive, parentID, subJSON}
	if offCol != "" {
		args = append(args, acc.OffBalance)
	}
	res, err := conn.ExecContext(ctx, q, args...)
	if err != nil {
		return false, fmt.Errorf("postgres: SeedChartOfAccounts: ChartOfAccounts.%s: hisob %q yozilmadi: %w", chart.Name, acc.Name, err)
	}
	if onlyMissing {
		if n, err := res.RowsAffected(); err == nil && n == 0 {
			return false, nil
		}
	}
	return true, nil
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
