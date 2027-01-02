// Package transfer — SQLite bazasidagi barcha ma'lumotni PostgreSQL'ga ko'chiradi
// (2026-09-19). Vaziyat: serversiz SQLite bilan boshlagan mijoz vaqt o'tib
// ko'p foydalanuvchi/katta hajmga yetganda client-server'ga o'tadi (storage/README.md,
// "SQLite'dan PostgreSQL'ga o'tish").
//
// Nima qilinadi:
//
//  1. Nishon bo'sh ekani tekshiriladi (sxemadagi yoki xizmat jadvali (irmoq_*, sys_*) bor bo'lsa - xato, hech narsaga tegilmaydi).
//  2. Jadvallar (FK va indekslarsiz) yaratiladi — tez COPY uchun.
//  3. Ma'lumot `storage.Engine.Find` (manba) va `Tx.BulkInsert` (nishon, COPY) orqali BITTA tranzaksiyada
//     ko'chiriladi. id, version, deleted/posted, period, decimal MATN — bir xil: hech qayerda float yo'q.
//  4. Indekslar va FK'lar qo'shiladi (FK — ma'lumot yaxlitligini ham tekshiradi).
//  5. Jamlanmalar (totals) NUSXALANMAYDI — nishonda harakatlardan qayta quriladi va CheckTotals bilan tekshiriladi.
//  6. Xizmat jadvallari (sozlama, ilova fayl, tarix, yuborilmagan xabar, almashuv jurnali) ko'chiriladi - runtime.go.
//  7. Tekshiruv: har jadvalda qatorlar soni va har decimal ustunning aniq yig'indisi manba bilan solishtiriladi.
//
// Har qanday xatoda nishonda yaratilgan jadvallar o'chiriladi (nishon oldingi holatiga qaytadi).
//
// Manba ko'chirish paytida O'ZGARMASLIGI kerak: ilovani to'xtating (aks holda tekshiruv farqni topib xato beradi).
package transfer

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// DefaultPageSize — bitta COPY paketidagi qatorlar soni.
const DefaultPageSize = 5000

// Options — ko'chirish sozlamalari.
type Options struct {
	PageSize int                              // 0 — DefaultPageSize
	Logf     func(format string, args ...any) // nil — jim
}

// TableReport — bitta jadval natijasi.
type TableReport struct {
	Table string
	Rows  int64
}

// Report — muvaffaqiyatli ko'chirish natijasi.
type Report struct {
	Tables   []TableReport
	Rows     int64 // barcha jadvallar bo'yicha jami
	Settings int   // ko'chirilgan tizim sozlamalari (irmoq_settings)
	Duration time.Duration
}

// tableSpec — bitta jadvalni qanday o'qish kerakligi.
type tableSpec struct {
	name string
	// keyed — `id` ustuni bor: keyset sahifalash (id > oxirgisi), O(n).
	keyed bool
	// sections — keyed jadval (hujjat) uchun: har sahifa hujjatlariga tegishli tabel qism jadvallari.
	sections []string
	// orderBy — id-siz jadval (ma'lumot registri): sahifalash tartibi; bo'sh — butun jadval bir so'rovda.
	orderBy []string
	// child — hujjat tabel qismi: alohida o'qilmaydi, sarlavha sahifasi bilan birga ko'chiriladi.
	child bool
}

