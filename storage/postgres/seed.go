package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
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
//
// Balansdan taşqari belgisi almaşsa eski provodkalar bu yerda ham tekşiriladi (seedCharts).
func SeedChartOfAccounts(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	return seedInTx(ctx, conn, []*metadata.ChartOfAccountsDef{chart}, nil)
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

// seedChart - rejaning hisoblari. Belgilari bazadagidek qoldirilgan rejada (KeepOffBalance) mavjud hisoblarga tegilmaydi: hisob
// boşqa guruhga köçirilgan bölsa, u yangi guruhda eski belgi bilan qolib ketardi.
func seedChart(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	for _, acc := range parentFirstOrder(chart) {
		if _, err := seedAccount(ctx, conn, chart, acc, chart.Kept()); err != nil {
			return err
		}
	}
	if chart.Kept() {
		return nil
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
	// Sxemadagi hisoblar belgisini YAML beradi; YAML'dan olib taşlangan, lekin bazada qolgani - otasidan.
	ids := []string{"''"}
	for _, a := range chart.OrderedAccounts() {
		ids = append(ids, "'"+chart.AccountID(a.Name).String()+"'")
	}
	q := fmt.Sprintf(`UPDATE %[1]s SET off_balance = NOT off_balance WHERE CAST(id AS TEXT) NOT IN (%[2]s) AND EXISTS
(SELECT 1 FROM %[1]s p WHERE p.id = %[1]s.parent_id AND p.off_balance <> %[1]s.off_balance)`, table, strings.Join(ids, ", "))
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
			if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE id = $1 AND is_group", parentID).Scan(&n); err != nil {
				return false, fmt.Errorf("postgres: ChartOfAccounts.%s: hisob %q o'qilmadi: %w", chart.Name, acc.Name, err)
			}
			if n == 0 {
				return false, nil // ota hisob yozilmagan yoki bazada hali guruh emas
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
	return seedInTx(ctx, conn, sortedCharts(reg), reg)
}

func sortedCharts(reg *metadata.SchemaRegistry) []*metadata.ChartOfAccountsDef {
	out := make([]*metadata.ChartOfAccountsDef, 0, len(reg.ChartsOfAccounts))
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		out = append(out, reg.ChartsOfAccounts[name])
	}
	return out
}

func seedInTx(ctx context.Context, conn execQuerier, charts []*metadata.ChartOfAccountsDef, reg *metadata.SchemaRegistry) error {
	if len(charts) == 0 {
		return nil
	}
	db, ok := conn.(*sql.DB)
	if !ok {
		return seedInCallerTx(ctx, conn, charts, reg)
	}
	tx, err := db.BeginTx(ctx, readCommitted) // rad etilgan belgi yarim yozilgan rejani qoldirmasin
	if err != nil {
		return fmt.Errorf("postgres: hisoblar rejasi: %w", translateError(err))
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := seedCharts(ctx, tx, charts, reg); err != nil {
		return err
	}
	return tx.Commit()
}

// seedInCallerTx - tranzaksiya çaqiruvçiniki: rad etilgan reja savepoint'gaça qaytariladi, çaqiruvçi xatodan keyin qolgan işini
// saqlasa belgi u bilan birga saqlanib qolmasin. *sql.Conn da tranzaksiya oçilmagan bölişi mumkin - u yerda savepoint yöq.
func seedInCallerTx(ctx context.Context, conn execQuerier, charts []*metadata.ChartOfAccountsDef, reg *metadata.SchemaRegistry) error {
	if _, ok := conn.(*sql.Conn); ok {
		_, err := seedCharts(ctx, conn, charts, reg)
		return err
	}
	if _, err := conn.ExecContext(ctx, "SAVEPOINT irmoq_seed"); err != nil {
		return fmt.Errorf("postgres: hisoblar rejasi: %w", translateError(err))
	}
	_, err := seedCharts(ctx, conn, charts, reg)
	if err != nil {
		if _, rerr := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK TO SAVEPOINT irmoq_seed; RELEASE SAVEPOINT irmoq_seed"); rerr != nil {
			return errors.Join(err, translateError(rerr))
		}
		return err
	}
	_, err = conn.ExecContext(ctx, "RELEASE SAVEPOINT irmoq_seed")
	return translateError(err)
}

// seedCharts - rejalar tartib bilan yoziladi; belgisi almaşgan mavjud hisoblar röyxati qaytadi. reg faqat xabardagi jurnal nomi
// uçun (nil bölişi mumkin). Eski belgilar baza qulfi ostida öqiladi: parallel boşqa sxema yangilaniş belgini almaştirib, şu
// yangilaniş uni jimgina qaytarsa, orada yozilgan provodka tekşirilmay qolardi. Belgisi almaşadigan rejalarning jurnallari
// hisoblar yozilişidan OLDIN va nom tartibida qulflanadi - ötkaziş ham jurnallarga şu tartibda yozadi (posting), aks holda
// ikkalasi bir-birini kutib qolardi.
func seedCharts(ctx context.Context, conn execQuerier, charts []*metadata.ChartOfAccountsDef, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
	if len(charts) == 0 {
		return nil, nil
	}
	if err := lockSchema(ctx, conn); err != nil {
		return nil, err
	}
	was, err := lockMoves(ctx, conn, reg, charts, nil)
	if err != nil {
		return nil, err
	}
	for i, chart := range charts {
		if marksDiffer(chart, was[i]) { // hisoblarga tegmasdan oldin
			if err := requireReadCommitted(ctx, conn, chart); err != nil {
				return nil, err
			}
		}
	}
	var changes []MigrateChange
	for i, chart := range charts {
		if err := seedChart(ctx, conn, chart); err != nil {
			return nil, err
		}
		if was[i] == nil || chart.Kept() {
			continue
		}
		if !chart.HasOffBalance() { // oxirgi belgi sxemadan olib taşlandi: ustun qoladi, belgi - yöq
			if _, err := conn.ExecContext(ctx, "UPDATE "+ChartTable(chart.Name)+" SET off_balance = false WHERE off_balance"); err != nil {
				return nil, fmt.Errorf("postgres: ChartOfAccounts.%s: balansdan taşqari belgisi: %w", chart.Name, translateError(err))
			}
		}
		now, err := offBalanceMarks(ctx, conn, chart)
		if err != nil {
			return nil, err
		}
		var changed []string
		for _, id := range sortedKeys2(was[i]) {
			if now[id].off != was[i][id].off {
				changed = append(changed, id)
				changes = append(changes, MigrateChange{Table: ChartTable(chart.Name), Kind: MigrateAccountMark, Column: now[id].code, To: fmt.Sprint(now[id].off)})
			}
		}
		if err := checkMarkedEntries(ctx, conn, chart, reg, changed, was[i]); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

// lockMoves - şu tranzaksiya özgartiradigan harakat jadvallarini birga, ötkaziş yozadigan tartibda (postingOrder, lockTables)
// qulflaydi: belgisi almaşadigan rejalarning jurnallari va altered - tuzilmasi ALTER TABLE bilan özgaradiganlari (boşqa
// jadvallar hisobga olinmaydi). Ikki bosqiçda qulflansa (avval jurnal, keyin registr ustuni) ötkaziş bilan bir-birini kutib
// qolardi. Qaytadi: rejalarning bazadagi belgilari.
func lockMoves(ctx context.Context, conn execQuerier, reg *metadata.SchemaRegistry, charts []*metadata.ChartOfAccountsDef, altered []string) ([]map[string]accountMark, error) {
	was := make([]map[string]accountMark, len(charts))
	mode := map[string]string{}
	for i, chart := range charts {
		var err error
		if was[i], err = offBalanceMarks(ctx, conn, chart); err != nil {
			return nil, err
		}
		if marksDiffer(chart, was[i]) || was[i] == nil && chart.HasOffBalance() { // birinçi belgi: hisoblar jadvaliga ustun qöşiladi
			ls, err := chartLedgers(ctx, conn, chart)
			if err != nil {
				return nil, err
			}
			for _, l := range ls {
				mode[l] = "SHARE ROW EXCLUSIVE"
			}
		}
	}
	for _, t := range altered {
		if movesClass(t) >= 0 {
			mode[t] = "ACCESS EXCLUSIVE" // ALTER TABLE özi ham şuni oladi
		}
	}
	if err := lockTables(ctx, conn, postingOrder(reg, sortedKeys2(mode)), mode); err != nil {
		return nil, err
	}
	return was, nil
}

// Bitta urinişda kutiş bazaning öz tekşiruvidan (deadlock_timeout, odatda 1 s) qisqa: baza ikkala tomondan birini uzişidan oldin
// yangilaniş yöl beradi.
const (
	lockAttempt  = 600 * time.Millisecond
	lockAttempts = 5
)

// lockTables - tables ni berilgan tartibda qulflaydi. Yoziş tartibi faqat yozuvçilarga yetadi: jurnal qoldiğini öqib, keyin
// registrga yozadigan ötkaziş registrda yangilanişni, yangilaniş esa jurnalda uni kutib qolardi. Şuning uçun bir neça jadval
// avval qisqa kutiş bilan olinadi: ulgurmasa hammasi qöyib yuboriladi va boşidan uriniladi. Oxirida - odatdagi kutiş:
// uzluksiz ötkazişlar yangilanişni çeksiz ortga surmasin.
func lockTables(ctx context.Context, conn execQuerier, tables []string, mode map[string]string) error {
	if len(tables) > 1 {
		var timeout string
		if err := conn.QueryRowContext(ctx, "SELECT current_setting('lock_timeout')").Scan(&timeout); err != nil {
			return translateError(err)
		}
		for range lockAttempts {
			ok, err := tryLockTables(ctx, conn, tables, mode, timeout)
			if ok || err != nil {
				return err
			}
			select { // kutib turgan ötkaziş jadvalini olib ulgursin
			case <-ctx.Done():
				return translateError(ctx.Err())
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	for _, t := range tables {
		if err := lockLedger(ctx, conn, t, mode[t]); err != nil {
			return err
		}
	}
	return nil
}

// tryLockTables - hamma jadval lockAttempt içida qulflandimi; yöq bölsa birortasi ham qulfda qolmaydi. timeout - tranzaksiyaning
// öz lock_timeout qiymati.
func tryLockTables(ctx context.Context, conn execQuerier, tables []string, mode map[string]string, timeout string) (bool, error) {
	exec := func(sql string, args ...any) error {
		_, err := conn.ExecContext(ctx, sql, args...)
		return translateError(err)
	}
	if err := exec("SAVEPOINT irmoq_locks"); err != nil {
		return false, err
	}
	until := time.Now().Add(lockAttempt)
	for _, t := range tables {
		if err := exec("SELECT set_config('lock_timeout', $1, true)", fmt.Sprint(max(time.Until(until).Milliseconds(), 1))); err != nil {
			return false, err
		}
		err := lockLedger(ctx, conn, t, mode[t])
		if err == nil {
			continue
		}
		var pqErr *pq.Error
		if !errors.As(err, &pqErr) || pqErr.Code.Name() != "lock_not_available" {
			return false, err
		}
		return false, exec("ROLLBACK TO SAVEPOINT irmoq_locks; RELEASE SAVEPOINT irmoq_locks") // lock_timeout ham qaytadi
	}
	if err := exec("SELECT set_config('lock_timeout', $1, true)", timeout); err != nil {
		return false, err
	}
	return true, exec("RELEASE SAVEPOINT irmoq_locks")
}

// KeepChartMarks - sxemaning balansdan taşqari belgilari örniga bazadagilari olinadi (baza özgarmaydi). Qaytadi: belgisi farq
// qilgan hisoblar ("Main: 5010, 001"). Provodka qoidasi bazadagi belgiga tayanadi, şuning uçun sxema undan ajralib turmasin.
// Bunday rejaning mavjud hisoblariga keyingi yozişda ham tegilmaydi (seedChart).
func (e *Engine) KeepChartMarks(ctx context.Context, reg *metadata.SchemaRegistry) ([]string, error) {
	var out []string
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		chart := reg.ChartsOfAccounts[name]
		var exists bool
		if err := e.db.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", ChartTable(name)).Scan(&exists); err != nil {
			return nil, translateError(err)
		}
		if !exists {
			continue // yangi reja: jadvali hali yöq, belgilari sxemadagidek yoziladi
		}
		have, err := offBalanceMarks(ctx, e.db, chart)
		if err != nil {
			return nil, err
		}
		var marks map[string]bool
		if have != nil {
			marks = map[string]bool{}
			for id, m := range have {
				marks[id] = m.off
			}
		}
		if differ := chart.KeepOffBalance(marks); len(differ) > 0 {
			out = append(out, name+": "+strings.Join(differ, ", "))
		}
	}
	return out, nil
}

type accountMark struct {
	code       string
	off        bool
	predefined bool
}

// offBalanceMarks - bazadagi hisoblarning belgisi (hisob ID si böyiça); ustun yöq bölsa nil. Jadval search_path böyiça topiladi
// (to_regclass): u current_schema() da emas, keyingi sxemada bölişi mumkin, yozuv esa baribir şu jadvalga ketadi.
func offBalanceMarks(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) (map[string]accountMark, error) {
	table, n := ChartTable(chart.Name), 0
	wrap := func(err error) error {
		return fmt.Errorf("postgres: ChartOfAccounts.%s: balansdan taşqari belgisi: %w", chart.Name, translateError(err))
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM pg_attribute WHERE attrelid = to_regclass($1) AND attname = 'off_balance' AND NOT attisdropped", table).Scan(&n); err != nil {
		return nil, wrap(err)
	}
	if n == 0 {
		return nil, nil
	}
	rows, err := conn.QueryContext(ctx, "SELECT CAST(id AS TEXT), code, off_balance, predefined FROM "+table)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := map[string]accountMark{}
	for rows.Next() {
		var id string
		var m accountMark
		if err := rows.Scan(&id, &m.code, &m.off, &m.predefined); err != nil {
			return nil, wrap(err)
		}
		out[id] = m
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	return out, nil
}

// checkMarkedEntries - belgi almaşgaç eski provodka qoidaga mos qolişi şart: bir tomoni balansda, ikkinçisi balansdan
// taşqarida bölsa yoki yolğiz tomon balans hisobi bölib qolsa, ötgan davr balansi teng çiqmaydi. Bunday almaştiriş rad etiladi.
// Faqat belgisi almaşgan hisoblarning provodkalari söraladi (hisob ustunlarida indeks bor; hisob köp uçrasa rejalaştiruvçi
// baribir jadvalni töliq öqişi mumkin). Jurnalga yoziş Commit'gaça kutib turadi: şu paytda
// ötkazilayotgan hujjat yo tekşiruvga körinadi, yo yangi belgini köradi (posting.VerifyEntrySides).
// Xatoda hisobning ESKI kodi yoziladi: almaştiriş bekor bölgaç administrator şuni köradi.
func checkMarkedEntries(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef, reg *metadata.SchemaRegistry, changed []string, was map[string]accountMark) error {
	if len(changed) == 0 {
		return nil
	}
	if err := requireReadCommitted(ctx, conn, chart); err != nil {
		return err
	}
	ledgers, err := chartLedgers(ctx, conn, chart)
	if err != nil {
		return err
	}
	code := func(id sql.NullString, now string) string {
		if m, ok := was[id.String]; ok {
			return m.code
		}
		return now
	}
	for _, table := range ledgers {
		if err := lockLedger(ctx, conn, table, "SHARE ROW EXCLUSIVE"); err != nil {
			return err
		}
		for part := range slices.Chunk(changed, 500) {
			args := make([]any, len(part))
			for i, id := range part {
				args[i] = id
			}
			for _, side := range []string{"debit_account", "credit_account"} {
				var dt, ct sql.NullString
				var dtCode, ctCode string
				err := conn.QueryRowContext(ctx, markedEntriesSQL(table, ChartTable(chart.Name), side, len(part)), args...).Scan(&dt, &ct, &dtCode, &ctCode)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					return fmt.Errorf("postgres: %s: %w", table, translateError(err))
				}
				return &storage.ChartMarksError{Chart: chart.Name, Ledger: ledgerName(reg, table), Debit: code(dt, dtCode), Credit: code(ct, ctCode)}
			}
		}
	}
	return nil
}

// requireReadCommitted - belgi faqat READ COMMITTED da almaşadi. Tranzaksiyani çaqiruvçi oçgan bölişi mumkin: eski suratda jurnal
// qulfini kutib bölgan tekşiruv orada yozilgan provodkani körmaydi, demak belgi tekşirilmay qoladi.
func requireReadCommitted(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	var iso string
	if err := conn.QueryRowContext(ctx, "SELECT current_setting('transaction_isolation')").Scan(&iso); err != nil {
		return fmt.Errorf("postgres: ChartOfAccounts.%s: %w", chart.Name, translateError(err))
	}
	if iso != "read committed" {
		return fmt.Errorf("postgres: ChartOfAccounts.%s: balansdan taşqari belgisi faqat READ COMMITTED tranzaksiyada almaştiriladi (hozirgisi %s)", chart.Name, iso)
	}
	return nil
}

// chartLedgers - rejaga havola qiladigan provodka jadvallari, nom tartibida. Sxemadan emas, bazadan: sxemadan olib taşlangan
// jurnal provodkalari bilan qoladi va keyin qaytarilsa, tekşirilmagan belgiga zid bölib çiqardi.
func chartLedgers(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) ([]string, error) {
	rows, err := conn.QueryContext(ctx, `SELECT DISTINCT CAST(c.conrelid::regclass AS TEXT) FROM pg_constraint c
JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey)
WHERE c.contype = 'f' AND c.confrelid = to_regclass($1) AND a.attname = 'debit_account' ORDER BY 1`, ChartTable(chart.Name))
	if err != nil {
		return nil, fmt.Errorf("postgres: ChartOfAccounts.%s: jurnallari: %w", chart.Name, translateError(err))
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, translateError(err)
		}
		out = append(out, t)
	}
	return out, translateError(rows.Err())
}

// ledgerName - jadvalning sxemadagi nomi; sxemada yöq bölsa jadval nomi.
func ledgerName(reg *metadata.SchemaRegistry, table string) string {
	if reg != nil {
		for name := range reg.AccountingRegisters {
			if LedgerTable(name) == table {
				return name
			}
		}
	}
	return table
}

// lockSchema - bitta bazada bir vaqtda bitta sxema yangilaniş (pg_advisory_xact_lock, Commit yoki Rollback'gaça).
func lockSchema(ctx context.Context, conn execQuerier) error {
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", schemaLockKey); err != nil {
		return fmt.Errorf("postgres: boşqa sxema yangilaniş tugaşi kutilmoqda: %w", translateError(err))
	}
	return nil
}

const schemaLockKey int64 = 0x49524d51_5343 // "IRMQSC"

func lockLedger(ctx context.Context, conn execQuerier, table, mode string) error {
	if _, err := conn.ExecContext(ctx, "LOCK TABLE "+table+" IN "+mode+" MODE"); err != nil {
		return fmt.Errorf("postgres: %s: %w", table, translateError(err))
	}
	return nil
}

// marksDiffer - rejani yoziş bazadagi belgilardan birortasini almaştiradimi. Sxemadan olib taşlangan oldindan belgilangan hisob
// belgini otasidan oladi - u ham almaşişi mumkin deb olinadi.
func marksDiffer(chart *metadata.ChartOfAccountsDef, was map[string]accountMark) bool {
	if was == nil || chart.Kept() {
		return false
	}
	want := map[string]bool{}
	for _, a := range chart.OrderedAccounts() {
		want[chart.AccountID(a.Name).String()] = a.OffBalance
	}
	for id, m := range was {
		if off, ok := want[id]; ok && off != m.off || !ok && m.predefined {
			return true
		}
	}
	return false
}

func markedEntriesSQL(ledger, chart, side string, n int) string {
	ph := make([]string, n)
	for i := range ph {
		ph[i] = fmt.Sprintf("$%d", i+1)
	}
	return fmt.Sprintf(`SELECT CAST(d.id AS TEXT), CAST(c.id AS TEXT), COALESCE(d.code, '-'), COALESCE(c.code, '-') FROM %[1]s l
LEFT JOIN %[2]s d ON d.id = l.debit_account LEFT JOIN %[2]s c ON c.id = l.credit_account
WHERE l.%[3]s IN (%[4]s) AND (d.off_balance <> c.off_balance OR (d.id IS NULL AND NOT c.off_balance) OR (c.id IS NULL AND NOT d.off_balance)) LIMIT 1`,
		ledger, chart, side, strings.Join(ph, ", "))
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
