package document

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// movesOrder - tranzaksiya harakat jadvallariga qaysi tartibda tegishini yozib boradi.
type movesOrder struct {
	*sqlite.Engine
	seen []string
}

func (e *movesOrder) BeginTx(ctx context.Context) (storage.Tx, error) {
	tx, err := e.Engine.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	return &movesOrderTx{tx, tx.(storage.TxReader), e}, nil
}

type movesOrderTx struct {
	storage.Tx
	storage.TxReader
	e *movesOrder
}

func (t *movesOrderTx) touch(table string) {
	if kind, _, _ := strings.Cut(table, "_"); strings.Contains("register ledger info calc", kind) {
		t.e.seen = append(t.e.seen, table)
	}
}

func (t *movesOrderTx) BulkInsert(ctx context.Context, table string, recs []storage.Record) error {
	t.touch(table)
	return t.Tx.BulkInsert(ctx, table, recs)
}

func (t *movesOrderTx) DeleteWhere(ctx context.Context, table string, where []storage.Condition) (int64, error) {
	t.touch(table)
	return t.Tx.DeleteWhere(ctx, table, where)
}

// Sxema yangilaniş harakat jadvallarini ötkaziş yozadigan tartibda qulflaydi (storage/postgres, postingOrder): registrlar,
// jurnallar, maʼlumot va hisob-kitob registrlari. Ötkaziş ham, bekor qiliş ham şu tartibda: aks holda ular bir-birini kutib
// qoladi. "ZB" va "aa" - nom böyiça bir tartib, jadval böyiça boşqa: jurnallarda jadval nomi, qolganlarida sxemadagi nom.
func TestMovesOrder(t *testing.T) {
	ctx := context.Background()
	const key, sum = "dimensions:\n  - {name: k, type: string, length: 10}\n", "  - {name: amount, type: decimal, precision: 18, scale: 2}\n"
	files := fstest.MapFS{
		"chart.yaml": {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A}\n  - {name: capital, code: \"8500\", title: B}\n")},
		"types.yaml": {Data: []byte("kind: chart_of_calculations\nname: Types\ntypes:\n  - name: Salary\n")},
	}
	lists, script := "", ""
	for _, k := range []struct{ kind, prefix, rest, list, add string }{
		{"calculation_register", "C", "chart: Types\nresources:\n" + sum, "post_calc_registers", `calculations.%s.add({calculation_type: "Salary", period_start: "2026-10-01", period_end: "2026-10-31", amount: decimal("5")})`},
		{"information_register", "I", "periodic: false\nrecorder: true\n" + key + "fields:\n" + sum, "post_info_registers", `records.%s.add({k: "a", amount: decimal("5")})`},
		{"accounting_register", "L", "chart: Main\nresources:\n" + sum, "post_ledgers", `entries.%s.add({debit: "cash", credit: "capital", amount: decimal("5")})`},
		{"register", "R", "type: turnover\n" + key + "lock_order: [k]\nresources:\n" + sum, "post_registers", `movements.%s.add({movement_kind: "receipt", k: "a", amount: decimal("5")})`},
	} {
		a, b := k.prefix+"a", k.prefix+"B" // röyxatda nom tartibiga teskari
		for _, name := range []string{a, b} {
			files[name+".yaml"] = &fstest.MapFile{Data: []byte("kind: " + k.kind + "\nname: " + name + "\n" + k.rest)}
			script += "  " + fmt.Sprintf(k.add, name) + "\n"
		}
		lists += k.list + ": [" + a + ", " + b + "]\n"
	}
	files["doc.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: Entry\nheader:\n  - {name: note, type: string, length: 10}\n" + lists + "script_inline: |\n" + script)}
	reg, err := metadata.LoadFS(files, ".")
	if err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if _, err := sqlite.MigrateSchema(ctx, eng, reg, false); err != nil {
		t.Fatal(err)
	}
	e, doc := &movesOrder{Engine: eng}, reg.Documents["Entry"]
	id, err := Create(ctx, e, doc, map[string]any{"note": "x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = "[register_rb register_ra ledger_la ledger_lb info_ib info_ia calc_cb calc_ca]"
	if _, err := posting.PostDocument(ctx, reg, e, posting.Input{Document: doc, DocumentID: id, Period: time.Now().UTC(), Header: map[string]any{"note": "x"}}); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(e.seen); got != want {
		t.Errorf("ötkaziş: %s, kutilgan %s", got, want)
	}
	e.seen = nil
	if err := Unpost(ctx, e, doc, id); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(e.seen); got != want {
		t.Errorf("bekor qiliş: %s, kutilgan %s", got, want)
	}
}
