package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
	"github.com/Debetuz/irmoqdev/transfer"
)

// SQLite -> PostgreSQL ko'chirish (2026-09-19), uchidan-uchiga: demo sxema ustida SQLite'da haqiqiy
// hujjatlar (o'tkazilgan, qoralama, bekor qilingan), dasturda qo'shilgan hisob, o'chirishga belgilangan
// element yaratiladi; ko'chirishdan keyin PostgreSQL ustidagi ALOHIDA server xuddi shu ma'lumotni beradi
// va ishlashda davom etadi (raqam hisoblagichi, Unpost).

func TestIntegration_TransferSQLiteToPostgres(t *testing.T) {
	ctx := context.Background()
	pgdb := testDB(t) // IRMOQ_TEST_DATABASE_URL yo'q bo'lsa skip
	reg := demoSchema(t)

	sq, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "irmoq.db"))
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
	if err := sqlite.SeedAllChartsOfAccounts(ctx, sq.DB(), reg); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := sq.ConfigureTotals(reg); err != nil {
		t.Fatalf("ConfigureTotals: %v", err)
	}
	srcSrv := NewServer(reg, sq)
	srcSrv.Now = fixedNow
	src := httptest.NewServer(srcSrv.Routes())
	t.Cleanup(src.Close)

	// --- Manba ma'lumoti ---
	_, unit := doJSON(t, http.MethodPost, src.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, src.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "6000.00"})
	_, item2 := doJSON(t, http.MethodPost, src.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Ruchka", "unit": unit["id"], "price": "1500.50"})
	supplier := demoCounterparty(t, src, "Ta'minotchi MChJ")
	customer := demoCounterparty(t, src, "Xaridor MChJ")

	create := func(doc string, header map[string]any, rows []map[string]any) string {
		t.Helper()
		sections := map[string]any{}
		if rows != nil {
			sections["rows"] = rows
		}
		resp, body := doJSON(t, http.MethodPost, src.URL+"/api/v1/documents/"+doc, map[string]any{"header": header, "sections": sections})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, body)
		}
		return body["id"].(string)
	}
	post := func(doc, id, period string) {
		t.Helper()
		if resp, body := doJSON(t, http.MethodPost, src.URL+"/api/v1/documents/"+doc+"/"+id+"/post", map[string]any{"period": period}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, resp.StatusCode, body)
		}
	}
	rcp1 := create("Receipt", map[string]any{"supplier": supplier}, []map[string]any{
		{"item": item["id"], "quantity": "10", "price": "5000.00"},
		{"item": item2["id"], "quantity": "1.5", "price": "3333.33"},
	})
	post("Receipt", rcp1, "2026-09-01T09:00:00Z")
	rcp2 := create("Receipt", map[string]any{"supplier": supplier}, []map[string]any{{"item": item["id"], "quantity": "3", "price": "5100.00"}})
	post("Receipt", rcp2, "2026-10-05T09:00:00Z") // boshqa oy — jamlanma qatorlari ko'p oyli
	sale := create("Sale", map[string]any{"customer": customer}, []map[string]any{{"item": item["id"], "quantity": "4", "price": "6000.00"}})
	post("Sale", sale, "2026-09-02T09:00:00Z")
	sale2 := create("Sale", map[string]any{"customer": customer}, []map[string]any{{"item": item["id"], "quantity": "1", "price": "6000.00"}})
	post("Sale", sale2, "2026-09-03T09:00:00Z")
	doJSON(t, http.MethodPost, src.URL+"/api/v1/documents/Sale/"+sale2+"/unpost", nil)                                                // bekor qilingan
	create("Receipt", map[string]any{"supplier": supplier}, []map[string]any{{"item": item["id"], "quantity": "1", "price": "1.00"}}) // qoralama
	doJSON(t, http.MethodPost, src.URL+"/api/v1/catalogs/Items/"+item2["id"].(string)+"/deletion-mark", map[string]any{"deleted": true})

	// Dasturda qo'shilgan hisob + u orqali hujjat.
	resp, acc := doJSON(t, http.MethodPost, src.URL+"/api/v1/charts/Main", map[string]any{"code": "9430", "title": "Yangi xarajat", "parent": "9400"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("hisob qo'shish: %d %v", resp.StatusCode, acc)
	}
	exp := create("Expense", map[string]any{"supplier": supplier, "account": acc["id"], "amount": "150.25", "note": "n"}, nil)
	post("Expense", exp, "2026-09-10T09:00:00Z")

	want := snapshot(t, src.URL)

	// --- Ko'chirish ---
	if _, err := pgdb.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("nishonni tozalab bo'lmadi: %v", err)
	}
	// Ilova fayl (B29) ham ko'chadi.
	if resp, _ := uploadFile(t, src.URL+"/api/v1/catalogs/Units/"+unit["id"].(string)+"/attachments", "a.txt", "text/plain", []byte("salom")); resp.StatusCode != http.StatusCreated {
		t.Fatalf("ilova fayl: %d", resp.StatusCode)
	}
	// Tizim sozlamalari (2026-12-01, O7): taqiqlash sanasi va foydalanuvchi sozlamasi ham ko'chadi.
	if err := sq.SetSetting(ctx, "lock_date", "2026-08-31"); err != nil {
		t.Fatal(err)
	}
	if err := sq.SetSetting(ctx, "user/boss/report/X", `{"hidden":["a"]}`); err != nil {
		t.Fatal(err)
	}
	pg := postgres.NewEngine(pgdb)
	var logs []string
	// O'tkazishdan chiqarish izi (B60) - ko'chirish yo'lini tekshirish uchun bitta yozuv.
	if err := sq.AppendUnpostLog(ctx, storage.UnpostEntry{Document: "Sale", DocID: sale2, Reason: "unpost", User: "t",
		Rows: map[string][]map[string]any{"register_stock": {{"quantity": "1.000"}}}}); err != nil {
		t.Fatal(err)
	}
	// "Asosida kiritiş" izi (2026-12-25).
	docLink := storage.DocLink{Child: storage.DocKey{Doc: "Sale", ID: sale}, Parent: storage.DocKey{Doc: "Receipt", ID: rcp1}}
	if err := sq.AddDocLink(ctx, docLink); err != nil {
		t.Fatal(err)
	}
	// Hodisa paytidagi qator doirasi (0.61): yöqolsa çeklangan rolga tafsilot yopilib qoladi.
	if err := sq.AppendEvent(ctx, storage.ObjectEvent{Kind: "document", Object: "Sale", ObjectID: sale, Action: "note", Scope: map[string]any{"region": "N"}}); err != nil {
		t.Fatal(err)
	}
	rep, err := transfer.SQLiteToPostgres(ctx, reg, sq, pg, transfer.Options{PageSize: 2, Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }})
	if err != nil {
		t.Fatalf("transfer: %v\n%s", err, strings.Join(logs, "\n"))
	}
	if ls, err := pg.DocLinks(ctx, []string{sale}); err != nil || len(ls) != 1 || ls[0] != docLink {
		t.Errorf("hujjatlar bog'lanişi köçmadi: %v %v", ls, err)
	}
	if v, ok, err := pg.Setting(ctx, "lock_date"); err != nil || !ok || v != "2026-08-31" || rep.Settings < 2 {
		t.Errorf("sozlamalar ko'chmadi: %q %v %v (Settings=%d)", v, ok, err, rep.Settings)
	}
	// O'tkazishdan chiqarish izi (B60) ham ko'chadi: manbada sale2 bekor qilingan.
	if srcLog, _ := sq.ListUnpostLog(ctx, storage.UnpostLogQuery{}); len(srcLog) == 0 {
		t.Errorf("manbada iz yo'q")
	} else if dstLog, err := pg.ListUnpostLog(ctx, storage.UnpostLogQuery{}); err != nil || len(dstLog) != len(srcLog) || dstLog[0].ID != srcLog[0].ID || len(dstLog[0].Rows) == 0 {
		t.Errorf("iz ko'chmadi: %d/%d %v", len(dstLog), len(srcLog), err)
	}
	// Obyekt tarixi ham ko'chadi (manbada hujjatlar yaratilgan va o'tkazilgan).
	if evs, err := pg.AllEvents(ctx); err != nil || len(evs) == 0 {
		t.Errorf("tarix ko'chmadi: %d %v", len(evs), err)
	}
	if evs, err := pg.ListEvents(ctx, "document", "Sale", sale, 0); err != nil || len(evs) == 0 || evs[0].Action != "note" || evs[0].Scope["region"] != "N" {
		t.Errorf("hodisa doirasi köçmadi: %v %v", evs, err)
	}
	// O'zgarishlar tarixi (to'liq versiyalar, demo Items/Sale history: true) o'zgarishsiz ko'chadi.
	if src, _ := sq.AllVersions(ctx); len(src) == 0 {
		t.Errorf("manbada versiya yo'q")
	} else if dst, err := pg.AllVersions(ctx); err != nil || len(dst) != len(src) || string(dst[0].Data) != string(src[0].Data) || dst[0].ID != src[0].ID {
		t.Errorf("versiyalar ko'chmadi: %d/%d %v", len(dst), len(src), err)
	}
	if list, err := pg.ListAttachments(ctx, "catalog_units", unit["id"].(string)); err != nil || len(list) != 1 || list[0].FileName != "a.txt" {
		t.Errorf("ilova fayl ko'chmadi: %v %v", list, err)
	} else if _, data, err := pg.GetAttachment(ctx, list[0].ID); err != nil || string(data) != "salom" {
		t.Errorf("ilova fayl mazmuni: %q %v", data, err)
	}
	if rep.Rows == 0 || len(rep.Tables) == 0 {
		t.Fatalf("hisobot bo'sh: %+v", rep)
	}

	// --- Nishondagi ALOHIDA server xuddi shuni beradi ---
	pgSrv := NewServer(reg, pg)
	pgSrv.Now = fixedNow
	dst := httptest.NewServer(pgSrv.Routes())
	t.Cleanup(dst.Close)
	got := snapshot(t, dst.URL)
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s mos emas:\n manba:  %s\n nishon: %s", k, w, got[k])
		}
	}

	// --- Ko'chirilgandan keyin ishlashda davom etadi ---
	// Raqam hisoblagichi: yangi kirim oldingi eng katta raqamdan keyingisini oladi.
	before := numbers(t, src.URL, "Receipt")
	resp, body := doJSON(t, http.MethodPost, dst.URL+"/api/v1/documents/Receipt", map[string]any{
		"header": map[string]any{"supplier": supplier}, "sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "1", "price": "10.00"}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("nishonda kirim yaratish: %d %v", resp.StatusCode, body)
	}
	after := numbers(t, dst.URL, "Receipt")
	if len(after) != len(before)+1 {
		t.Fatalf("raqamlar soni: %d -> %d", len(before), len(after))
	}
	wantNext := fmt.Sprintf("%s%06d", before[0][:len(before[0])-6], len(before)+1)
	if after[len(after)-1] != wantNext && !hasString(after, wantNext) {
		t.Errorf("yangi raqam %q kutilgandi, bor: %v", wantNext, after)
	}
	// Unpost ko'chirilgan hujjatda (qulf kaliti hisob ID'si bo'yicha) ishlaydi va provodkalar yo'qoladi.
	if resp, body := doJSON(t, http.MethodPost, dst.URL+"/api/v1/documents/Receipt/"+rcp2+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("nishonda unpost: %d %v", resp.StatusCode, body)
	}
	// Dasturda qo'shilgan hisob nishonda ham bor va tahrirlanadi.
	resp, chart := doJSON(t, http.MethodGet, dst.URL+"/api/v1/charts/Main/9430", nil)
	if resp.StatusCode != http.StatusOK || chart["predefined"] == true {
		t.Errorf("9430 hisob nishonda topilmadi: %d", resp.StatusCode)
	}

	// --- Bo'sh bo'lmagan nishonga ko'chirish rad etiladi, mavjud jadvallarga tegilmaydi ---
	_, err = transfer.SQLiteToPostgres(ctx, reg, sq, pg, transfer.Options{})
	if err == nil || !strings.Contains(err.Error(), "bo'sh emas") {
		t.Fatalf("bo'sh bo'lmagan nishon rad etilishi kerak edi, xato: %v", err)
	}
	if got2 := snapshot(t, dst.URL); got2["ledger"] == "" {
		t.Errorf("rad etilgan ko'chirish nishonga tegib yuborgan")
	}
}

