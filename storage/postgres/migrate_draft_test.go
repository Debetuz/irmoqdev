package postgres

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// `incomplete_drafts` yoqilgan yangi reliz (0.59, A3): eski bazada majburiy maydon ustunlari ham NULL qabul qiladi, maʼlumot
// joyida. Öçirilganda baza özgarmaydi.
func draftSchema(t *testing.T, on bool, more ...string) *metadata.SchemaRegistry {
	t.Helper()
	flag, header, sections := "", "", ""
	for _, x := range more {
		if h, ok := strings.CutPrefix(x, "HEADER:"); ok {
			header += h
		} else {
			sections += x
		}
	}
	if on {
		flag = "incomplete_drafts: true\n"
	}
	reg, err := metadata.LoadFS(fstest.MapFS{
		"p.yaml": {Data: []byte("kind: catalog\nname: Partners\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"d.yaml": {Data: []byte("kind: document\nname: CashOut\nposting: true\n" + flag + "header:\n  - {name: partner, type: ref, ref: Catalog.Partners}\n" +
			"  - {name: note, type: string, length: 50}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n  - {name: urgent, type: bool}\n" +
			"  - {name: total, type: decimal, precision: 18, scale: 2, formula: \"amount * 2\"}\n" + header +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Partners}\n    - {name: name, type: string, length: 10}\n" + sections)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

const draftWant = "document_cashout.amount document_cashout.partner document_cashout_rows.item"

func TestIntegration_MigrateIncompleteDrafts(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	emptyDB(t, db)
	e := NewEngine(db)
	if _, err := MigrateSchema(ctx, db, draftSchema(t, false), false); err != nil {
		t.Fatal(err)
	}
	const partner = "00000000-0000-0000-0000-0000000000a1"
	seed := func(table, id string, f map[string]any) error {
		return e.Insert(ctx, storage.Record{Table: table, ID: id, Fields: f})
	}
	if err := seed("catalog_partners", partner, map[string]any{"title": "Hamkor"}); err != nil {
		t.Fatal(err)
	}
	full := map[string]any{"partner": partner, "note": "n", "amount": "5.00", "urgent": false, "total": "10.00"}
	empty := map[string]any{"partner": nil, "note": "", "amount": nil, "urgent": false, "total": "0.00"}
	if err := seed("document_cashout", "00000000-0000-0000-0000-0000000000c1", full); err != nil {
		t.Fatal(err)
	}
	if err := seed("document_cashout", "00000000-0000-0000-0000-0000000000c2", empty); err == nil {
		t.Fatal("kalitsiz baza böş maydonni qabul qildi")
	}
	cs, err := MigrateSchema(ctx, db, draftSchema(t, true), false)
	if err != nil || optionalChanges(cs) != draftWant {
		t.Fatalf("%s, %v", optionalChanges(cs), err)
	}
	if err := seed("document_cashout", "00000000-0000-0000-0000-0000000000c2", empty); err != nil {
		t.Errorf("böş qoralama: %v", err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_cashout_rows (doc_id, line_no, item, name) VALUES ('00000000-0000-0000-0000-0000000000c2', 1, NULL, '')"); err != nil {
		t.Errorf("böş qator: %v", err)
	}
	recs, err := e.Find(ctx, storage.Query{Table: "document_cashout", Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: "00000000-0000-0000-0000-0000000000c1"}}})
	if err != nil || len(recs) != 1 || recs[0].Fields["partner"] != partner || !strings.HasPrefix(recs[0].Fields["amount"].(string), "5") {
		t.Errorf("eski hujjat: %v %v", recs, err)
	}
	for _, on := range []bool{true, false} { // takror va öçiriş
		if cs, err := MigrateSchema(ctx, db, draftSchema(t, on), false); err != nil || len(cs) != 0 {
			t.Errorf("yoqilgan=%v: %v, %v", on, cs, err)
		}
	}
	// Keyin qöşilgan jadval qismining majburiy ustuni ham.
	if _, err := MigrateSchema(ctx, db, draftSchema(t, true, "  extra:\n    - {name: item, type: ref, ref: Catalog.Partners}\n"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_cashout_extra (doc_id, line_no, item) VALUES ('00000000-0000-0000-0000-0000000000c2', 1, NULL)"); err != nil {
		t.Errorf("yangi jadval qismi: %v", err)
	}
	// Hujjatlari bor jadvalga yangi majburiy maydon: eski hujjatlarda böş qoladi.
	if _, err := MigrateSchema(ctx, db, draftSchema(t, true, "  extra:\n    - {name: item, type: ref, ref: Catalog.Partners}\n", "HEADER:  - {name: agent, type: ref, ref: Catalog.Partners}\n"), false); err != nil {
		t.Errorf("yangi majburiy maydon: %v", err)
	}
	// Yangi baza ham şunday quriladi.
	ddl, err := GenerateDDL(draftSchema(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if s := strings.Join(ddl.CreateTables, "\n"); strings.Contains(s, "partner UUID NOT NULL") || !strings.Contains(s, "partner UUID") || !strings.Contains(s, "urgent BOOLEAN NOT NULL") {
		t.Errorf("DDL:\n%s", s)
	}
}