// SQLiteToPostgres — barcha ma'lumotni src'dan dst'ga ko'chiradi. dst — yangi Engine bo'lishi shart
// (ConfigureTotals chaqirilmagan: ko'chirish paytida jamlanma yuritilmaydi, oxirida qayta quriladi).
func SQLiteToPostgres(ctx context.Context, reg *metadata.SchemaRegistry, src *sqlite.Engine, dst *postgres.Engine, opt Options) (*Report, error) {
	start := time.Now()
	if opt.PageSize <= 0 {
		opt.PageSize = DefaultPageSize
	}
	logf := opt.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}

	ddl, err := postgres.GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("transfer: DDL generatsiyasi: %w", err)
	}
	created := ddlTableNames(ddl.CreateTables)
	unlock, err := lockTarget(ctx, dst.DB())
	if err != nil {
		return nil, err
	}
	defer unlock() // dropNew dan keyin
	before, err := visibleTables(ctx, dst.DB())
	if err != nil {
		return nil, fmt.Errorf("transfer: nishonni tekshirishda xato: %w", err)
	}
	if err := requireEmptyTarget(before, created); err != nil {
		return nil, err
	}
	have, err := serviceTables(ctx, src.DB())
	if err != nil {
		return nil, fmt.Errorf("transfer: manba jadvallari: %w", err)
	}

	ok := false
	defer func() {
		if ok {
			return
		}
		if err := dropNew(dst.DB(), before, created); err != nil {
			logf("DIQQAT: nishonni tozalab bo'lmadi (%v) - qayta urinishdan oldin bazani qaytadan yarating", err)
		}
	}()
	logf("nishonda %d ta jadval yaratilmoqda", len(created))
	if err := postgres.ApplyDDL(ctx, dst.DB(), ddl.CreateTables); err != nil {
		return nil, fmt.Errorf("transfer: jadvallarni yaratishda xato: %w", err)
	}
	specs := buildSpecs(reg, len(created) > 0 && hasTable(created, "irmoq_doc_numbers"))
	rep := &Report{}

	tx, err := dst.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("transfer: nishonda tranzaksiya: %w", err)
	}
	for _, sp := range specs {
		if sp.child {
			continue
		}
		n, err := copyTable(ctx, src, tx, sp, opt.PageSize, logf)
		if err != nil {
			_ = tx.Rollback(ctx)
			return nil, fmt.Errorf("transfer: %s: %w", sp.name, err)
		}
		_ = n
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("transfer: ma'lumotni saqlashda xato: %w", err)
	}

	logf("indekslar va FK'lar qo'shilmoqda")
	// E'lon qilingan indekslar (B66) alohida: manbada takrorlar tufayli noyoblik yoqilmagan bo'lsa, nishonda ham
	// ko'chirish yiqilmasdan o'sha indeks o'tkazib yuboriladi (SyncIndexes quyida).
	var plainIndexes []string
	for _, stmt := range ddl.CreateIndexes {
		if !isDeclaredIndex(stmt) {
			plainIndexes = append(plainIndexes, stmt)
		}
	}
	if err := postgres.ApplyDDL(ctx, dst.DB(), append(plainIndexes, ddl.AddForeignKeys...)); err != nil {
		return nil, fmt.Errorf("transfer: indeks/FK qo'shishda xato (ma'lumot yaxlitligi buzilgan bo'lishi mumkin): %w", err)
	}

	logf("jamlanmalar harakatlardan qayta qurilmoqda")
	if err := rebuildTotals(ctx, reg, dst); err != nil {
		return nil, err
	}

	logf("tekshiruv: qatorlar soni va decimal yig'indilari")
	for _, sp := range specs {
		n, err := verifyTable(ctx, src.DB(), dst.DB(), sp.name)
		if err != nil {
			return nil, fmt.Errorf("transfer: tekshiruv: %w", err)
		}
		rep.Tables = append(rep.Tables, TableReport{Table: sp.name, Rows: n})
		rep.Rows += n
	}
	indexProblems, err := dst.SyncIndexes(ctx, reg, false)
	if err != nil {
		return nil, fmt.Errorf("transfer: indekslar: %w", err)
	}
	// `id:` li maydonlar xaritasi (irmoq_schema_fields) nişonda joriy sxemadan yoziladi (2026-12-19).
	if err := dst.SyncFieldIDs(ctx, reg); err != nil {
		return nil, fmt.Errorf("transfer: maydon identifikatorlari xaritasi: %w", err)
	}
	for _, p := range indexProblems {
		logf("DIQQAT: %s", p.String())
	}

	// Tizim sozlamalari (taqiqlash sanasi, foydalanuvchi hisobot sozlamalari) — irmoq_settings
	// sxema DDL'iga kirmaydi (kerak bo'lganda yaratiladi), shuning uchun alohida ko'chiriladi.
	all, err := src.AllSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("transfer: sozlamalarni o'qishda xato: %w", err)
	}
	for _, k := range sortedKeys(all) {
		if err := dst.SetSetting(ctx, k, all[k]); err != nil {
			return nil, fmt.Errorf("transfer: sozlama %q: %w", k, err)
		}
	}
	if len(all) > 0 {
		logf("sozlamalar ko'chirildi: %d ta", len(all))
	}
	rep.Settings = len(all)

	// O'tkazishdan chiqarish izi (sys_unpost_log, B60) — sxema DDL'iga kirmaydi.
	ulog, err := src.ListUnpostLog(ctx, storage.UnpostLogQuery{})
	if err != nil {
		return nil, fmt.Errorf("transfer: o'tkazishdan chiqarish izini o'qishda xato: %w", err)
	}
	for i := len(ulog) - 1; i >= 0; i-- {
		if err := dst.AppendUnpostLog(ctx, ulog[i]); err != nil {
			return nil, fmt.Errorf("transfer: o'tkazishdan chiqarish izi %s: %w", ulog[i].ID, err)
		}
	}
	if len(ulog) > 0 {
		logf("o'tkazishdan chiqarish izi ko'chirildi: %d ta", len(ulog))
	}

	// Konfiguratsiya qatlami (irmoq_config_layer, B64) — mijoz o'zgarishlari, sxema DDL'iga kirmaydi.
	layer, err := src.ConfigLayerFiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("transfer: konfiguratsiya qatlamini o'qishda xato: %w", err)
	}
	for _, f := range layer {
		if err := dst.PutConfigLayerFile(ctx, f); err != nil {
			return nil, fmt.Errorf("transfer: konfiguratsiya qatlami %s: %w", f.Path, err)
		}
	}
	if len(layer) > 0 {
		logf("konfiguratsiya qatlami ko'chirildi: %d fayl", len(layer))
	}
	lvers, err := src.ConfigLayerVersions(ctx)
	if err != nil {
		return nil, fmt.Errorf("transfer: qatlam versiyalarini o'qishda xato: %w", err)
	}
	for i := len(lvers) - 1; i >= 0; i-- {
		v, data, err := src.ConfigLayerVersion(ctx, lvers[i].ID)
		if err != nil {
			return nil, fmt.Errorf("transfer: qatlam versiyasi %s: %w", lvers[i].ID, err)
		}
		if err := dst.AddConfigLayerVersion(ctx, v, data); err != nil {
			return nil, fmt.Errorf("transfer: qatlam versiyasi %s: %w", v.ID, err)
		}
	}

	// Ilova fayllar (irmoq_attachments, B29) — sxema DDL'iga kirmaydi.
	nAtt := 0
	if err := src.AllAttachments(ctx, func(a storage.Attachment, data []byte) error {
		nAtt++
		return dst.AddAttachment(ctx, a, data)
	}); err != nil {
		return nil, fmt.Errorf("transfer: ilova fayllar: %w", err)
	}
	if nAtt > 0 {
		logf("ilova fayllar ko'chirildi: %d ta", nAtt)
	}

	// Hujjatlar bog'lanişi (irmoq_doc_links, 2026-12-25) — ham sxema DDL'iga kirmaydi.
	links, err := src.AllDocLinks(ctx)
	if err != nil {
		return nil, fmt.Errorf("transfer: hujjatlar bog'lanişini öqişda xato: %w", err)
	}
	for _, l := range links {
		if err := dst.AddDocLink(ctx, l); err != nil {
			return nil, fmt.Errorf("transfer: hujjatlar bog'lanişi: %w", err)
		}
	}
	if len(links) > 0 {
		logf("hujjatlar bog'lanişi köçirildi: %d ta", len(links))
	}

	// Obyekt tarixi (irmoq_events, 2026-12-01) — ham sxema DDL'iga kirmaydi.
	evs, err := src.AllEvents(ctx)
	if err != nil {
		return nil, fmt.Errorf("transfer: tarixni o'qishda xato: %w", err)
	}
	for _, ev := range evs {
		if err := dst.AppendEvent(ctx, ev); err != nil {
			return nil, fmt.Errorf("transfer: tarix %s: %w", ev.ID, err)
		}
	}
	if len(evs) > 0 {
		logf("obyekt tarixi ko'chirildi: %d ta yozuv", len(evs))
	}

	// O'zgarishlar tarixi - to'liq versiyalar (sys_object_versions, 2026-12-07): o'zgarishsiz ko'chiriladi
	// (nishonda qayta hisoblanmaydi - versiya kim/qachon yozilgani bilan qimmatli).
	vers, err := src.AllVersions(ctx)
	if err != nil {
		return nil, fmt.Errorf("transfer: versiyalarni o'qishda xato: %w", err)
	}
	for _, v := range vers {
		if err := dst.AppendVersion(ctx, v); err != nil {
			return nil, fmt.Errorf("transfer: versiya %s: %w", v.ID, err)
		}
	}
	if len(vers) > 0 {
		logf("o'zgarishlar tarixi ko'chirildi: %d ta versiya", len(vers))
	}

	// Yuborilmagan xabarlar, almashuv jurnali va takroriy so'rov kalitlari.
	if err := copyRuntime(ctx, src, dst, have, logf); err != nil {
		return nil, err
	}
	if err := verifyRuntime(ctx, src.DB(), dst.DB(), have, created, logf); err != nil {
		return nil, err
	}

	ok = true
	rep.Duration = time.Since(start)
	return rep, nil
}

