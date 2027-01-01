package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Balansdan taşqari hisoblar (2026-12-31): ijaraga olingan uskuna 001 hisobda yolğiz tomon bilan turadi, balans hisobi
// esa avvalgidek ikkala tomonni talab qiladi. Jamlanma yoqilgan va öçiq holatda natija bir xil.

func offBalanceSchema(t *testing.T, totals bool) *metadata.SchemaRegistry {
	t.Helper()
	ledger := "kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"
	if totals {
		ledger += "totals: {enabled: true}\n"
	}
	fs := fstest.MapFS{}
	for k, v := range map[string]string{
		"catalogs/partners.yaml":       "kind: catalog\nname: Partners\nattributes:\n  - {name: title, type: string, length: 100}\n",
		"subconto_types/partners.yaml": "kind: subconto_type\nname: Partners\nallowed_refs: [Catalog.Partners]\n",
		"charts/main.yaml": "kind: chart_of_accounts\nname: Main\naccounts:\n" +
			"  - {name: acc_50, code: \"5010\", title: Kassa}\n  - {name: acc_85, code: \"8500\", title: Kapital}\n" +
			"  - {name: off, code: \"001\", title: Ijaradagi mulk, is_group: true, off_balance: true}\n" +
			"  - {name: off_eq, code: \"001.1\", title: Uskuna, parent: off, required_subconto: [Partners]}\n" +
			"  - {name: off_res, code: \"002\", title: Saqlaşdagi tovar, off_balance: true}\n",
		"accounting_registers/journal.yaml": ledger,
		"documents/entry.yaml": "kind: document\nname: Entry\nheader:\n" +
			"  - {name: debit, type: ref, ref: ChartOfAccounts.Main, optional: true}\n  - {name: credit, type: ref, ref: ChartOfAccounts.Main, optional: true}\n" +
			"  - {name: partner, type: ref, ref: Catalog.Partners, optional: true}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n" +
			"post_ledgers: [Journal]\nscript_inline: |\n" +
			"  e := {debit: header.debit, credit: header.credit, amount: decimal(header.amount)}\n" +
			"  if header.partner { if header.debit { e.subconto_dt = {Partners: header.partner} } else { e.subconto_ct = {Partners: header.partner} } }\n" +
			"  entries.Journal.add(e)\n",
	} {
		fs[k] = &fstest.MapFile{Data: []byte(v)}
	}
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestSQLite_OffBalance(t *testing.T) {
	for _, totals := range []bool{false, true} {
		t.Run(fmt.Sprintf("totals=%v", totals), func(t *testing.T) {
			runOffBalance(t, testServerSQLiteReg(t, offBalanceSchema(t, totals), fixedNow, nil))
		})
	}
}

// Sxemadan oxirgi belgi olib taşlangan, bazadagisi esa hali turibdi (server bazadagi belgi bilan oçilgan): ildizga yana bittasini
// qöşib bölmaydi - keyingi "▶" uni balans hisobiga aylantirib qöyardi. Bori ostiga - mumkin.
func TestOffBalance_UndeclaredRoot(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		add := func(want int, body map[string]any) map[string]any {
			t.Helper()
			resp, a := doJSON(t, http.MethodPost, m.url+"charts/Main", body)
			if resp.StatusCode != want {
				t.Fatalf("%v: %d %v", body["code"], resp.StatusCode, a)
			}
			return a
		}
		add(201, map[string]any{"code": "009", "title": "Guruh", "is_group": true, "off_balance": true})
		m.write("charts/main.yaml", marksChart("", "", ""))
		reg, err := metadata.LoadDir(m.dir)
		if err != nil {
			t.Fatal(err)
		}
		list, err := m.srv.Store.(interface {
			KeepChartMarks(context.Context, *metadata.SchemaRegistry) ([]string, error)
		}).KeepChartMarks(context.Background(), reg)
		if err != nil || len(list) != 1 {
			t.Fatalf("farq: %v %v", list, err)
		}
		m.srv.regv.Store(reg)
		m.srv.SetChartProblems(list)
		meta := func() map[string]any {
			_, b := doJSON(t, http.MethodGet, m.url+"metadata", nil)
			return b["charts"].([]any)[0].(map[string]any)
		}
		if c := meta(); c["off_balance"] != true || c["off_balance_root"] != false {
			t.Errorf("metadata: %v", c)
		}
		if a := add(400, map[string]any{"code": "010", "title": "Ildiz", "off_balance": true}); !strings.Contains(fmt.Sprint(a["error"]), "off_balance: true") {
			t.Errorf("sabab: %v", a)
		}
		if a := add(201, map[string]any{"code": "009.1", "title": "Ostida", "parent": "009"}); a["off_balance"] != true {
			t.Errorf("guruhdagi hisob: %v", a)
		}
		m.write("charts/main.yaml", marksChart("", "", ", off_balance: true"))
		m.reload(false, 200)
		if c := meta(); c["off_balance_root"] != true {
			t.Errorf("belgi qaytgaç: %v", c)
		}
		add(201, map[string]any{"code": "010", "title": "Ildiz", "off_balance": true})
	})
}