// snapshot — muhim o'qish endpoint'larining barqaror (created_at/updated_at siz) JSON ko'rinishi.
func snapshot(t *testing.T, base string) map[string]string {
	t.Helper()
	get := func(path string) string {
		t.Helper()
		return rawJSON(t, http.MethodGet, base+path, nil)
	}
	post := func(path string, body any) string {
		t.Helper()
		return rawJSON(t, http.MethodPost, base+path, body)
	}
	out := map[string]string{}
	for _, c := range []string{"Units", "Items", "Counterparties"} {
		out["catalog_"+c] = get("/api/v1/catalogs/" + c + "?include_deleted=true")
	}
	for _, d := range []string{"Receipt", "Sale", "Expense"} {
		out["doc_"+d] = get("/api/v1/documents/" + d + "?include_deleted=true")
	}
	out["stock"] = get("/api/v1/registers/Stock")
	out["stock_balances"] = get("/api/v1/registers/Stock/balances")
	out["ledger"] = get("/api/v1/ledgers/Journal")
	out["chart"] = get("/api/v1/charts/Main")
	out["ledger_balances"] = post("/api/v1/ledgers/Journal/balances", map[string]any{
		"resources": []string{"amount"}, "accounts": []string{"acc_2910", "acc_6010", "acc_4010", "acc_9020", "9430"},
	})
	out["turnover"] = post("/api/v1/ledgers/Journal/turnover", map[string]any{"resources": []string{"amount"}})
	return out
}