// buildSpecs — sxemadan ko'chiriladigan jadvallar (jamlanma jadvallari kirmaydi).
func buildSpecs(reg *metadata.SchemaRegistry, docNumbers bool) []tableSpec {
	var out []tableSpec
	for _, n := range sortedKeys(reg.Catalogs) {
		out = append(out, tableSpec{name: postgres.CatalogTable(n), keyed: true})
	}
	for _, n := range sortedKeys(reg.Tasks) {
		out = append(out, tableSpec{name: postgres.TaskTable(n), keyed: true})
	}
	for _, n := range sortedKeys(reg.Documents) {
		d := reg.Documents[n]
		sp := tableSpec{name: postgres.DocumentTable(n), keyed: true}
		for _, sec := range d.TabularOrder {
			st := postgres.DocumentSectionTable(n, sec)
			sp.sections = append(sp.sections, st)
		}
		out = append(out, sp)
		for _, st := range sp.sections {
			out = append(out, tableSpec{name: st, child: true})
		}
	}
	for _, n := range sortedKeys(reg.Registers) {
		out = append(out, tableSpec{name: postgres.RegisterTable(n), keyed: true})
	}
	for _, n := range sortedKeys(reg.CalculationRegisters) {
		out = append(out, tableSpec{name: postgres.CalcRegisterTable(n), keyed: true})
	}
	for _, n := range sortedKeys(reg.InformationRegisters) {
		if reg.InformationRegisters[n].AuditTrail {
			out = append(out, tableSpec{name: "sys_audit_log", keyed: true}) // audit jurnali (bir marta)
			break
		}
	}
	for _, n := range sortedKeys(reg.InformationRegisters) {
		r := reg.InformationRegisters[n]
		sp := tableSpec{name: postgres.InfoRegisterTable(n)}
		sp.orderBy = infoOrder(r)
		out = append(out, sp)
	}
	for _, n := range sortedKeys(reg.ChartsOfAccounts) {
		out = append(out, tableSpec{name: postgres.ChartTable(n), keyed: true})
	}
	for _, n := range sortedKeys(reg.AccountingRegisters) {
		out = append(out, tableSpec{name: postgres.LedgerTable(n), keyed: true})
	}
	if docNumbers {
		out = append(out, tableSpec{name: "irmoq_doc_numbers"})
	}
	return out
}