func TestIntegration_OffBalance(t *testing.T) {
	for _, totals := range []bool{false, true} {
		t.Run(fmt.Sprintf("totals=%v", totals), func(t *testing.T) {
			db, reg := testDB(t), offBalanceSchema(t, totals)
			freshSchema(t, db, reg)
			eng := postgres.NewEngine(db)
			eng.ConfigureTotals(reg)
			srv := NewServer(reg, eng)
			srv.Now = fixedNow
			ts := httptest.NewServer(srv.Routes())
			t.Cleanup(ts.Close)
			runOffBalance(t, ts)
		})
	}
}

func runOffBalance(t *testing.T, ts *httptest.Server) {
	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		resp, got := doJSON(t, method, ts.URL+"/api/v1/"+path, body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %v", method, path, resp.StatusCode, got)
		}
		return got
	}
	ids := map[string]string{}
	_, accounts := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	for _, a := range accounts {
		ids[a["code"].(string)] = a["id"].(string)
		if off := strings.HasPrefix(a["code"].(string), "00"); a["off_balance"] != off {
			t.Errorf("%v: off_balance = %v", a["code"], a["off_balance"])
		}
	}
	partner := call("POST", "catalogs/Partners", map[string]any{"title": "Ijaraçi"}, 201)["id"].(string)
	entry := func(debit, credit, amount, period string, want int) (string, map[string]any) {
		t.Helper()
		hdr := map[string]any{"amount": amount}
		for k, code := range map[string]string{"debit": debit, "credit": credit} {
			if code != "" {
				hdr[k] = ids[code]
			}
			if strings.HasPrefix(code, "001") {
				hdr["partner"] = partner
			}
		}
		id := call("POST", "documents/Entry", map[string]any{"header": hdr}, 201)["id"].(string)
		return id, call("POST", "documents/Entry/"+id+"/post", map[string]any{"period": period}, want)
	}

	entry("001.1", "", "960.00", "2026-07-05T09:00:00Z", 200)
	out, _ := entry("", "001.1", "240.00", "2026-08-10T09:00:00Z", 200)
	entry("5010", "8500", "100.00", "2026-07-06T09:00:00Z", 200)

	// ---- Notöğri tomonlar: sabab va hisob kodlari tuzilgan holda ----
	for _, c := range []struct{ debit, credit, want string }{
		{"5010", "", "one_side 5010 <nil>"},
		{"", "8500", "one_side 8500 <nil>"},
		{"", "", "no_account <nil> <nil>"},
		{"5010", "002", "mixed 5010 002"},
		{"002", "8500", "mixed 8500 002"},
	} {
		_, b := entry(c.debit, c.credit, "1.00", "2026-08-11T09:00:00Z", 422)
		info, _ := b["info"].(map[string]any)
		e, _ := info["entry"].(map[string]any)
		if got := fmt.Sprint(e["reason"], " ", e["account"], " ", e["other"]); b["code"] != "entry_sides" || got != c.want {
			t.Errorf("Dt %q Kt %q: %v %s, kutilgan %s", c.debit, c.credit, b["code"], got, c.want)
		}
	}

	balances := func(asOf string) string {
		t.Helper()
		body := map[string]any{"resources": []string{"amount"}, "accounts": []string{"001", "001.1", "002", "5010", "8500"}, "rollup": true}
		if asOf != "" {
			body["as_of"] = asOf
		}
		resp, rows := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Journal/balances", body)
		if resp.StatusCode != 200 {
			t.Fatalf("balances: %d %v", resp.StatusCode, rows)
		}
		var s []string
		for _, r := range rows {
			if r["found"] == true {
				n := func(k string) string { return trimDec(r[k].(map[string]any)["amount"].(string)) }
				s = append(s, fmt.Sprintf("%v %s/%s/%s", r["account"], n("debit"), n("credit"), n("net")))
			}
		}
		return strings.Join(s, "; ")
	}
	turnover := func(body map[string]any) string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Journal/turnover", body)
		if resp.StatusCode != 200 {
			t.Fatalf("turnover: %d %v", resp.StatusCode, rows)
		}
		var s []string
		for code, id := range ids {
			for _, r := range rows {
				if strings.EqualFold(r["account"].(string), id) {
					n := func(k string) string { return trimDec(r[k].(map[string]any)["amount"].(string)) }
					s = append(s, fmt.Sprintf("%s %s/%s/%s/%s", code, n("opening"), n("debit"), n("credit"), n("closing")))
				}
			}
		}
		if len(s) != len(rows) {
			t.Errorf("hisobsiz qator bor: %v", rows)
		}
		sort.Strings(s)
		return strings.Join(s, "; ")
	}
	query := func(text string) string {
		t.Helper()
		b := call("POST", "query", map[string]any{"query": text}, 200)
		var s []string
		for _, r := range b["rows"].([]any) {
			var cells []string
			for _, v := range r.([]any) {
				if d, ok := v.(string); ok {
					v = trimDec(d)
				}
				cells = append(cells, fmt.Sprint(v))
			}
			s = append(s, strings.Join(cells, " "))
		}
		return strings.Join(s, "; ")
	}
	is := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s:\n  bor      %s\n  kutilgan %s", what, got, want)
		}
	}
	is("qoldiq", balances(""), "001 960/240/720; 001.1 960/240/720; 5010 100/0/100; 8500 0/100/-100")
	is("sanaga qoldiq", balances("2026-08-01T00:00:00Z"), "001 960/0/960; 001.1 960/0/960; 5010 100/0/100; 8500 0/100/-100")
	is("aylanma", turnover(map[string]any{"from": "2026-08-01T00:00:00Z"}), "001.1 960/0/240/720; 5010 100/0/0/100; 8500 -100/0/0/-100")
	is("subkonto böyiça", turnover(map[string]any{"by": []string{"Partners"}}), "001.1 0/960/240/720; 5010 0/100/0/100; 8500 0/0/100/-100")
	is("Balance", query("SELECT b.account.code, b.amount_debit, b.amount_credit, b.amount_balance FROM Ledger.Journal.Balance(NULL) AS b ORDER BY b.account.code"),
		"001.1 960 240 720; 5010 100 0 100; 8500 0 100 -100")
	is("BalanceAndTurnover", query("SELECT b.account.code, b.amount_debit, b.amount_closing FROM Ledger.Journal.BalanceAndTurnover(NULL, NULL) AS b ORDER BY b.account.code"),
		"001.1 960 720; 5010 100 100; 8500 0 -100")
	is("Turnover", query("SELECT b.account.code, b.amount_turnover FROM Ledger.Journal.Turnover(NULL, NULL) AS b WHERE b.account.off_balance = FALSE ORDER BY b.account.code"),
		"5010 100; 8500 -100")
	is("TurnoverDrCr", query("SELECT b.debit_account.code AS dt, b.credit_account.code AS ct, b.amount_turnover FROM Ledger.Journal.TurnoverDrCr(NULL, NULL) AS b ORDER BY b.amount_turnover"),
		"5010 8500 100; <nil> 001.1 240; 001.1 <nil> 960")

	// ---- Bekor qiliş jamlanmani ham qaytaradi ----
	call("POST", "documents/Entry/"+out+"/unpost", map[string]any{}, 204)
	is("bekor qilingaç", balances(""), "001 960/0/960; 001.1 960/0/960; 5010 100/0/100; 8500 0/100/-100")

	// ---- Dasturda qöşilgan hisob: guruhda - guruhniki, ildizda - tanlangani ----
	add := func(body map[string]any, want int) map[string]any {
		t.Helper()
		body["title"] = "Yangi"
		return call("POST", "charts/Main", body, want)
	}
	if a := add(map[string]any{"code": "001.2", "parent": "001"}, 201); a["off_balance"] != true {
		t.Errorf("guruhdagi yangi hisob: %v", a)
	} else {
		ids["001.2"] = a["id"].(string)
	}
	if a := add(map[string]any{"code": "009", "off_balance": true}, 201); a["off_balance"] != true {
		t.Errorf("ildizdagi yangi hisob: %v", a)
	} else {
		ids["009"] = a["id"].(string)
	}
	if a := add(map[string]any{"code": "5020"}, 201); a["off_balance"] != false {
		t.Errorf("oddiy yangi hisob: %v", a)
	}
	add(map[string]any{"code": "001.3", "parent": "001", "off_balance": false}, 400)
	entry("009", "002", "7.00", "2026-08-13T09:00:00Z", 200)
	entry("009", "", "3.00", "2026-08-13T09:00:00Z", 200)
	is("qöşilgan hisob", query("SELECT b.account.code, b.amount_balance FROM Ledger.Journal.Balance(NULL) AS b WHERE b.account.off_balance = TRUE ORDER BY b.account.code"),
		"001.1 960; 002 -7; 009 10")
}