// numbers — hujjatlar raqamlari (o'sish tartibida).
func numbers(t *testing.T, base, doc string) []string {
	t.Helper()
	resp, rows := doJSONArray(t, http.MethodGet, base+"/api/v1/documents/"+doc+"?include_deleted=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s ro'yxati: %d", doc, resp.StatusCode)
	}
	var out []string
	for _, r := range rows {
		if n, _ := r["number"].(string); n != "" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func hasString(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// stripVolatile — created_at/updated_at (PostgreSQL mikrosekundga yumaloqlaydi) kalitlarini olib tashlaydi;
// decimal matnlarning ortiqcha nollari (yig'indi shkalasi backend'ga qarab "0.00"/"0") olib tashlanadi —
// qiymat aniq solishtiriladi, faqat yozuv shakli emas.
func stripVolatile(v any) any {
	switch x := v.(type) {
	case map[string]any:
		delete(x, "created_at")
		delete(x, "updated_at")
		for k, e := range x {
			x[k] = stripVolatile(e)
		}
	case []any:
		for i, e := range x {
			x[i] = stripVolatile(e)
		}
	case string:
		if decimalTextRe.MatchString(x) {
			return trimDec(x)
		}
	}
	return v
}

var decimalTextRe = regexp.MustCompile(`^-?[0-9]+\.[0-9]+$`)

func canonicalJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("JSON: %v (%s)", err, raw)
	}
	b, _ := json.Marshal(stripVolatile(v)) // map kalitlari json.Marshal'da saralanadi
	return string(b)
}

// rawJSON — so'rov yuboradi, javob JSON'ini kanonik matnga aylantiradi (200 bo'lishi shart).
func rawJSON(t *testing.T, method, url string, body any) string {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: %d %s", method, url, resp.StatusCode, raw)
	}
	return canonicalJSON(t, raw)
}
