package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Qoldiq nazorati (2026-09-16) — demo sxemaning O'ZI ustida
// (cmd/irmoqdemo/schema: Receipt + Sale skriptlari haqiqatan ishga tushadi).
// 1C mantiqi: operativ o'tkazish (sana bugun) joriy qoldiqni tekshiradi, o'tgan
// sana bilan o'tkazish tekshirmaydi.

// stockControlToday — testlardagi "bugun" (Server.Now).
var stockControlToday = time.Date(2026, 9, 16, 12, 0, 0, 0, time.Local)

func demoSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDir(filepath.Join("..", "cmd", "irmoqdemo", "schema"))
	if err != nil {
		t.Fatalf("demo sxema: %v", err)
	}
	return reg
}

// sequenced - registrni natijasi tartibga bog'liq deb belgilaydi (`sequence: true`): demo sxemada FIFO yöq.
func sequenced(reg *metadata.SchemaRegistry, register string) *metadata.SchemaRegistry {
	yes := true
	reg.Registers[register].Sequence = &yes
	return reg
}

func fixedNow() time.Time { return stockControlToday }

// demoCounterparty — demo sxemadagi Counterparties spravochnigiga element
// qo'shadi (2026-09-18'dan Receipt.supplier va Sale.customer — shu
// spravochnikka havola, provodkalarda subconto sifatida ishlatiladi).
func demoCounterparty(t *testing.T, ts *httptest.Server, title string) string {
	t.Helper()
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counterparties", map[string]any{"title": title, "tin": "123456789"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("kontragent: %d %v", resp.StatusCode, body)
	}
	return body["id"].(string)
}

// testServerSQLiteDemo / testServerPostgresDemo — demo sxema (cmd/irmoqdemo/
// schema) ustidagi test serveri. now nil bo'lsa — haqiqiy soat (Server.Now).
func testServerSQLiteDemo(t *testing.T, now func() time.Time) *httptest.Server {
	t.Helper()
	return testServerSQLiteDemoWith(t, now, nil)
}

// testServerSQLiteDemoWith — mod (nil bo'lmasa) Routes() dan oldin Server'ni sozlaydi (masalan AuthPath).
func testServerSQLiteDemoWith(t *testing.T, now func() time.Time, mod func(*Server)) *httptest.Server {
	t.Helper()
	return testServerSQLiteReg(t, demoSchema(t), now, mod)
}

// testServerSQLiteReg — berilgan sxema ustida SQLite test serveri (DDL, hisoblar rejasi, jamlanmalar).
func testServerSQLiteReg(t *testing.T, reg *metadata.SchemaRegistry, now func() time.Time, mod func(*Server)) *httptest.Server {
	t.Helper()
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "irmoq.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if err := sqlite.ApplyDDL(context.Background(), eng.DB(), ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v", err)
	}
	// Hisoblar rejasi (2026-09-18'dan demo sxemada bor) — provodkalar
	// chart_<Nom>'ga FK orqali bog'langan, shuning uchun seed shart
	// (standalone ham birinchi ishga tushishda shunday qiladi).
	if err := sqlite.SeedAllChartsOfAccounts(context.Background(), eng.DB(), reg); err != nil {
		t.Fatalf("SeedAllChartsOfAccounts: %v", err)
	}
	// Demo sxemada Stock va Journal jamlanmalari yoqilgan — API testlari jamlanma yo'lini ham sinaydi.
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatalf("ConfigureTotals: %v", err)
	}
	srv := NewServer(reg, eng)
	srv.Now = now
	if mod != nil {
		mod(srv)
	}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts
}

func testServerPostgresDemo(t *testing.T, now func() time.Time) *httptest.Server {
	return testServerPostgresDemoWith(t, now, nil)
}

func testServerPostgresDemoWith(t *testing.T, now func() time.Time, mod func(*Server)) *httptest.Server {
	t.Helper()
	return testServerPostgresReg(t, demoSchema(t), now, mod)
}

// testServerPostgresReg — berilgan sxema ustida PostgreSQL test serveri.
func testServerPostgresReg(t *testing.T, reg *metadata.SchemaRegistry, now func() time.Time, mod func(*Server)) *httptest.Server {
	t.Helper()
	db := testDB(t)
	freshSchema(t, db, reg)
	eng := postgres.NewEngine(db)
	eng.ConfigureTotals(reg)
	srv := NewServer(reg, eng)
	srv.Now = now
	if mod != nil {
		mod(srv)
	}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts
}

func TestSQLite_StockControl_DemoSchema(t *testing.T) {
	runStockControl(t, testServerSQLiteDemo(t, fixedNow))
}

func TestIntegration_StockControl_DemoSchema(t *testing.T) {
	runStockControl(t, testServerPostgresDemo(t, fixedNow))
}

