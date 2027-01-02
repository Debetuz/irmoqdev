package transfer

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Ma'lumot registrlari (id-siz jadvallar: offset-sahifalash) va yarim yo'lda xatoda tozalash.
// To'liq hayot sikli (hujjatlar, provodkalar, jamlanmalar, raqamlar) — api/transfer_integration_test.go.

func testEnv(t *testing.T) (*metadata.SchemaRegistry, *sqlite.Engine, *postgres.Engine, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("IRMOQ_TEST_DATABASE_URL o'rnatilmagan — integratsion test skip qilindi")
	}
	reg, err := metadata.LoadDir(filepath.Join("..", "storage", "postgres", "testdata", "schema"))
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	ctx := context.Background()

	sq, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "src.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = sq.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("sqlite.GenerateDDL: %v", err)
	}
	if err := sqlite.ApplyDDL(ctx, sq.DB(), ddl.Statements()); err != nil {
		t.Fatalf("sqlite.ApplyDDL: %v", err)
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("postgres ochish: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("nishonni tozalab bo'lmadi: %v", err)
	}
	return reg, sq, postgres.NewEngine(db), db
}

func insertRow(t *testing.T, e *sqlite.Engine, table, id string, fields map[string]any) {
	t.Helper()
	if err := e.Insert(context.Background(), storage.Record{Table: table, ID: id, Fields: fields}); err != nil {
		t.Fatalf("Insert %s: %v", table, err)
	}
}

func TestTransfer_InformationRegisters_Paged(t *testing.T) {
	ctx := context.Background()
	reg, sq, pg, _ := testEnv(t)

	items := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	for i, id := range items {
		insertRow(t, sq, postgres.CatalogTable("Items"), id, map[string]any{"code": string(rune('A' + i)), "title": "Tovar " + string(rune('A'+i))})
	}
	day := func(d int) time.Time { return time.Date(2026, 9, d, 8, 30, 0, 0, time.UTC) }
	prices := postgres.InfoRegisterTable("Prices")
	for _, p := range []struct {
		item  string
		day   int
		price string
	}{{items[0], 1, "10.00"}, {items[0], 10, "12.50"}, {items[1], 5, "7.25"}, {items[2], 3, "99999999999999.99"}, {items[2], 20, "0.01"}} {
		insertRow(t, sq, prices, "", map[string]any{"item": p.item, "period": day(p.day), "price": p.price})
	}
	upsert := func(item string) {
		t.Helper()
		// Ombor katalogi ham kerak.
		wh := uuid.NewString()
		insertRow(t, sq, postgres.CatalogTable("Warehouses"), wh, map[string]any{"code": "W" + item[:4], "title": "Ombor"})
		if err := sq.Upsert(ctx, storage.Record{Table: postgres.InfoRegisterTable("ItemDefaultWarehouse"), Fields: map[string]any{"item": item, "warehouse": wh}}, []string{"item"}); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
	}
	upsert(items[0])
	upsert(items[1])

	rep, err := SQLiteToPostgres(ctx, reg, sq, pg, Options{PageSize: 2})
	if err != nil {
		t.Fatalf("SQLiteToPostgres: %v", err)
	}
	counts := map[string]int64{}
	for _, tr := range rep.Tables {
		counts[tr.Table] = tr.Rows
	}
	if counts[prices] != 5 || counts[postgres.InfoRegisterTable("ItemDefaultWarehouse")] != 2 || counts[postgres.CatalogTable("Items")] != 3 {
		t.Fatalf("hisobotdagi qatorlar: %v", counts)
	}

	// Nishonda qiymatlar aniq va davr UTC'da.
	recs, err := pg.Find(ctx, storage.Query{Table: prices, OrderBy: []string{"period"}})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 5 {
		t.Fatalf("nishonda %d qator, 5 kutilgandi", len(recs))
	}
	seen := map[string]bool{}
	for _, r := range recs {
		seen[r.Fields["price"].(string)] = true
	}
	for _, want := range []string{"10.00", "12.50", "7.25", "99999999999999.99", "0.01"} {
		if !seen[want] {
			t.Errorf("narx %s nishonda yo'q: %v", want, seen)
		}
	}
	got := recs[0].Fields["period"].(time.Time)
	if got.Location() != time.UTC {
		t.Errorf("davr UTC'da emas: %v", got.Location())
	}
}

