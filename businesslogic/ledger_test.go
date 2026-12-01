package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// testLedgerRegistry — ledger.go/adapter.go'dagi `entries.<Ledger>.add(...)`
// validatsiyasining barcha muhim holatlarini (guruh/leaf, faol/nofaol,
// subconto talab qilinadi/qilinmaydi) qamrab oladigan minimal sxema.
// metadata/testdata/accounting'dagi haqiqiy testdata bilan bir xil YAML
// shakliga mos (qarang: metadata/accounting_test.go).
func testLedgerRegistry(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	fsys := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 150\n",
		)},
		"catalogs/counterparties.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Counterparties\nattributes:\n  - name: title\n    type: string\n    length: 200\n",
		)},
		"subconto_types/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: subconto_type\nname: Items\nallowed_refs: [Catalog.Items]\n",
		)},
		"subconto_types/counterparties.yaml": &fstest.MapFile{Data: []byte(
			"kind: subconto_type\nname: Counterparties\nallowed_refs: [Catalog.Counterparties]\n",
		)},
		"charts/main.yaml": &fstest.MapFile{Data: []byte(
			"kind: chart_of_accounts\n" +
				"name: Main\n" +
				"accounts:\n" +
				"  - name: acc_10\n" +
				"    code: \"10\"\n" +
				"    title: \"Materiallar\"\n" +
				"    is_group: true\n" +
				"  - name: acc_10_01\n" +
				"    code: \"10.01\"\n" +
				"    title: \"Xom ashyo\"\n" +
				"    parent: acc_10\n" +
				"    required_subconto: [Items]\n" +
				"  - name: acc_51\n" +
				"    code: \"51\"\n" +
				"    title: \"Kassa\"\n" +
				"  - name: acc_60\n" +
				"    code: \"60\"\n" +
				"    title: \"Ta'minotchilar\"\n" +
				"    required_subconto: [Counterparties]\n" +
				"  - name: acc_99\n" +
				"    code: \"99\"\n" +
				"    title: \"Nofaol hisob\"\n" +
				"    is_active: false\n",
		)},
		"accounting_registers/journal.yaml": &fstest.MapFile{Data: []byte(
			"kind: accounting_register\n" +
				"name: JournalEntry\n" +
				"chart: Main\n" +
				"resources:\n" +
				"  - name: amount\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 2\n" +
				"attributes:\n" +
				"  - name: note\n" +
				"    type: string\n" +
				"    length: 200\n",
		)},
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("test sxemasi yuklanmadi: %v", err)
	}
	return reg
}

// ---------------------------------------------------------------------------
// entries.<Ledger>.add() / Run() — Bosqich B, 2026-09-05
// ---------------------------------------------------------------------------

