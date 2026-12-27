package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

func TestSQLite_UnpostLog(t *testing.T) {
	var store storage.Engine
	ts := testServerSQLiteDemoWith(t, fixedNow, func(s *Server) {
		s.AuthPath = filepath.Join(t.TempDir(), "auth.json")
		store = s.Store
	})
	runUnpostLog(t, ts, store)
}

func TestIntegration_UnpostLog(t *testing.T) {
	var store storage.Engine
	ts := testServerPostgresDemoWith(t, fixedNow, func(s *Server) {
		s.AuthPath = filepath.Join(t.TempDir(), "auth.json")
		store = s.Store
	})
	runUnpostLog(t, ts, store)
}

// B60: Unpost o'chirgan har harakat va provodkaning nusxasi shu tranzaksiyada izga yoziladi.
func runUnpostLog(t *testing.T, ts *httptest.Server, store storage.Engine) {
	base := ts.URL + "/api/v1"
	_, unit := doJSON(t, http.MethodPost, base+"/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, base+"/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "5000.00"})
	cp := demoCounterparty(t, ts, "Kontragent")
	mkDoc := func(doc, party string, rows ...map[string]any) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+"/documents/"+doc, map[string]any{"header": map[string]any{party: cp}, "sections": map[string]any{"rows": rows}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %v", doc, b)
		}
		return b["id"].(string)
	}
	post := func(doc, id, period string) {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPost, base+"/documents/"+doc+"/"+id+"/post", map[string]any{"period": period}); resp.StatusCode != http.StatusOK {
			t.Fatalf("post %s: %v", doc, b)
		}
	}
	rec := mkDoc("Receipt", "supplier",
		map[string]any{"item": item["id"], "quantity": "2.5", "price": "100.10"},
		map[string]any{"item": item["id"], "quantity": "1", "price": "0.01"})
	post("Receipt", rec, "2026-09-01T10:00:00Z")

	// Sotuv keyinroq - kirimni bekor qilish rad etiladi: iz yozilmasligi kerak.
	sale := mkDoc("Sale", "customer", map[string]any{"item": item["id"], "quantity": "1", "price": "6000.00"})
	post("Sale", sale, "2026-09-05T10:00:00Z")
	if resp, _ := doJSON(t, http.MethodPost, base+"/documents/Receipt/"+rec+"/unpost", nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("keyingi hujjat bor - rad etilishi kerak edi: %d", resp.StatusCode)
	}
	if _, l := doJSONArray(t, http.MethodGet, base+"/unpost-log", nil); len(l) != 0 {
		t.Fatalf("rad etilgan Unpost iz qoldirdi: %v", l)
	}

	// Sotuvni o'chirishga belgilash (o'tkazishdan chiqariladi) -> sabab deletion_mark.
	if resp, b := doJSON(t, http.MethodPost, base+"/documents/Sale/"+sale+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode/100 != 2 {
		t.Fatalf("belgilash: %v", b)
	}
	// Kirimni bekor qilish -> sabab unpost.
	if resp, _ := doJSON(t, http.MethodPost, base+"/documents/Receipt/"+rec+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d", resp.StatusCode)
	}
	_, l := doJSONArray(t, http.MethodGet, base+"/documents/Receipt/"+rec+"/unpost-log", nil)
	if len(l) != 1 || l[0]["reason"] != "unpost" || l[0]["doc_id"] != rec || l[0]["number"] == "" {
		t.Fatalf("kirim izi: %v", l)
	}
	rows := l[0]["rows"].(map[string]any)
	moves, entries := rows["register_stock"].([]any), rows["ledger_journal"].([]any)
	if len(moves) != 2 || len(entries) != 2 {
		t.Fatalf("izdagi qatorlar: %v", rows)
	}
	// Jadval qaysi registr ekani (D-F13): UI "register_stock" o'rniga registr nomini ko'rsatadi.
	src := l[0]["sources"].(map[string]any)
	if g := src["register_stock"].(map[string]any); g["group"] != "registers" || g["name"] != "Stock" {
		t.Errorf("sources register_stock: %v", g)
	}
	if g := src["ledger_journal"].(map[string]any); g["group"] != "ledgers" || g["name"] != "Journal" {
		t.Errorf("sources ledger_journal: %v", g)
	}
	if _, ok := entries[0].(map[string]any)["subconto_dt"].(map[string]any); !ok {
		t.Errorf("subkonto obyekt bo'lishi kerak: %v", entries[0])
	}
	// Invariant: izdagi summa o'chirilgan harakatlar summasiga tiyinigacha teng (2.5 + 1; 250.25 + 0.01).
	sum := func(list []any, field string) decimal.Decimal {
		total := decimal.Zero
		for _, r := range list {
			total = total.Add(decimal.RequireFromString(r.(map[string]any)[field].(string)))
		}
		return total
	}
	if q := sum(moves, "quantity"); !q.Equal(decimal.RequireFromString("3.5")) {
		t.Errorf("izdagi miqdor %s, kutilgan 3.5", q)
	}
	if a := sum(entries, "amount"); !a.Equal(decimal.RequireFromString("250.26")) {
		t.Errorf("izdagi summa %s, kutilgan 250.26", a)
	}
	_, all := doJSONArray(t, http.MethodGet, base+"/unpost-log", nil)
	if len(all) != 2 || all[0]["doc_id"] != rec || all[1]["reason"] != "deletion_mark" {
		t.Fatalf("umumiy jurnal (eng yangisi birinchi): %v", all)
	}
	// Jurnal append-only: o'zgartirib ham, o'chirib ham bo'lmaydi.
	ctx := context.Background()
	if err := store.Update(ctx, storage.UnpostLogTable, all[0]["id"].(string), map[string]any{"user_name": "x"}, -1); err == nil {
		t.Error("jurnalni o'zgartirish rad etilishi kerak edi")
	}
	tx, err := store.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.DeleteWhere(ctx, storage.UnpostLogTable, []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: rec}}); err == nil {
		t.Error("jurnaldan o'chirish rad etilishi kerak edi")
	}
	_ = tx.Rollback(ctx)

	// Faqat admin: auth yoqilgach admin bo'lmagan foydalanuvchiga 403.
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/users", "", map[string]any{"name": "boss", "password": pw, "roles": []string{"admin"}})
	admin := rbacLogin(t, ts.URL, "boss", pw)
	rbacCall(t, "POST", base+"/users", admin, map[string]any{"name": "keeper", "password": pw, "roles": []string{"Storekeeper"}})
	keeper := rbacLogin(t, ts.URL, "keeper", pw)
	if code, _ := rbacCall(t, "GET", base+"/documents/Receipt/"+rec+"/unpost-log", keeper, nil); code != http.StatusForbidden {
		t.Fatalf("admin bo'lmagan: %d", code)
	}
	// Foydalanuvchi nomi izga yoziladi.
	post2 := func(tok string) {
		rbacCall(t, "POST", base+"/documents/Receipt/"+rec+"/post", tok, map[string]any{"period": "2026-09-01T10:00:00Z"})
		rbacCall(t, "POST", base+"/documents/Receipt/"+rec+"/unpost", tok, nil)
	}
	post2(keeper)
	code, list := rbacCallArr(t, base+"/unpost-log?limit=1", admin)
	if code != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["user"] != "keeper" {
		t.Fatalf("foydalanuvchi nomi: %d %v", code, list)
	}
}
