package api

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Davr yopilishi (B57): `closes_period: true` hujjati va `ledger_balances.<L>.list` - demo sxema nusxasida.
const monthCloseYAML = `kind: document
name: MonthClose
header:
  - name: note
    type: string
    length: 100
    optional: true
closes_period: true
post_ledgers: [Journal]
script_inline: |
  zero := decimal("0")
  for acc in ["acc_9020", "acc_9410"] {
      for b in ledger_balances.Journal.list({account: acc, as_of: period}) {
          if b.amount.cmp(zero) > 0 {
              entries.Journal.add({debit: "acc_9910", credit: acc, subconto_ct: b.subconto, amount: b.amount})
          } else if b.amount.cmp(zero) < 0 {
              entries.Journal.add({debit: acc, subconto_dt: b.subconto, credit: "acc_9910", amount: b.amount.neg()})
          }
      }
  }
`

func periodCloseSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	src := filepath.Join("..", "cmd", "irmoqdemo", "schema")
	dst := testutil.TempDir(t)
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() && rel == "chart_of_accounts_mappings" { // to'liq qamrov talab qiladi - yangi hisob uchun kerak emas
			return filepath.SkipDir
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if rel == filepath.Join("charts", "main.yaml") {
			b = append(b, []byte("\n  - name: acc_9910\n    code: \"9910\"\n    title: \"Yakuniy moliyaviy natija\"\n")...)
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "documents", "month_close.yaml"), []byte(monthCloseYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := metadata.LoadDir(dst)
	if err != nil {
		t.Fatalf("sxema: %+v", err)
	}
	return reg
}

func TestSQLite_PeriodClose(t *testing.T) {
	runPeriodClose(t, testServerSQLiteReg(t, sequenced(periodCloseSchema(t), "Stock"), fixedNow, nil))
}

func TestIntegration_PeriodClose(t *testing.T) {
	runPeriodClose(t, testServerPostgresReg(t, sequenced(periodCloseSchema(t), "Stock"), fixedNow, nil))
}

func runPeriodClose(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "5000.00"})
	cp := demoCounterparty(t, ts, "Kontragent")
	create := func(doc string, header map[string]any, rows ...map[string]any) string {
		t.Helper()
		body := map[string]any{"header": header}
		if rows != nil {
			body["sections"] = map[string]any{"rows": rows}
		}
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	post := func(doc, id, period string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/post", map[string]any{"period": period})
		return resp.StatusCode, b
	}
	unpost := func(doc, id string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/unpost", nil)
		return resp.StatusCode, b
	}
	lockDate := func() string {
		t.Helper()
		_, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/settings/lock-date", nil)
		return b["date"].(string)
	}
	net := func(acc string) string {
		t.Helper()
		_, b := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Journal/balances", map[string]any{"resources": []string{"amount"}, "accounts": []string{acc}})
		for _, r := range b {
			if r["found"] == true {
				return r["net"].(map[string]any)["amount"].(string)
			}
		}
		return "0"
	}
	row := func(qty, price string) map[string]any {
		return map[string]any{"item": item["id"], "quantity": qty, "price": price}
	}
	sale := func(period string) string {
		t.Helper()
		id := create("Sale", map[string]any{"customer": cp}, row("1", "6000.00"))
		if code, b := post("Sale", id, period); code != http.StatusOK {
			t.Fatalf("sotuv %s: %d %v", period, code, b)
		}
		return id
	}

	rec := create("Receipt", map[string]any{"supplier": cp}, row("10", "5000.00"))
	if code, b := post("Receipt", rec, "2026-08-05T10:00:00Z"); code != http.StatusOK {
		t.Fatalf("kirim: %d %v", code, b)
	}
	sale("2026-08-20T10:00:00Z")

	// 1) Avgustni yopish: Dt 9020 Kt 9910 6000, taqiqlash sanasi 31.08.
	closeAug := create("MonthClose", map[string]any{})
	code, b := post("MonthClose", closeAug, "2026-08-31T23:59:59Z")
	if code != http.StatusOK || len(b["entries"].([]any)) != 1 {
		t.Fatalf("yopish: %d %v", code, b)
	}
	if d := lockDate(); d != "2026-08-31" {
		t.Fatalf("taqiqlash sanasi: %q", d)
	}
	if n := net("acc_9020"); !isZeroDec(n) {
		t.Fatalf("9020 yopilmadi: %s", n)
	}
	if n := net("acc_9910"); !strings.HasPrefix(n, "-6000") {
		t.Fatalf("9910: %s", n)
	}
	// Yopilgan davrga o'tkazib bo'lmaydi.
	late := create("Sale", map[string]any{"customer": cp}, row("1", "6000.00"))
	if code, b := post("Sale", late, "2026-08-25T10:00:00Z"); code != http.StatusConflict || b["code"] != "period_locked" {
		t.Fatalf("yopilgan davr: %d %v", code, b)
	}

	// 2) Bekor qilish - davr qayta ochiladi (taqiqlash sanasi avvalgisiga qaytadi), provodka o'chadi.
	if code, b := unpost("MonthClose", closeAug); code != http.StatusNoContent {
		t.Fatalf("bekor qilish: %d %v", code, b)
	}
	if d := lockDate(); d != "" {
		t.Fatalf("taqiqlash sanasi qaytmadi: %q", d)
	}
	if n := net("acc_9020"); !strings.HasPrefix(n, "-6000") {
		t.Fatalf("bekor qilingach 9020: %s", n)
	}
	if code, b := post("Sale", late, "2026-08-25T10:00:00Z"); code != http.StatusOK {
		t.Fatalf("qayta ochilgan davr: %d %v", code, b)
	}

	// 3) Orqa sana bilan o'tkazish ketma-ketlikni buzadi - yopish rad etiladi; tiklangach o'tadi.
	sale("2026-08-10T10:00:00Z")
	if code, b := post("MonthClose", closeAug, "2026-08-31T23:59:59Z"); code != http.StatusConflict || b["code"] != "sequence_broken" {
		t.Fatalf("buzilgan ketma-ketlik: %d %v", code, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{}); resp.StatusCode != http.StatusOK {
		t.Fatalf("tiklash: %d %v", resp.StatusCode, b)
	}
	if code, b := post("MonthClose", closeAug, "2026-08-31T23:59:59Z"); code != http.StatusOK {
		t.Fatalf("tiklangach yopish: %d %v", code, b)
	}
	if n := net("acc_9910"); !strings.HasPrefix(n, "-18000") {
		t.Fatalf("9910 uch sotuvdan keyin: %s", n)
	}

	// 4) Sentabr ham yopiladi; avgustni endi bekor qilib bo'lmaydi, sentabrni bekor qilish avgust sanasini qaytaradi.
	closeSep := create("MonthClose", map[string]any{})
	if code, b := post("MonthClose", closeSep, "2026-09-30T23:59:59Z"); code != http.StatusOK || b["entries"] != nil && len(b["entries"].([]any)) != 0 {
		t.Fatalf("sentabr (yopiladigan qoldiq yo'q): %d %v", code, b)
	}
	if code, b := unpost("MonthClose", closeAug); code != http.StatusConflict || b["code"] != "period_locked" {
		t.Fatalf("avvalgi oyni bekor qilish rad etilishi kerak: %d %v", code, b)
	}
	if code, b := unpost("MonthClose", closeSep); code != http.StatusNoContent {
		t.Fatalf("sentabrni bekor qilish: %d %v", code, b)
	}
	if d := lockDate(); d != "2026-08-31" {
		t.Fatalf("avgust sanasi qaytmadi: %q", d)
	}
	// Oddiy hujjat (faqat provodka emas, lekin yopilgan davrda) - bekor qilib bo'lmaydi.
	if code, b := unpost("Sale", late); code != http.StatusConflict {
		t.Fatalf("yopilgan davrdagi sotuvni bekor qilish: %d %v", code, b)
	}
}

func isZeroDec(s string) bool { return strings.Trim(strings.TrimPrefix(s, "-"), "0.") == "" }