// infoOrder — ma'lumot registrida to'liq (unikal) tartib: barcha o'lchovlar (+period). Decimal o'lchov bo'lsa
// (matn tartibi sonli emas, Find rad etadi) — nil: jadval bitta so'rovda o'qiladi.
func infoOrder(r *metadata.InformationRegisterDef) []string {
	var cols []string
	for _, f := range r.Dimensions {
		if f.Type == metadata.TypeDecimal {
			return nil
		}
		cols = append(cols, strings.ToLower(f.Name))
	}
	if r.Periodic {
		cols = append(cols, "period")
	}
	return cols
}

func copyTable(ctx context.Context, src storage.Engine, tx storage.Tx, sp tableSpec, page int, logf func(string, ...any)) (int64, error) {
	var total int64
	write := func(table string, recs []storage.Record) error {
		if len(recs) == 0 {
			return nil
		}
		return tx.BulkInsert(ctx, table, recs)
	}
	switch {
	case sp.keyed:
		last := ""
		for {
			q := storage.Query{Table: sp.name, OrderBy: []string{"id"}, Limit: page}
			if last != "" {
				q.Where = []storage.Condition{{Column: "id", Op: storage.OpGt, Value: last}}
			}
			recs, err := src.Find(ctx, q)
			if err != nil {
				return total, err
			}
			if len(recs) == 0 {
				break
			}
			if err := write(sp.name, recs); err != nil {
				return total, err
			}
			total += int64(len(recs))
			for _, st := range sp.sections {
				ids := make([]string, len(recs))
				for i, r := range recs {
					ids[i] = r.ID
				}
				lines, err := src.Find(ctx, storage.Query{Table: st, Where: []storage.Condition{{Column: "doc_id", Op: storage.OpIn, Value: ids}}})
				if err != nil {
					return total, err
				}
				if err := write(st, lines); err != nil {
					return total, err
				}
			}
			last = recs[len(recs)-1].ID
			if len(recs) < page {
				break
			}
			logf("  %s: %d qator", sp.name, total)
		}
	case len(sp.orderBy) > 0:
		for offset := 0; ; {
			recs, err := src.Find(ctx, storage.Query{Table: sp.name, OrderBy: sp.orderBy, Limit: page, Offset: offset})
			if err != nil {
				return total, err
			}
			if err := write(sp.name, recs); err != nil {
				return total, err
			}
			total += int64(len(recs))
			offset += len(recs)
			if len(recs) < page {
				break
			}
			logf("  %s: %d qator", sp.name, total)
		}
	default:
		recs, err := src.Find(ctx, storage.Query{Table: sp.name})
		if err != nil {
			return total, err
		}
		if err := write(sp.name, recs); err != nil {
			return total, err
		}
		total = int64(len(recs))
	}
	logf("  %s: %d qator ko'chirildi", sp.name, total)
	return total, nil
}

