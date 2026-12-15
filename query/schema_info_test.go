package query

import (
	"strings"
	"testing"
)

// So'rov tili sxemasi (2026-09-24) — muharrirning avtoto'ldirishi shundan
// quriladi, shuning uchun u HAQIQIY jadval tavsiflari bilan bir xil bo'lishi kerak.
func TestSchemaInfo_DemoSchema(t *testing.T) {
	reg := demoReg(t)
	info := Schema(reg)

	rels := map[string]RelationInfo{}
	for _, r := range info.Relations {
		rels[r.Name] = r
	}
	for _, want := range []string{"Catalog.Items", "Document.Sale", "Document.Sale.rows", "Register.Stock", "Ledger.Journal", "Chart.Main"} {
		if _, ok := rels[want]; !ok {
			t.Errorf("%q manbasi yo'q (bor: %d ta)", want, len(info.Relations))
		}
	}

	// Ustunlar — tizim ustunlari bilan birga, resolver ko'radigan holatda.
	cols := func(name string) map[string]ColumnInfo {
		out := map[string]ColumnInfo{}
		for _, c := range rels[name].Columns {
			out[c.Name] = c
		}
		return out
	}
	items := cols("Catalog.Items")
	if c, ok := items["price"]; !ok || !strings.HasPrefix(c.Type, "decimal(") {
		t.Errorf("Catalog.Items.price: %+v", c)
	}
	if c := items["unit"]; c.RefKind != "catalog" || c.RefName != "Units" {
		t.Errorf("havola ustuni: %+v", c)
	}
	if _, ok := items["deleted"]; !ok {
		t.Error("tizim ustuni deleted ko'rinishi kerak (1C'dagidek)")
	}
	if c := cols("Document.Sale")["posted"]; c.Type != "bool" {
		t.Errorf("Document.Sale.posted: %+v", c)
	}
	if c := cols("Document.Sale.rows")["doc_id"]; c.RefKind != "document" || c.RefName != "Sale" {
		t.Errorf("tabel qismidan sarlavhaga havola: %+v", c)
	}
	if c := cols("Register.Stock")["movement_kind"]; c.Type != "string" {
		t.Errorf("Register.Stock.movement_kind: %+v", c)
	}

	// Virtual jadvallar: balance registrda uchtasi, ledgerda to'rttasi.
	if got := strings.Join(rels["Register.Stock"].Virtual, ","); got != "Balance,Turnover,BalanceAndTurnover" {
		t.Errorf("Register.Stock virtual: %q", got)
	}
	if got := strings.Join(rels["Ledger.Journal"].Virtual, ","); got != "Balance,Turnover,TurnoverDrCr,BalanceAndTurnover" {
		t.Errorf("Ledger.Journal virtual: %q", got)
	}
	if len(rels["Catalog.Items"].Virtual) != 0 {
		t.Errorf("ma'lumotnomada virtual jadval bo'lmasligi kerak: %v", rels["Catalog.Items"].Virtual)
	}

	// Funksiyalar ro'yxati til bilan bir xil (yopiq ro'yxat, types.go).
	if len(info.Functions) != len(funcs) {
		t.Errorf("funksiyalar soni %d, tilda %d", len(info.Functions), len(funcs))
	}
	for _, f := range info.Functions {
		if _, ok := funcs[f]; !ok {
			t.Errorf("noma'lum funksiya taklifi: %s", f)
		}
	}

	// Har bir e'lon qilingan manba HAQIQATDA so'rovda ishlashi kerak.
	for _, r := range info.Relations {
		src := "SELECT * FROM " + r.Name + " AS t"
		if _, err := Prepare(src, reg); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}
