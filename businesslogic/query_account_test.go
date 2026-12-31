package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

const qaChart = `kind: chart_of_accounts
name: Mgmt
accounts:
  - {name: acc_5000, code: "5000", title: "Pul", is_group: true}
  - {name: acc_5010, code: "5010", title: "Kassa", parent: acc_5000}
  - {name: acc_9400, code: "9400", title: "Xarajatlar", is_group: true}
  - {name: acc_9420, code: "9420", title: "Ma'muriy", parent: acc_9400}
  - {name: acc_9431, code: "9431", title: "Boshqa", parent: acc_9400}
`

const qaCatalog = `kind: catalog
name: ExpenseItems
hierarchical: true
attributes:
  - name: title
    type: string
    length: 50
  - name: account
    type: ref
    ref: ChartOfAccounts.Mgmt
    optional: true
    choice_filter:
      - in_hierarchy: acc_9400
`

// Hisoblar: 5010, 9420, 9431, dasturda qo'shilgan 9435 (nomsiz, 9400 ostida).
// Elementlar: grp (guruh, hisob 9420) -> fuel (hisob yo'q); rent (o'z hisobi 9435); bad (hisob 5010); bare (hisob yo'q, ota yo'q).
func qaRunner(t *testing.T) QueryRunner {
	elems := map[string]QueryRow{
		"grp":  {"v": "id9420", "p": nil},
		"fuel": {"v": nil, "p": "grp"},
		"rent": {"v": "id9435", "p": nil},
		"bad":  {"v": "id5010", "p": nil},
		"bare": {"v": nil, "p": nil},
	}
	return func(src string, args map[string]interface{}) ([]QueryRow, error) {
		if strings.Contains(src, "FROM Chart.Mgmt") {
			return []QueryRow{
				{"id": "id5000", "p": nil, "n": "acc_5000", "c": "5000"},
				{"id": "id5010", "p": "id5000", "n": "acc_5010", "c": "5010"},
				{"id": "id9400", "p": nil, "n": "acc_9400", "c": "9400"},
				{"id": "id9420", "p": "id9400", "n": "acc_9420", "c": "9420"},
				{"id": "id9431", "p": "id9400", "n": "acc_9431", "c": "9431"},
				{"id": "id9435", "p": "id9400", "n": nil, "c": "9435"},
			}, nil
		}
		if !strings.Contains(src, "t.account AS v, t.parent AS p") {
			t.Errorf("kutilmagan so'rov: %s", src)
		}
		if r, ok := elems[args["id"].(string)]; ok {
			return []QueryRow{r}, nil
		}
		return nil, nil
	}
}

func runAccount(t *testing.T, expr string) (string, error) {
	t.Helper()
	return runAccountIn(t, qaCatalog, expr)
}

func runAccountIn(t *testing.T, catalog, expr string) (string, error) {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"charts/mgmt.yaml":            &fstest.MapFile{Data: []byte(qaChart)},
		"catalogs/expense_items.yaml": &fstest.MapFile{Data: []byte(catalog)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	s := newScript(reg, "out := "+expr+"\nout = is_undefined(out) ? \"-\" : out")
	_ = s.Add("query", newQueryGlobal(qaRunner(t), nil, reg))
	c, err := s.Run()
	if err != nil {
		return "", err
	}
	return c.Get("out").String(), nil
}

func TestQueryAccount(t *testing.T) {
	cases := map[string]string{
		`query.account("Catalog.ExpenseItems", "rent", "account", "acc_9431")`:    "id9435", // o'z hisobi (dasturda qo'shilgan)
		`query.account("Catalog.ExpenseItems", "fuel", "account", "acc_9431")`:    "id9420", // guruhdan
		`query.account("Catalog.ExpenseItems", "bare", "account", "acc_9431")`:    "id9431", // standart (nom)
		`query.account("Catalog.ExpenseItems", "bare", "account", "9431")`:        "id9431", // standart (kod)
		`query.account("Catalog.ExpenseItems", undefined, "account", "acc_9431")`: "id9431", // bo'sh havola
		`query.account("Catalog.ExpenseItems", "bare", "account", undefined)`:     "-",
	}
	for expr, want := range cases {
		got, err := runAccount(t, expr)
		if err != nil || strings.Trim(got, `"`) != want {
			t.Errorf("%s = %q, %v; kutilgan %q", expr, got, err, want)
		}
	}
}

// 0.66: except - guruhdan çiqarib taşlangan hisob elementda turgan bölsa ham rad etiladi, qolganlari ötadi.
func TestQueryAccount_Except(t *testing.T) {
	cat := strings.Replace(qaCatalog, "in_hierarchy: acc_9400", "{in_hierarchy: acc_9400, except: acc_9420}", 1)
	if _, err := runAccountIn(t, cat, `query.account("Catalog.ExpenseItems", "fuel", "account", "acc_9431")`); err == nil || !strings.Contains(err.Error(), "except: acc_9420") {
		t.Errorf("9420 rad etilişi kerak edi: %v", err)
	}
	if got, err := runAccountIn(t, cat, `query.account("Catalog.ExpenseItems", "rent", "account", "acc_9431")`); err != nil || strings.Trim(got, `"`) != "id9435" {
		t.Errorf("9435 ötişi kerak edi: %q, %v", got, err)
	}
}

func TestQueryAccount_Errors(t *testing.T) {
	cases := map[string]string{
		`query.account("Catalog.ExpenseItems", "bad", "account", "acc_9431")`:  "ruxsat etilgan guruhga kirmaydi",
		`query.account("Catalog.ExpenseItems", "bare", "account", "acc_5010")`: "ruxsat etilgan guruhga kirmaydi",
		`query.account("Catalog.ExpenseItems", "bare", "account", "acc_0000")`: "topilmadi",
		`query.account("Catalog.ExpenseItems", "bare", "title", "acc_9431")`:   "havola emas",
		`query.account("Catalog.Nope", "bare", "account", "acc_9431")`:         "topilmadi",
		`query.account("Document.X", "bare", "account", "acc_9431")`:           "ma'lumotnoma bo'lishi kerak",
		`query.account("Catalog.ExpenseItems", "bare", "account")`:             "4 ta argument",
	}
	for expr, want := range cases {
		_, err := runAccount(t, expr)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q kutilgandi, %v", expr, want, err)
		}
	}
}
