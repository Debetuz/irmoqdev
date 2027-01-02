package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hisobot davrining oxiri (&To, &PeriodEnd ...) - keyingi kunning boşi, u davrga kirmaydi. Virtual jadval ham şunday
// öqişi kerak: aks holda keyingi kun 00:00 dagi harakat ikki davrda ham çiqadi.
func periodEndSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	dir := copySchemaToTemp(t)
	for name, q := range map[string]string{
		"EndTurnover": "SELECT s.item AS item, s.quantity_receipt AS qty FROM Register.Stock.Turnover(&From, &To) AS s",
		"EndBalance":  "SELECT s.item AS item, s.quantity_balance AS qty FROM Register.Stock.Balance(&PeriodEnd) AS s",
		"EndBoth":     "SELECT s.item AS item, s.quantity_closing AS qty FROM Register.Stock.BalanceAndTurnover(&From, &To) AS s",
		// `> &Min` da &Min registrdagidan aniqroq son: reja turlari bilan qayta tuziladi (WithParamTypes)
		"EndWide":  "SELECT s.item AS item, s.quantity_receipt AS qty FROM Register.Stock.Turnover(&From, &To) AS s WHERE s.quantity_receipt > &Min",
		"AtMoment": "SELECT s.item AS item, s.quantity_balance AS qty FROM Register.Stock.Balance(&Moment) AS s",
	} {
		src := fmt.Sprintf("kind: report\nname: %s\ntitle: %s\nquery: |\n  %s\n", name, name, q)
		if err := os.WriteFile(filepath.Join(dir, "reports", name+".yaml"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ds := "kind: dataset\nname: EndData\nquery: |\n  SELECT s.item AS item, s.quantity_receipt AS qty FROM Register.Stock.Turnover(&From, &To) AS s\nmeasures:\n  total: SUM(qty)\n"
	if err := os.MkdirAll(filepath.Join(dir, "datasets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "datasets", "end_data.yaml"), []byte(ds), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_ReportPeriodEnd(t *testing.T) {
	runReportPeriodEnd(t, testServerSQLiteReg(t, periodEndSchema(t), fixedNow, nil))
}

func TestIntegration_ReportPeriodEnd(t *testing.T) {
	runReportPeriodEnd(t, testServerPostgresReg(t, periodEndSchema(t), fixedNow, nil))
}

func runReportPeriodEnd(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	_, it := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items",
		map[string]any{"title": "A tovar", "unit": unit["id"], "price": "100.00"})
	supplier := demoCounterparty(t, ts, "Alfa")
	for _, d := range []struct{ period, qty string }{
		{"2026-01-10T10:00:00Z", "5.000"},
		{"2026-01-31T23:59:59.999999Z", "2.000"}, // davrning oxirgi lahzasi - kiradi
		{"2026-02-01T00:00:00Z", "100.000"},      // keyingi oyning boşi - kirmaydi
	} {
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{
			"header":   map[string]any{"supplier": supplier},
			"sections": map[string]any{"rows": []map[string]any{{"item": it["id"], "quantity": d.qty, "price": "1.00"}}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("kirim: %d %v", resp.StatusCode, body)
		}
		resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+body["id"].(string)+"/post",
			map[string]any{"period": d.period})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("ötkaziş %s: %d %v", d.period, resp.StatusCode, body)
		}
	}
	const jan, feb = "2026-01-01T00:00:00Z", "2026-02-01T00:00:00Z"
	for _, c := range []struct{ name, qs, want string }{
		{"EndTurnover", "From=" + jan + "&To=" + feb, "7.000"},
		{"EndWide", "From=" + jan + "&To=" + feb + "&Min=0.0000001", "7.000"},
		{"EndBalance", "PeriodEnd=" + feb, "7.000"},
		{"EndBoth", "From=" + jan + "&To=" + feb, "7.000"},
		{"AtMoment", "Moment=" + feb, "107.000"}, // davr oxiri emas: şu lahzadagi harakat ham kiradi
		{"EndTurnover", "From=" + feb + "&To=" + feb, ""},
	} {
		resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+c.name+"?"+c.qs, nil)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s?%s: %d %v", c.name, c.qs, resp.StatusCode, body)
			continue
		}
		got := ""
		if rows := reportRows(t, body); len(rows) > 0 {
			got = fmt.Sprint(rows[0]["cells"].(map[string]any)["qty"])
		}
		if got != c.want {
			t.Errorf("%s?%s: %q kutilgandi, olingani %q", c.name, c.qs, c.want, got)
		}
	}
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/bi/datasets/EndData/query", map[string]any{
		"measures": []string{"total"}, "period": map[string]any{"start": jan, "end": feb},
	})
	if got := fmt.Sprint(body["rows"]); resp.StatusCode != http.StatusOK || got != "[map[cells:map[total:7.000]]]" {
		t.Errorf("dataset: 7.000 kutilgandi, olingani %d %v", resp.StatusCode, body)
	}
}
