package sqlite

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Maydon ixtiyoriy qilinganda (2026-12-26) eski bazadagi NOT NULL ham olinadi: avval ustun majburiy qolib, maydonni böş
// qoldirgan foydalanuvçi "NOT NULL constraint failed" xatosini olardi (yangi bazada xato yöq edi).

// optionalSchema - 2-bosqiçda ixtiyoriy bölgan maydonlar: hujjat sarlavhasi, tabel qismi va maʼlumotnoma (har tur).
func optionalSchema(t *testing.T, optional bool) *metadata.SchemaRegistry {
	t.Helper()
	opt := ""
	if optional {
		opt = ", optional: true"
	}
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(strings.ReplaceAll(s, "@", opt))} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/partners.yaml": f("kind: catalog\nname: Partners\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: owner, type: ref, ref: Catalog.Partners@}\n  - {name: price, type: decimal, precision: 18, scale: 2@}\n  - {name: kind, type: enum, values: [a, b]@}\n" +
			"  - {name: rank, type: int@}\n  - {name: since, type: timestamp@}\nindexes:\n  - {fields: [title], unique: true}\n  - {fields: [owner]}\n"),
		"documents/cashout.yaml": f("kind: document\nname: CashOut\nnumbering: {prefix: \"C-\", length: 4}\nheader:\n  - {name: counterparty, type: ref, ref: Catalog.Partners@}\n" +
			"  - {name: note, type: string, length: 50@}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items@}\n    - {name: quantity, type: decimal, precision: 18, scale: 3}\n"),
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

// optionalWant - optionalSchema'da ixtiyoriy bölgan ustunlar.
var optionalWant = "catalog_items.kind catalog_items.owner catalog_items.price catalog_items.rank catalog_items.since " +
	"document_cashout.counterparty document_cashout_rows.item"