func runStockControl(t *testing.T, ts *httptest.Server) {
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	resp, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "5000.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, item)
	}
	itemID := item["id"].(string)
	cp := demoCounterparty(t, ts, "Kontragent")

	create := func(doc string, header map[string]any, qtys ...string) string {
		t.Helper()
		rows := make([]map[string]any, len(qtys))
		for i, q := range qtys {
			rows[i] = map[string]any{"item": itemID, "quantity": q, "price": "5000.00"}
			if doc == "Sale" {
				rows[i]["price"] = "6000.00"
			}
		}
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{
			"header": header, "sections": map[string]any{"rows": rows},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s yaratilmadi: %d %v", doc, resp.StatusCode, body)
		}
		return body["id"].(string)
	}
	post := func(doc, id, period string) (int, map[string]any) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/post", map[string]any{"period": period})
		return resp.StatusCode, body
	}
	stock := func() string {
		t.Helper()
		resp, got := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/registers/Stock/balances", map[string]any{
			"resources": []string{"quantity"}, "keys": []map[string]any{{"item": itemID}},
		})
		if resp.StatusCode != http.StatusOK || len(got) != 1 {
			t.Fatalf("balances: %d %v", resp.StatusCode, got)
		}
		res, _ := got[0]["resources"].(map[string]any)
		q, _ := res["quantity"].(string)
		// Backend'lar shkalani turlicha qaytarishi mumkin ("10.000" / "10");
		// solishtirish uchun ortiqcha nollar olib tashlanadi.
		if strings.Contains(q, ".") {
			q = strings.TrimRight(strings.TrimRight(q, "0"), ".")
		}
		return q
	}

	// Kirim o'tgan sana bilan — operativ emas.
	receipt := create("Receipt", map[string]any{"supplier": cp}, "10")
	if code, body := post("Receipt", receipt, "2026-09-01T09:00:00Z"); code != http.StatusOK || body["operative"] != false {
		t.Fatalf("Receipt post: %d %v", code, body)
	}

	// Bugungi sotuv, bitta tovar ikki qatorda: 6 + 5 = 11 > 10 — rad etiladi.
	tooMuch := create("Sale", map[string]any{"customer": cp}, "6", "5")
	code, body := post("Sale", tooMuch, "2026-09-16T10:30:00Z")
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("yetarli bo'lmagan qoldiq: 422 kutilgandi, olingani %d %v", code, body)
	}
	// Foydalanuvchi faqat skript xabarini ko'radi; ichki zanjir — detail'da.
	if body["error"] != "qoldiq yetarli emas: omborda 10, kerak 11" {
		t.Errorf("error: %v", body)
	}
	if d, _ := body["detail"].(string); !strings.Contains(d, "skript rad etdi") {
		t.Errorf("detail: %v", body)
	}
	if got := countRows(t, ts, "/api/v1/registers/Stock", tooMuch); got != 0 {
		t.Errorf("rad etilgan hujjat harakat yozmasligi kerak edi: %d", got)
	}
	if q := stock(); q != "10" {
		t.Errorf("qoldiq o'zgarmasligi kerak edi: %s", q)
	}

	// Bugungi sotuv 6 + 4 = 10 — aynan yetadi.
	exact := create("Sale", map[string]any{"customer": cp}, "6", "4")
	if code, body := post("Sale", exact, "2026-09-16T11:00:00Z"); code != http.StatusOK || body["operative"] != true {
		t.Fatalf("aynan yetarli qoldiq: %d %v", code, body)
	}
	if q := stock(); q != "0" {
		t.Errorf("qoldiq 0 bo'lishi kerak edi: %s", q)
	}

	// O'tgan sana bilan sotuv — 1C'dagidek tekshirilmaydi, qoldiq manfiyga ketadi.
	backdated := create("Sale", map[string]any{"customer": cp}, "1")
	if code, body := post("Sale", backdated, "2026-09-10T15:00:00Z"); code != http.StatusOK || body["operative"] != false {
		t.Fatalf("o'tgan sana: %d %v", code, body)
	}
	if q := stock(); q != "-1" {
		t.Errorf("qoldiq -1 bo'lishi kerak edi: %s", q)
	}

	// Kelajak sana ham operativ emas.
	future := create("Sale", map[string]any{"customer": cp}, "1")
	if code, body := post("Sale", future, "2026-09-17T09:00:00Z"); code != http.StatusOK || body["operative"] != false {
		t.Fatalf("kelajak sana: %d %v", code, body)
	}

	// Endi bugungi sotuv joriy manfiy qoldiqni ko'radi.
	today := create("Sale", map[string]any{"customer": cp}, "1")
	code, body = post("Sale", today, "2026-09-16T23:59:59Z")
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("manfiy qoldiqda operativ sotuv: 422 kutilgandi, olingani %d %v", code, body)
	}
	if body["error"] != "qoldiq yetarli emas: omborda -2, kerak 1" {
		t.Errorf("xato matni: %v", body)
	}
}

func TestIsOperative(t *testing.T) {
	now := time.Date(2026, 9, 16, 0, 30, 0, 0, time.FixedZone("UZT", 5*3600))
	cases := []struct {
		period string
		want   bool
	}{
		{"2026-09-16T00:00:00Z", true},
		{"2026-09-16T23:59:59Z", true},
		{"2026-09-15T23:59:59Z", false},
		{"2026-09-17T00:00:00Z", false},
		{"2025-09-16T10:00:00Z", false},
	}
	for _, c := range cases {
		p, err := time.Parse(time.RFC3339, c.period)
		if err != nil {
			t.Fatal(err)
		}
		if got := isOperative(p, now); got != c.want {
			t.Errorf("isOperative(%s) = %v, %v kutilgandi", c.period, got, c.want)
		}
	}
}