func TestRun_EntriesAdd_Valid(t *testing.T) {
	reg := testLedgerRegistry(t)
	script := `
entries.JournalEntry.add({
    debit: "acc_10_01",
    credit: "acc_51",
    subconto_dt: {Items: "item-1"},
    amount: "100.00",
    note: "birinchi provodka"
})
`
	res, err := Run(reg, script, ScriptContext{})
	if err != nil {
		t.Fatalf("Run xato qaytardi: %v", err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("1 ta Entry kutilgan edi, %d ta keldi", len(res.Entries))
	}
	e := res.Entries[0]
	if e.Ledger != "JournalEntry" {
		t.Errorf("Ledger = %q, kutilgan JournalEntry", e.Ledger)
	}
	if e.DebitAccount != "acc_10_01" || e.CreditAccount != "acc_51" {
		t.Errorf("DebitAccount/CreditAccount = %q/%q", e.DebitAccount, e.CreditAccount)
	}
	if e.SubcontoDt["Items"] != "item-1" {
		t.Errorf("SubcontoDt[Items] = %q, kutilgan item-1", e.SubcontoDt["Items"])
	}
	if len(e.SubcontoCt) != 0 {
		t.Errorf("SubcontoCt bo'sh bo'lishi kerak edi (acc_51 subconto talab qilmaydi), olindi: %v", e.SubcontoCt)
	}
	// convertFieldValue decimal.Decimal.String() orqali kanonik shaklga
	// keltiradi — "100.00" ortiqcha nollarsiz "100" bo'ladi (movement.go'dagi
	// bir xil qoida, qarang TestRun_MovementsAdd_Valid).
	if e.Fields["amount"] != "100" {
		t.Errorf("Fields[amount] = %v, kutilgan \"100\"", e.Fields["amount"])
	}
	if e.Fields["note"] != "birinchi provodka" {
		t.Errorf("Fields[note] = %v", e.Fields["note"])
	}
}

func TestRun_EntriesAdd_AttributeOptional(t *testing.T) {
	reg := testLedgerRegistry(t)
	script := `entries.JournalEntry.add({debit: "acc_51", credit: "acc_51", amount: "1"})`
	res, err := Run(reg, script, ScriptContext{})
	if err != nil {
		t.Fatalf("attribute ixtiyoriy bo'lishi kerak edi, olindi xato: %v", err)
	}
	if _, ok := res.Entries[0].Fields["note"]; ok {
		t.Error("note berilmagan bo'lsa Fields'da umuman bo'lmasligi kerak")
	}
}

func TestRun_EntriesAdd_DebitEqualsCreditAllowed(t *testing.T) {
	// ATAYLAB taqiqlanmagan (qarang: ledger.go, validateEntryFields doc-izohi)
	// — bir xil hisob ikkala tomonda ham qonuniy bo'lishi mumkin.
	reg := testLedgerRegistry(t)
	script := `entries.JournalEntry.add({debit: "acc_51", credit: "acc_51", amount: "5"})`
	if _, err := Run(reg, script, ScriptContext{}); err != nil {
		t.Fatalf("debit == credit rad etilmasligi kerak edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_MissingDebit(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({credit: "acc_51", amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), `"debit"`) {
		t.Fatalf("debit yo'qligi haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_MissingCredit(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({debit: "acc_51", amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), `"credit"`) {
		t.Fatalf("credit yo'qligi haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_UnknownAccount(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({debit: "acc_yoq", credit: "acc_51", amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "topilmadi") {
		t.Fatalf("noma'lum hisob haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_GroupAccountRejected(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({debit: "acc_10", credit: "acc_51", amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "GURUH") {
		t.Fatalf("guruh hisobga provodka rad etilishi kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_InactiveAccountRejected(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({debit: "acc_99", credit: "acc_51", amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "nofaol") {
		t.Fatalf("nofaol hisobga provodka rad etilishi kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_MissingSubconto(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({debit: "acc_10_01", credit: "acc_51", amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "subconto_dt") {
		t.Fatalf("subconto_dt yo'qligi haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_MissingSubcontoKey(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({debit: "acc_10_01", credit: "acc_51", subconto_dt: {}, amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "Items") {
		t.Fatalf("subconto_dt.Items yo'qligi haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_UnknownSubcontoKey(t *testing.T) {
	reg := testLedgerRegistry(t)
	script := `entries.JournalEntry.add({debit: "acc_10_01", credit: "acc_51", subconto_dt: {Items: "x", Extra: "y"}, amount: "1"})`
	_, err := Run(reg, script, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "Extra") {
		t.Fatalf("noma'lum subconto turi haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_SubcontoGivenButNotRequired(t *testing.T) {
	reg := testLedgerRegistry(t)
	script := `entries.JournalEntry.add({debit: "acc_51", credit: "acc_51", subconto_dt: {Items: "x"}, amount: "1"})`
	_, err := Run(reg, script, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "hech qanday subconto talab qilmaydi") {
		t.Fatalf("subconto talab qilinmagan hisobga subconto berilishi rad etilishi kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_MissingResource(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({debit: "acc_51", credit: "acc_51"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "resurs") {
		t.Fatalf("resurs yo'qligi haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_UnknownField(t *testing.T) {
	reg := testLedgerRegistry(t)
	script := `entries.JournalEntry.add({debit: "acc_51", credit: "acc_51", amount: "1", nosuch: "y"})`
	_, err := Run(reg, script, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Fatalf("noma'lum maydon haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_EngineImplicitFieldRejected(t *testing.T) {
	reg := testLedgerRegistry(t)
	script := `entries.JournalEntry.add({debit: "acc_51", credit: "acc_51", amount: "1", recorder_id: "y"})`
	_, err := Run(reg, script, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "recorder_id") {
		t.Fatalf("recorder_id rad etilishi kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_UnknownLedger(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.NoSuchLedger.add({debit: "a", credit: "b", amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "noma'lum AccountingRegister") {
		t.Fatalf("noma'lum registr haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_UnknownMethodOnHandle(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.remove({debit: "a"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "noma'lum metod") {
		t.Fatalf("noma'lum metod haqida xato kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_NonStringDebitRejected(t *testing.T) {
	reg := testLedgerRegistry(t)
	_, err := Run(reg, `entries.JournalEntry.add({debit: 5, credit: "acc_51", amount: "1"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), `"debit"`) {
		t.Fatalf("son debit qiymati rad etilishi kutilgan edi, olindi: %v", err)
	}
}

func TestRun_EntriesAdd_DecimalAmountViaDecimalConstructor(t *testing.T) {
	reg := testLedgerRegistry(t)
	script := `entries.JournalEntry.add({debit: "acc_51", credit: "acc_51", amount: decimal("2.5") * 2})`
	res, err := Run(reg, script, ScriptContext{})
	if err != nil {
		t.Fatalf("decimal(...) natijasi resurs sifatida qabul qilinishi kerak edi: %v", err)
	}
	if res.Entries[0].Fields["amount"] != "5" {
		t.Errorf("amount = %v, kutilgan \"5\"", res.Entries[0].Fields["amount"])
	}
}

// ---------------------------------------------------------------------------
// Movements va Entries bitta skriptda birga ishlatilishi mumkin
// ---------------------------------------------------------------------------

func TestRun_MovementsAndEntriesTogether(t *testing.T) {
	fsys := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n",
		)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\n" +
				"name: Stock\n" +
				"type: balance\n" +
				"dimensions:\n" +
				"  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
				"lock_order: [item]\n" +
				"resources:\n" +
				"  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n",
		)},
		"charts/main.yaml": &fstest.MapFile{Data: []byte(
			"kind: chart_of_accounts\nname: Main\naccounts:\n  - name: acc_51\n    code: \"51\"\n    title: \"Kassa\"\n",
		)},
		"accounting_registers/journal.yaml": &fstest.MapFile{Data: []byte(
			"kind: accounting_register\nname: JournalEntry\nchart: Main\nresources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n",
		)},
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("test sxemasi yuklanmadi: %v", err)
	}
	script := `
movements.Stock.add({movement_kind: "receipt", item: "11111111-1111-1111-1111-111111111111", quantity: "1"})
entries.JournalEntry.add({debit: "acc_51", credit: "acc_51", amount: "1"})
`
	res, err := Run(reg, script, ScriptContext{})
	if err != nil {
		t.Fatalf("Run xato qaytardi: %v", err)
	}
	if len(res.Movements) != 1 || len(res.Entries) != 1 {
		t.Fatalf("1 ta Movement va 1 ta Entry kutilgan edi, olindi: %d/%d", len(res.Movements), len(res.Entries))
	}
}