func optionalChanges(cs []MigrateChange) string {
	var out []string
	for _, c := range cs {
		n := c.Table + "." + c.Column
		if c.Kind != MigrateOptionalColumn {
			n += "(" + string(c.Kind) + ")"
		}
		out = append(out, n)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

const (
	optPartner = "00000000-0000-0000-0000-0000000000a1"
	optItem    = "00000000-0000-0000-0000-0000000000b1"
	optDoc     = "00000000-0000-0000-0000-0000000000c1"
)

func optionalSeed(t *testing.T, e *Engine) {
	t.Helper()
	ctx := context.Background()
	since := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, r := range []storage.Record{
		{Table: "catalog_partners", ID: optPartner, Fields: map[string]any{"title": "Hamkor"}},
		{Table: "catalog_items", ID: optItem, Fields: map[string]any{"title": "Un", "owner": optPartner, "price": "12.50", "kind": "b", "rank": int64(7), "since": since}},
		{Table: "document_cashout", ID: optDoc, Fields: map[string]any{"number": "C-0001", "counterparty": optPartner, "note": "eslatma", "amount": "5.00"}},
	} {
		if err := e.Insert(ctx, r); err != nil {
			t.Fatalf("%s: %v", r.Table, err)
		}
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_cashout_rows (doc_id, line_no, item, quantity) VALUES ('"+optDoc+"', 1, '"+optItem+"', '3.000')"); err != nil {
		t.Fatal(err)
	}
}

// optionalCheck - eski maʼlumot joyida, böş qiymat yoziladi, taşqi kalit va noyoblik işlaydi.
func optionalCheck(t *testing.T, e *Engine) {
	t.Helper()
	ctx := context.Background()
	one := func(table, id string) map[string]any {
		t.Helper()
		recs, err := e.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
		if err != nil || len(recs) != 1 {
			t.Fatalf("%s: %v %v", table, recs, err)
		}
		return recs[0].Fields
	}
	if f := one("catalog_items", optItem); f["owner"] != optPartner || f["kind"] != "b" || fmt.Sprint(f["price"]) != "12.5" && fmt.Sprint(f["price"]) != "12.50" || fmt.Sprint(f["rank"]) != "7" || f["since"] == nil {
		t.Errorf("maʼlumotnoma qiymatlari: %v", f)
	}
	if f := one("document_cashout", optDoc); f["counterparty"] != optPartner || f["number"] != "C-0001" || f["note"] != "eslatma" {
		t.Errorf("hujjat qiymatlari: %v", f)
	}
	ins := func(table, id string, fields map[string]any) error {
		return e.Insert(ctx, storage.Record{Table: table, ID: id, Fields: fields})
	}
	if err := ins("catalog_items", "00000000-0000-0000-0000-0000000000b2", map[string]any{"title": "Yog'", "owner": nil, "price": nil, "kind": nil, "rank": nil, "since": nil}); err != nil {
		t.Errorf("böş maʼlumotnoma maydonlari: %v", err)
	}
	if err := ins("document_cashout", "00000000-0000-0000-0000-0000000000c2", map[string]any{"number": "C-0002", "counterparty": nil, "note": "", "amount": "1.00"}); err != nil {
		t.Errorf("böş hujjat maydoni: %v", err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_cashout_rows (doc_id, line_no, item, quantity) VALUES ('"+optDoc+"', 2, NULL, '1.000')"); err != nil {
		t.Errorf("böş qator maydoni: %v", err)
	}
	if err := ins("catalog_items", "00000000-0000-0000-0000-0000000000b3", map[string]any{"title": "Tuz", "owner": "00000000-0000-0000-0000-0000000000ff"}); !errors.Is(err, storage.ErrBadReference) {
		t.Errorf("taşqi kalit yöqoldi: %v", err)
	}
	if err := ins("document_cashout", "00000000-0000-0000-0000-0000000000c3", map[string]any{"number": "C-0001", "note": "", "amount": "1.00"}); !errors.Is(err, storage.ErrDuplicate) {
		t.Errorf("raqam noyobligi yöqoldi: %v", err)
	}
	// Majburiy maydon majburiyligiça, xato esa jadval va ustunni alohida aytadi.
	err := ins("document_cashout", "00000000-0000-0000-0000-0000000000c4", map[string]any{"number": "C-0004", "note": "", "amount": nil})
	var ne *storage.NotNullError
	if !errors.As(err, &ne) || ne.Table != "document_cashout" || ne.Column != "amount" {
		t.Errorf("majburiy maydon: %v", err)
	}
}

func optionalScenario(t *testing.T, e *Engine, migrate func(reg *metadata.SchemaRegistry, dry, destructive bool) ([]MigrateChange, error), shape func() string) {
	t.Helper()
	v1, v2 := optionalSchema(t, false), optionalSchema(t, true)
	for _, destructive := range []bool{false, true} {
		if cs, err := migrate(v2, true, destructive); err != nil || optionalChanges(cs) != optionalWant {
			t.Fatalf("reja (buzuvçi %v): %s, %v", destructive, optionalChanges(cs), err)
		}
	}
	before := shape()
	cs, err := migrate(v2, false, false)
	if err != nil || optionalChanges(cs) != optionalWant {
		t.Fatalf("v2: %s, %v", optionalChanges(cs), err)
	}
	if after := shape(); after != before {
		t.Errorf("indeks va taşqi kalitlar özgardi:\noldin %s\nkeyin %s", before, after)
	}
	optionalCheck(t, e)
	if again, err := migrate(v2, false, false); err != nil || len(again) != 0 {
		t.Errorf("ikkinçi migratsiya: %+v, %v", again, err)
	}
	// Teskari yönaliş (ixtiyoriydan majburiyga) avvalgidek: baza özgarmaydi, majburiylikni dastur tekşiradi.
	if back, err := migrate(v1, false, false); err != nil || len(back) != 0 {
		t.Errorf("majburiyga qaytariş: %+v, %v", back, err)
	}
}

func TestSQLite_MigrateSchema_FieldBecomesOptional(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	if _, err := MigrateSchema(ctx, e, optionalSchema(t, false), false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SyncIndexes(ctx, optionalSchema(t, false), false); err != nil {
		t.Fatal(err)
	}
	optionalSeed(t, e)
	shape := func() string {
		t.Helper()
		var out []string
		for _, table := range []string{"catalog_items", "document_cashout", "document_cashout_rows"} {
			for n, s := range tableIndexes(t, e, table) {
				out = append(out, n+": "+s)
			}
			rows, err := e.db.QueryContext(ctx, `SELECT "from" || ' -> ' || "table" || '.' || "to" || ' ' || on_delete FROM pragma_foreign_key_list(?)`, table)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var s string
				if err := rows.Scan(&s); err != nil {
					t.Fatal(err)
				}
				out = append(out, table+" "+s)
			}
			rows.Close()
		}
		sort.Strings(out)
		return strings.Join(out, "\n")
	}
	optionalScenario(t, e, func(reg *metadata.SchemaRegistry, dry, destructive bool) ([]MigrateChange, error) {
		return MigrateSchemaOpts(ctx, e, reg, dry, destructive)
	}, shape)
	var bad int
	if err := e.db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&bad); err != nil || bad != 0 {
		t.Errorf("foreign_key_check: %d, %v", bad, err)
	}
}

// Baza eski platformada allaqaçon şu sxemaga ötgan (versiya bir xil, migratsiya işlamaydi): oçilişda tuzatiladi.
func TestSQLite_RelaxOptionalColumns(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	if _, err := MigrateSchema(ctx, e, optionalSchema(t, false), false); err != nil {
		t.Fatal(err)
	}
	optionalSeed(t, e)
	v2 := optionalSchema(t, true)
	called := 0
	stop := errors.New("zaxira olinmadi")
	if _, err := e.RelaxOptionalColumns(ctx, v2, func() error { called++; return stop }); !errors.Is(err, stop) {
		t.Fatalf("zaxira xatosi: %v", err)
	}
	if cs, err := e.RelaxOptionalColumns(ctx, v2, func() error { called++; return nil }); err != nil || len(cs) != len(strings.Fields(optionalWant)) {
		t.Fatalf("%v, %v", cs, err)
	}
	optionalCheck(t, e)
	if cs, err := e.RelaxOptionalColumns(ctx, v2, func() error { called++; return nil }); err != nil || len(cs) != 0 || called != 2 {
		t.Errorf("takror: %v, %v, zaxira %d marta", cs, err, called)
	}
}