func rebuildTotals(ctx context.Context, reg *metadata.SchemaRegistry, dst *postgres.Engine) error {
	dst.ConfigureTotals(reg)
	for _, n := range sortedKeys(reg.Registers) {
		if reg.Registers[n].Totals {
			if err := dst.RebuildTotals(ctx, n); err != nil {
				return fmt.Errorf("transfer: %s jamlanmasini qurishda xato: %w", n, err)
			}
		}
	}
	for _, n := range sortedKeys(reg.AccountingRegisters) {
		if reg.AccountingRegisters[n].Totals {
			if err := dst.RebuildLedgerTotals(ctx, n); err != nil {
				return fmt.Errorf("transfer: %s jamlanmasini qurishda xato: %w", n, err)
			}
		}
	}
	mm, err := dst.CheckTotals(ctx)
	if err != nil {
		return fmt.Errorf("transfer: jamlanmani tekshirishda xato: %w", err)
	}
	if len(mm) > 0 {
		return fmt.Errorf("transfer: qayta qurilgan jamlanma harakatlarga mos emas (%d qator) — bu dastur xatosi", len(mm))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Tekshiruv
// ---------------------------------------------------------------------------

var decimalDeclRe = regexp.MustCompile(`(?i)^DECIMAL_TEXT\(\s*\d+\s*,\s*(\d+)\s*\)$`)

// verifyTable - qatorlar soni va har decimal ustunning aniq yig'indisi (manba decimal matn, nishon NUMERIC).
func verifyTable(ctx context.Context, src, dst *sql.DB, table string) (int64, error) {
	var ns, nd int64
	if err := src.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&ns); err != nil {
		return 0, fmt.Errorf("%s: manba qatorlarini sanashda: %w", table, err)
	}
	if err := dst.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&nd); err != nil {
		return 0, fmt.Errorf("%s: nishon qatorlarini sanashda: %w", table, err)
	}
	if ns != nd {
		return 0, fmt.Errorf("%s: qatorlar soni mos emas (manba %d, nishon %d) — manba ko'chirish paytida o'zgargan bo'lishi mumkin", table, ns, nd)
	}

	rows, err := src.QueryContext(ctx, "SELECT name, type FROM pragma_table_info(?)", table)
	if err != nil {
		return 0, err
	}
	type decCol struct {
		name  string
		scale int32
	}
	var cols []decCol
	for rows.Next() {
		var name, decl string
		if err := rows.Scan(&name, &decl); err != nil {
			rows.Close()
			return 0, err
		}
		if m := decimalDeclRe.FindStringSubmatch(strings.TrimSpace(decl)); m != nil {
			var sc int32
			fmt.Sscanf(m[1], "%d", &sc)
			cols = append(cols, decCol{strings.ToLower(name), sc})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	sort.Slice(cols, func(i, j int) bool { return cols[i].name < cols[j].name })

	for _, c := range cols {
		// Manba: aniq decimal yig'indi (storage/sqlite, decfuncs.go). Oddiy SUM 64 bitli songa sig'masa xato berardi (M11).
		var si sql.NullString
		q := fmt.Sprintf("SELECT irm_dec_sum_s%d(%s) FROM %s", c.scale, c.name, table)
		if err := src.QueryRowContext(ctx, q).Scan(&si); err != nil {
			return 0, fmt.Errorf("%s.%s: manba yig'indisi: %w", table, c.name, err)
		}
		var ds sql.NullString
		if err := dst.QueryRowContext(ctx, fmt.Sprintf("SELECT SUM(%s)::text FROM %s", c.name, table)).Scan(&ds); err != nil {
			return 0, fmt.Errorf("%s.%s: nishon yig'indisi: %w", table, c.name, err)
		}
		if si.Valid != ds.Valid {
			return 0, fmt.Errorf("%s.%s: yig'indi mos emas (bir tomonda NULL)", table, c.name)
		}
		if !si.Valid {
			continue
		}
		want, err := decimal.NewFromString(si.String)
		if err != nil {
			return 0, fmt.Errorf("%s.%s: manba yig'indisi tahlil qilinmadi: %w", table, c.name, err)
		}
		got, err := decimal.NewFromString(ds.String)
		if err != nil {
			return 0, fmt.Errorf("%s.%s: nishon yig'indisi tahlil qilinmadi: %w", table, c.name, err)
		}
		if !want.Equal(got) {
			return 0, fmt.Errorf("%s.%s: decimal yig'indisi mos emas (manba %s, nishon %s)", table, c.name, want.String(), got.String())
		}
	}
	return ns, nil
}

// ---------------------------------------------------------------------------
// Nishon yordamchilari
// ---------------------------------------------------------------------------

var createTableRe = regexp.MustCompile(`(?m)^CREATE TABLE (\S+) `)

func ddlTableNames(stmts []string) []string {
	var out []string
	for _, s := range stmts {
		if m := createTableRe.FindStringSubmatch(s); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func hasTable(names []string, n string) bool {
	for _, x := range names {
		if x == n {
			return true
		}
	}
	return false
}

func requireEmptyTarget(before, schema []string) error {
	var busy []string
	for _, n := range before {
		if ours(n, schema) {
			busy = append(busy, n)
		}
	}
	if len(busy) == 0 {
		return nil
	}
	if len(busy) > 5 {
		busy = append(busy[:5], "...")
	}
	return fmt.Errorf("transfer: nishon baza bo'sh emas (mavjud jadvallar: %s) - bo'sh baza ko'rsating; hech narsaga tegilmadi", strings.Join(busy, ", "))
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// isDeclaredIndex — sxemadagi `indexes:` indeksi (nomi uq_ / dix_ bilan boshlanadi).
func isDeclaredIndex(stmt string) bool {
	for _, prefix := range []string{"INDEX " + storage.IndexPrefixUnique, "INDEX " + storage.IndexPrefixPlain} {
		if strings.Contains(stmt, prefix) {
			return true
		}
	}
	return false
}