func TestTransfer_FailureLeavesTargetEmpty(t *testing.T) {
	ctx := context.Background()
	reg, sq, pg, db := testEnv(t)

	// Manbada yetim havola (FK tekshiruvi o'chirilgan ulanishda) — nishonda FK qo'shishda yiqiladi.
	conn, err := sq.DB().Conn(ctx)
	if err != nil {
		t.Fatalf("Conn: %v", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatalf("PRAGMA: %v", err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO info_prices (item, period, price, created_at) VALUES (?, ?, ?, ?)",
		uuid.NewString(), "2026-09-01T00:00:00Z", "1.00", "2026-09-01T00:00:00Z"); err != nil {
		t.Fatalf("yetim qator: %v", err)
	}

	_, err = SQLiteToPostgres(ctx, reg, sq, pg, Options{})
	if err == nil || !strings.Contains(err.Error(), "FK") {
		t.Fatalf("FK xatosi kutilgandi: %v", err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'").Scan(&n); err != nil {
		t.Fatalf("jadvallarni sanash: %v", err)
	}
	if n != 0 {
		t.Errorf("xatodan keyin nishonda %d ta jadval qolgan (0 kutilgandi)", n)
	}
}

// runtimeRows - iş vaqtida yaratiladigan jadvallar (sxema DDL'iga kirmaydi) manbada bor va böş emas.
func runtimeRows(t *testing.T, sq *sqlite.Engine) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(sq.EnsureOutbox(ctx))
	_, err := sq.MaxChangeSeq(ctx)
	must(err)
	_, err = sq.GetIdempotency(ctx, "", "")
	must(err)
	_, err = sq.AllVersions(ctx)
	must(err)
	must(sq.SetSetting(ctx, "lock_date", "2026-01-31"))
	must(sq.AddAttachment(ctx, storage.Attachment{ID: uuid.NewString(), Table: "catalog_items", ObjectID: uuid.NewString(), FileName: "a.txt", CreatedAt: now}, []byte("mazmun")))
	must(sq.AppendEvent(ctx, storage.ObjectEvent{Kind: "catalog", Object: "Items", ObjectID: uuid.NewString(), Action: "create"}))
	must(sq.EnsureCalls(ctx))
	must(sq.SaveCall(ctx, storage.PhoneCallRecord{ID: "q1", Line: "Buyurtma", Phone: "+998901234567", StartedAt: time.UnixMilli(1700000000123), Seconds: 65, EndReason: "caller", Orders: 1,
		AudioIn: 10, TextIn: 20, AudioOut: 30, TextOut: 40, Cost: "0.0125", Detail: "{\"gap\":\"Қ salom\x00\"}"}))
	must(sq.SaveCall(ctx, storage.PhoneCallRecord{ID: "q2", Line: "Buyurtma", StartedAt: time.UnixMilli(1700000100000), Test: true}))
	if ok, err := sq.LeaseLine(ctx, "Buyurtma", "eski", time.Minute); err != nil || !ok {
		t.Fatalf("ijara: %v %v", ok, err)
	}
	for _, q := range []string{
		"INSERT INTO irmoq_outbox (id, endpoint, method, path, body, headers, msg_key, recorder_type, recorder_id, status, attempts, next_at, locked_until, last_error, resp_status, resp_body, created_at, sent_at) VALUES " +
			"('m1', 'soliq', 'POST', '/x', '{\"s\":\"Қ 12.50\"}', '{\"A\":\"b\"}', 'k1', 'Invoice', 'd1', 'pending', 2, 1700000000123, 0, 'xato', 503, 'band', 1700000000000, NULL), " +
			"('m2', 'soliq', 'POST', '/x', '{}', '{}', 'k2', 'Invoice', 'd2', 'sent', 1, 1700000000123, 0, '', 200, 'ok', 1700000000000, 1700000009999)",
		"INSERT INTO irmoq_changes (kind, object, object_id, origin, at) VALUES ('catalog', 'Items', 'o1', '', '2026-09-01T00:00:00.5Z'), ('catalog', 'Items', 'o2', 'B1', '2026-09-02T00:00:00Z'), ('catalog', 'Items', 'o3', '', '2026-09-03T00:00:00Z')",
		"DELETE FROM irmoq_changes WHERE seq IN (1, 3)", // tasdiqlangani tozalangan: oxirgi raqam jurnalda qolmagan
		"INSERT INTO irmoq_idempotency (scope, key, hash, status, body, created_at) VALUES ('s', 'k', 'h', 201, '{\"id\":\"1\"}', " + fmt.Sprint(now.Unix()) + ")",
	} {
		if _, err := sq.DB().ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func publicTables(t *testing.T, db *sql.DB) (out []string) {
	t.Helper()
	rows, err := db.Query("SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

// Yuborilmagan xabarlar va almaşuv jurnali ham köçadi (M4): ilgari ular jimgina tuşib qolardi, jurnal raqami esa 1 dan boşlanib, yangi
// özgarişlar «yuborilgan» deb hisoblanardi.
func TestTransfer_RuntimeTables(t *testing.T) {
	ctx := context.Background()
	reg, sq, pg, db := testEnv(t)
	runtimeRows(t, sq)
	var logs []string
	if _, err := SQLiteToPostgres(ctx, reg, sq, pg, Options{Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}); err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if strings.Contains(l, "DIQQAT") {
			t.Errorf("ogohlantiriş: %s", l)
		}
	}
	// Manbadagi hamma xizmat jadvali nişonda ham bor va qatorlari teng.
	rows, err := sq.DB().Query("SELECT name FROM sqlite_master WHERE type = 'table' AND (name LIKE 'irmoq~_%' ESCAPE '~' OR name LIKE 'sys~_%' ESCAPE '~') ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	rows.Close()
	if len(names) < 7 {
		t.Fatalf("test manbasida jadvallar kam: %v", names)
	}
	for _, n := range names {
		if notCopied[n] != "" {
			continue
		}
		var a, b int
		if err := sq.DB().QueryRow("SELECT count(*) FROM " + n).Scan(&a); err != nil {
			t.Fatal(err)
		}
		if a == 0 {
			continue // nişonda birinçi işlatilganda yaratiladi
		}
		if err := db.QueryRow("SELECT count(*) FROM " + n).Scan(&b); err != nil || a != b {
			t.Errorf("%s: manbada %d, nişonda %d (%v)", n, a, b, err)
		}
	}
	msgs, err := pg.ListOutbox(ctx, storage.OutboxFilter{})
	if err != nil || len(msgs) != 2 {
		t.Fatalf("navbat: %v %v", msgs, err)
	}
	for _, m := range msgs {
		if m.ID == "m1" && (m.Status != storage.OutboxPending || m.Attempts != 2 || m.Body != `{"s":"Қ 12.50"}` || m.Headers["A"] != "b" || m.NextAt.UnixMilli() != 1700000000123 || m.RespStatus != 503) {
			t.Errorf("kutayotgan xabar: %+v", m)
		}
		if m.ID == "m2" && (m.Status != storage.OutboxSent || m.SentAt == nil || m.SentAt.UnixMilli() != 1700000009999) {
			t.Errorf("yuborilgan xabar: %+v", m)
		}
	}
	chs, err := pg.ChangesAfter(ctx, 0, 10)
	if err != nil || len(chs) != 1 || chs[0].Seq != 2 || chs[0].ObjectID != "o2" || chs[0].Origin != "B1" || !chs[0].At.Equal(time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("jurnal: %+v %v", chs, err)
	}
	if n, err := pg.MaxChangeSeq(ctx); n != 3 || err != nil { // keyingisi 4: 3 tugunlarga yuborilgan
		t.Errorf("oxirgi raqam %d %v, 3 kutilgan", n, err)
	}
	if r, err := pg.GetIdempotency(ctx, "s", "k"); err != nil || r == nil || r.Status != 201 {
		t.Errorf("idempotentlik kaliti: %+v %v", r, err)
	}
	if c, err := pg.GetCall(ctx, "q1"); err != nil || c.Line != "buyurtma" || c.Phone != "+998901234567" || c.StartedAt.UnixMilli() != 1700000000123 || c.Seconds != 65 || c.EndReason != "caller" ||
		c.Test || c.Orders != 1 || c.AudioIn != 10 || c.TextIn != 20 || c.AudioOut != 30 || c.TextOut != 40 || c.Cost != "0.0125" || c.Detail != `{"gap":"Қ salom"}` {
		t.Errorf("qönğiroq: %+v %v", c, err)
	}
	if c, err := pg.GetCall(ctx, "q2"); err != nil || !c.Test || c.Phone != "" || c.Cost != "" {
		t.Errorf("sinov qönğiroği: %+v %v", c, err)
	}
	if ok, err := pg.LeaseLine(ctx, "Buyurtma", "yangi", time.Minute); err != nil || !ok { // ijara köçmaydi: yangi server liniyani darhol oladi
		t.Errorf("köçgandan keyin ijara: %v %v", ok, err)
	}
}

// Köçiriş istalgan joyda uzilsa nişonda heç narsa qolmaydi va qayta urinilsa ötadi (M7).
func TestTransfer_InterruptedLeavesNothing(t *testing.T) {
	reg, sq, _, db := testEnv(t)
	runtimeRows(t, sq)
	if _, err := db.Exec("CREATE TABLE begona (x int)"); err != nil { // nişondagi boşqa jadvalga tegilmaydi
		t.Fatal(err)
	}
	for _, at := range []string{"jamlanmalar", "sozlamalar ko'chirildi", "ilova fayllar ko'chirildi", "obyekt tarixi ko'chirildi"} {
		ctx, cancel := context.WithCancel(context.Background())
		hit := false
		_, err := SQLiteToPostgres(ctx, reg, sq, postgres.NewEngine(db), Options{Logf: func(f string, a ...any) {
			if strings.Contains(fmt.Sprintf(f, a...), at) {
				hit = true
				cancel()
			}
		}})
		cancel()
		if !hit || err == nil {
			t.Fatalf("%s: uzilmadi (%v, %v)", at, hit, err)
		}
		if left := publicTables(t, db); len(left) != 1 || left[0] != "begona" {
			t.Errorf("%s da uzilgaç nişonda qoldi: %v", at, left)
		}
	}
	if _, err := SQLiteToPostgres(context.Background(), reg, sq, postgres.NewEngine(db), Options{}); err != nil {
		t.Errorf("qayta uriniş: %v", err)
	}
}

// Nişonda boşqa bazaning xizmat jadvallari bor (masalan eski versiyada uzilgan köçirişdan): ikki baza aralaşmaydi.
func TestTransfer_TargetHasRuntimeTables(t *testing.T) {
	ctx := context.Background()
	reg, sq, pg, db := testEnv(t)
	if err := pg.SetSetting(ctx, "lock_date", "2020-01-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := SQLiteToPostgres(ctx, reg, sq, pg, Options{}); err == nil || !strings.Contains(err.Error(), "irmoq_settings") {
		t.Errorf("rad etilişi kerak edi: %v", err)
	}
	if left := publicTables(t, db); len(left) != 1 {
		t.Errorf("nişon özgardi: %v", left)
	}
}

// Ikki köçiriş bir nişonga bir vaqtda: ikkinçisi darhol rad etiladi va birinçisining jadvallariga tegmaydi. Ilgari yutqazgani yiqilib,
// "özi yaratgan" deb golibning jadvallarini öçirardi (O131).
func TestTransfer_TwoAtOnce(t *testing.T) {
	ctx := context.Background()
	reg, sq, pg, db := testEnv(t)
	runtimeRows(t, sq)
	var second error
	ran := false
	rep, err := SQLiteToPostgres(ctx, reg, sq, pg, Options{Logf: func(f string, a ...any) {
		if !ran && strings.Contains(f, "ta jadval yaratilmoqda") { // tekşiruvdan ötdi, hali jadval yöq
			ran = true
			_, second = SQLiteToPostgres(ctx, reg, sq, postgres.NewEngine(db), Options{})
		}
	}})
	if !ran || second == nil || !strings.Contains(second.Error(), "boshqa ko'chirish") {
		t.Errorf("ikkinçi köçiriş: %v", second)
	}
	if err != nil || rep == nil {
		t.Fatalf("birinçi köçiriş: %v", err)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM irmoq_outbox").Scan(&n); err != nil || n != 2 {
		t.Errorf("birinçisining navbati: %d %v", n, err)
	}
	if _, err := SQLiteToPostgres(ctx, reg, sq, pg, Options{}); err == nil || strings.Contains(err.Error(), "boshqa ko'chirish") {
		t.Errorf("qulf boşamagan yoki töla nişon qabul qilindi: %v", err)
	}
}

// search_path dagi keyingi sxemada boşqa baza bor: böş "tenant" sxemasi uni yaşirmaydi (O131).
func TestTransfer_TargetVisibleInSearchPath(t *testing.T) {
	ctx := context.Background()
	reg, sq, _, db := testEnv(t)
	if _, err := db.Exec("CREATE TABLE irmoq_settings (key text); DROP SCHEMA IF EXISTS tenant CASCADE; CREATE SCHEMA tenant"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = db.Exec("DROP SCHEMA tenant CASCADE") }()
	dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	db2, err := sql.Open("postgres", dsn+sep+"search_path=tenant,public")
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	if _, err := SQLiteToPostgres(ctx, reg, sq, postgres.NewEngine(db2), Options{}); err == nil || !strings.Contains(err.Error(), "irmoq_settings") {
		t.Errorf("rad etilişi kerak edi: %v", err)
	}
}

// Yuborilmagan xabarning tanasi yoki kaliti jimgina özgarmaydi: PostgreSQL uni saqlay olmasa köçiriş sababini aytib töxtaydi. Taşqi tizim
// javobi va yuborib bölingan xabar esa köçirişga tösiq emas. Nomi tirnoqli eski xizmat jadvali ham (O131).
func TestTransfer_OddBytes(t *testing.T) {
	ctx := context.Background()
	reg, sq, _, db := testEnv(t)
	runtimeRows(t, sq)
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := sq.DB().Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	run(`CREATE TABLE "irmoq_eski-v1" (x)`)
	run(`INSERT INTO "irmoq_eski-v1" VALUES (1)`)
	run("UPDATE irmoq_outbox SET resp_body = ?, last_error = ?", "a\x00b", "c\xffd")
	run("UPDATE irmoq_outbox SET body = ? WHERE id = 'm2'", "yuborilgan\x00")
	for col, was := range map[string]string{"body": "{}", "msg_key": "k1"} {
		run("UPDATE irmoq_outbox SET "+col+" = ? WHERE id = 'm1'", "x\x00y")
		if _, err := SQLiteToPostgres(ctx, reg, sq, postgres.NewEngine(db), Options{}); err == nil || !strings.Contains(err.Error(), "id=m1") || !strings.Contains(err.Error(), col) {
			t.Errorf("%s: %v", col, err)
		}
		run("UPDATE irmoq_outbox SET "+col+" = ? WHERE id = 'm1'", was)
	}
	var logs strings.Builder
	if _, err := SQLiteToPostgres(ctx, reg, sq, postgres.NewEngine(db), Options{Logf: func(f string, a ...any) { fmt.Fprintf(&logs, f+"\n", a...) }}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "DIQQAT: irmoq_eski-v1") {
		t.Error("notaniş jadval haqida ogohlantiriş yöq")
	}
	var resp, last string
	if err := db.QueryRow("SELECT resp_body, last_error FROM irmoq_outbox WHERE id = 'm1'").Scan(&resp, &last); err != nil || resp != "ab" || last != "c\uFFFDd" {
		t.Errorf("diagnostika: %q %q %v", resp, last, err)
	}
}

// Yiğindi 64 bitli butun songa siğmasa ham tekşiruv aniq hisoblaydi (M11).
func TestTransfer_HugeSum(t *testing.T) {
	ctx := context.Background()
	reg, sq, pg, _ := testEnv(t)
	item := uuid.NewString()
	insertRow(t, sq, postgres.CatalogTable("Items"), item, map[string]any{"code": "A", "title": "A"})
	if _, err := sq.DB().Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 1000)
INSERT INTO info_prices (item, period, price, created_at) SELECT ?, strftime('%Y-%m-%dT%H:%M:%SZ', '2026-01-01', '+' || i || ' minutes'), '99999999999999.99', '2026-01-01T00:00:00Z' FROM n`, item); err != nil {
		t.Fatal(err)
	}
	rep, err := SQLiteToPostgres(ctx, reg, sq, pg, Options{})
	if err != nil {
		t.Fatalf("katta yiğindi: %v", err)
	}
	if rep.Rows < 1000 {
		t.Errorf("qatorlar: %d", rep.Rows)
	}
}
