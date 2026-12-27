package posting

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Registr kaliti qulfda, `non_negative` tekşiruvida va qoldiq sörovida bir xil körinişda bölişi kerak
// (storage.RegisterKeys). Testlar haqiqiy bazada: SQLite - doim, PostgreSQL - IRMOQ_TEST_DATABASE_URL bilan.

const keyRegister = `kind: register
name: Stock
type: balance
dimensions:
  - {name: item, type: uuid}
  - {name: lot, type: string, length: 40}
  - {name: at, type: timestamp, optional: true}
lock_order: [item, lot, at]
resources:
  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}
`

const keyPrices = `kind: information_register
name: Prices
periodic: true
dimensions:
  - {name: item, type: uuid}
  - {name: lot, type: string, length: 40}
fields:
  - {name: price, type: decimal, precision: 18, scale: 2}
`

const keyDocument = `kind: document
name: Move
header:
  - {name: note, type: string, length: 50, optional: true}
tabular_sections:
  rows:
    - {name: kind, type: string, length: 10}
    - {name: item, type: string, length: 40}
    - {name: lot, type: string, length: 40}
    - {name: at, type: string, length: 40, optional: true}
    - {name: quantity, type: decimal, precision: 18, scale: 3}
post_registers: [Stock]
script_inline: |
  for r in rows {
      movements.Stock.add({movement_kind: r.kind, item: r.item, lot: r.lot, at: r.at, quantity: r.quantity})
  }
`

const (
	keyItem      = "01a28f00-0000-7000-8000-00000000abcd"
	keyItemUpper = "01A28F00-0000-7000-8000-00000000ABCD"
)

type keyBase struct {
	t      *testing.T
	store  storage.Engine
	reg    *metadata.SchemaRegistry
	totals bool
}

// onBothBases - test avval jamlanmasiz, keyin jamlanmali registrda, har safar yangi bazada.
func onBothBases(t *testing.T, script string, run func(b keyBase)) {
	t.Helper()
	doc := keyDocument
	if script != "" {
		doc = doc[:strings.Index(doc, "script_inline")] + "script_inline: |\n  " + strings.ReplaceAll(strings.TrimSpace(script), "\n", "\n  ") + "\n"
	}
	onBothBasesOf(t, keyRegister, doc, run)
}

// onBothBasesOf - onBothBases, registr va hujjat taʼrifi berilgan.
func onBothBasesOf(t *testing.T, stock, doc string, run func(b keyBase)) {
	t.Helper()
	for _, totals := range []bool{false, true} {
		register := stock
		if totals {
			register += "totals: {enabled: true}\n"
		}
		reg, err := metadata.LoadFS(fstest.MapFS{"registers/stock.yaml": {Data: []byte(register)}, "documents/move.yaml": {Data: []byte(doc)},
			"information_registers/prices.yaml": {Data: []byte(keyPrices)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		t.Run(fmt.Sprintf("sqlite/totals=%v", totals), func(t *testing.T) {
			e, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "k.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = e.Close() })
			ddl, err := sqlite.GenerateDDL(reg)
			if err == nil {
				err = sqlite.ApplyDDL(context.Background(), e.DB(), ddl.Statements())
			}
			if err == nil {
				err = e.ConfigureTotals(reg)
			}
			if err != nil {
				t.Fatal(err)
			}
			run(keyBase{t, e, reg, totals})
		})
		t.Run(fmt.Sprintf("postgres/totals=%v", totals), func(t *testing.T) {
			if os.Getenv("IRMOQ_TEST_DATABASE_URL") == "" {
				t.Skip("IRMOQ_TEST_DATABASE_URL örnatilmagan")
			}
			db := ledgerTestDB(t)
			if _, err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
				t.Fatal(err)
			}
			ddl, err := postgres.GenerateDDL(reg)
			if err == nil {
				err = postgres.ApplyDDL(context.Background(), db, ddl.Statements())
			}
			if err != nil {
				t.Fatal(err)
			}
			e := postgres.NewEngine(db)
			e.ConfigureTotals(reg)
			run(keyBase{t, e, reg, totals})
		})
	}
}

// row - "receipt|expense item lot soni [vaqt]" qatori.
func keyRow(kind, item, lot, qty string, at ...string) map[string]any {
	r := map[string]any{"kind": kind, "item": item, "lot": lot, "quantity": qty}
	if len(at) > 0 {
		r["at"] = at[0]
	}
	return r
}

func (b keyBase) create(rows ...map[string]any) string {
	b.t.Helper()
	doc, _ := b.reg.Document("Move")
	id, err := document.Create(context.Background(), b.store, doc, map[string]any{}, map[string][]map[string]any{"rows": rows})
	if err != nil {
		b.t.Fatal(err)
	}
	return id
}

func (b keyBase) postDoc(store storage.Engine, id string, rows ...map[string]any) error {
	doc, _ := b.reg.Document("Move")
	sec := make([]map[string]interface{}, len(rows))
	for i, r := range rows {
		sec[i] = map[string]interface{}{"at": nil}
		for k, v := range r {
			sec[i][k] = v
		}
	}
	_, err := Post(context.Background(), b.reg, store, businesslogic.NewTengoEngine(), Input{Document: doc, DocumentID: id,
		Period: time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC), Header: map[string]interface{}{}, Sections: map[string][]map[string]interface{}{"rows": sec}})
	return err
}

func (b keyBase) move(rows ...map[string]any) (string, error) {
	b.t.Helper()
	id := b.create(rows...)
	return id, b.postDoc(b.store, id, rows...)
}

func (b keyBase) mustMove(rows ...map[string]any) string {
	b.t.Helper()
	id, err := b.move(rows...)
	if err != nil {
		b.t.Fatal(err)
	}
	return id
}

// balances - "lot[@vaqt]=soni" röyxati, kalit tartibida.
func (b keyBase) balances() string {
	b.t.Helper()
	rows, err := b.store.ListBalances(context.Background(), storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"lot", "item", "at"}, Resources: []string{"quantity"}})
	if err != nil {
		b.t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		s := fmt.Sprint(r.Dims["lot"])
		if at, ok := r.Dims["at"].(time.Time); ok {
			s += "@" + at.Format("15:04:05.999999999")
		}
		out = append(out, s+"="+r.Resources["quantity"])
	}
	return strings.Join(out, " ")
}

// wantShort - rad etişda aytilgan yetişmovçiliklar: "lot:soni".
func (b keyBase) wantShort(err error, want string) {
	b.t.Helper()
	if !errors.Is(err, storage.ErrInsufficientStock) {
		b.t.Fatalf("yetişmovçilik kutilgan (%s), olingani: %v; qoldiq: %s", want, err, b.balances())
	}
	var many *storage.ShortagesError
	var one *storage.ShortageError
	var list []*storage.ShortageError
	if errors.As(err, &many) {
		list = many.List
	} else if errors.As(err, &one) {
		list = append(list, one)
	}
	var got []string
	for _, s := range list {
		for _, d := range s.Dims {
			if d.Name == "lot" {
				got = append(got, fmt.Sprintf("%v:%s", d.Value, s.Missing))
			}
		}
	}
	if strings.Join(got, " ") != want {
		b.t.Fatalf("yetişmovçilik %v, kutilgani %s", got, want)
	}
}

// Matn ölçovida "A" va "a" - ikki partiya: bittasining qoldig'i ikkinçisining çiqimini yopmaydi.
func TestRegisterKey_TextCaseMatters(t *testing.T) {
	onBothBases(t, "", func(b keyBase) {
		b.mustMove(keyRow("receipt", keyItem, "A", "10"))
		_, err := b.move(keyRow("expense", keyItem, "A", "1"), keyRow("expense", keyItem, "a", "2"))
		b.wantShort(err, "a:2")

		// Bekor qilişda ham: "A" kirimi sotilgan, "a" kirimi esa yöq.
		in := b.mustMove(keyRow("receipt", keyItem, "a", "5"), keyRow("receipt", keyItem, "A", "1"))
		b.mustMove(keyRow("expense", keyItem, "a", "4"))
		doc, _ := b.reg.Document("Move")
		b.wantShort(document.Unpost(context.Background(), b.store, doc, in), "a:4")
		if got := b.balances(); got != "A=11.000 a=1.000" && got != "a=1.000 A=11.000" {
			b.t.Fatalf("qoldiq: %s", got)
		}
	})
}

// Skript bitta ijroda "A" va "a" qoldig'ini öqisa, ikkinçisi birinçisining keşidan kelmaydi.
func TestRegisterKey_ScriptReadsBothCases(t *testing.T) {
	script := `
for r in rows {
    if r.kind == "expense" {
        a := balances.Stock.get({item: r.item, lot: "A", at: undefined})
        b := balances.Stock.get({item: r.item, lot: "a", at: undefined})
        reject("A=" + a.quantity + " a=" + b.quantity + " " + len(balances.Stock.list({item: r.item, lot: "a", at: undefined})))
    }
    movements.Stock.add({movement_kind: r.kind, item: r.item, lot: r.lot, at: r.at, quantity: r.quantity})
}`
	onBothBases(t, script, func(b keyBase) {
		b.mustMove(keyRow("receipt", keyItem, "A", "10"), keyRow("receipt", keyItem, "a", "3"))
		_, err := b.move(keyRow("expense", keyItemUpper, "A", "1"))
		if err == nil || !strings.Contains(err.Error(), "A=10 a=3 1") {
			b.t.Fatalf("skript öqigan qoldiq: %v", err)
		}
	})
}

// UUID esa harf kattaligiga boğliq emas: ikki yozuv - bitta tovar, qoldiq ham bitta.
func TestRegisterKey_UUIDCaseIgnored(t *testing.T) {
	onBothBases(t, "", func(b keyBase) {
		b.mustMove(keyRow("receipt", keyItemUpper, "A", "4"), keyRow("receipt", keyItem, "A", "6"))
		if got := b.balances(); got != "A=10.000" {
			b.t.Fatalf("qoldiq: %s", got)
		}
		_, err := b.move(keyRow("expense", keyItemUpper, "A", "6"), keyRow("expense", keyItem, "A", "5"))
		b.wantShort(err, "A:1")
		id := b.mustMove(keyRow("expense", keyItemUpper, "A", "5"), keyRow("expense", keyItem, "A", "5"))

		// Natija SÖRALGAN kalit böyiça topiladi: çaqiruvçi UUID'ni katta harfda bergan bölsa ham.
		upper := storage.BalanceKey{Dims: map[string]any{"item": keyItemUpper, "lot": "A", "at": nil}}
		got, err := b.store.BatchGetBalances(context.Background(), storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{upper}})
		if err != nil {
			b.t.Fatal(err)
		}
		if bal, ok := got[upper.Hash()]; !ok || bal.Resources["quantity"] != "0.000" {
			b.t.Fatalf("katta harfli UUID böyiça qoldiq: %v", got)
		}
		doc, _ := b.reg.Document("Move")
		if err := document.Unpost(context.Background(), b.store, doc, id); err != nil {
			b.t.Fatal(err)
		}
		if got := b.balances(); got != "A=10.000" {
			b.t.Fatalf("bekor qilgandan keyin: %s", got)
		}
	})
}

// slowStore - Commit oldidan töxtab turadigan baza: ikkinçi hujjat şu oraliqda ötişga urinadi.
type slowStore struct {
	storage.Engine
	reached chan struct{}
	release chan struct{}
}

func (s *slowStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	tx, err := s.Engine.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	return &slowTx{Tx: tx, s: s}, nil
}

type slowTx struct {
	storage.Tx
	s *slowStore
}

func (t *slowTx) Commit(ctx context.Context) error {
	close(t.s.reached)
	<-t.s.release
	return t.Tx.Commit(ctx)
}

// race - birinçi hujjat hamma tekşiruvdan ötib, Commit oldida turganda ikkinçisi ötkaziladi. Ikkalasining xatosi.
func (b keyBase) race(first, second map[string]any) (error, error) {
	b.t.Helper()
	slow := &slowStore{Engine: b.store, reached: make(chan struct{}), release: make(chan struct{})}
	id1, id2 := b.create(first), b.create(second)
	done1, done2 := make(chan error, 1), make(chan error, 1)
	go func() { done1 <- b.postDoc(slow, id1, first) }()
	select {
	case <-slow.reached:
	case err := <-done1:
		b.t.Fatalf("birinçi hujjat Commit'gaça yetmadi: %v", err)
	}
	go func() { done2 <- b.postDoc(b.store, id2, second) }()
	select {
	case err := <-done2: // qulf bölmasa ikkinçisi şu yerda tugaydi
		close(slow.release)
		return <-done1, err
	case <-time.After(300 * time.Millisecond): // qulfda kutyapti
		close(slow.release)
		return <-done1, <-done2
	}
}

// Bitta vaqtning turli yozuvi - bitta kalit va bitta qulf: ikki parallel çiqim qoldiqni minusga tuşira olmaydi.
func TestRegisterKey_SameTimeOneLock(t *testing.T) {
	onBothBases(t, "", func(b keyBase) {
		b.mustMove(keyRow("receipt", keyItem, "A", "10", "2026-05-01T00:00:00Z"))
		for _, at := range []string{"2026-05-01T05:00:00+05:00", "2026-05-01"} {
			err1, err2 := b.race(keyRow("expense", keyItem, "A", "7", "2026-05-01T00:00:00Z"), keyRow("expense", keyItem, "A", "7", at))
			if err1 != nil {
				b.t.Fatal(err1)
			}
			b.wantShort(err2, "A:4")
			b.mustMove(keyRow("receipt", keyItem, "A", "7", at))
			if got := b.balances(); got != "A@00:00:00=10.000" {
				b.t.Fatalf("%s: qoldiq %s", at, got)
			}
		}
	})
}

// PostgreSQL öqiy oladigan, lekin kalitga keltirib bölmaydigan yozuv ikkala bazada ham rad etiladi.
func TestRegisterKey_UnknownTimeRejected(t *testing.T) {
	onBothBases(t, "", func(b keyBase) {
		_, err := b.move(keyRow("receipt", keyItem, "A", "10", "May 1 2026"))
		var ve *storage.ValueError
		if !errors.As(err, &ve) || !strings.Contains(ve.Msg, "Stock.at") {
			b.t.Fatalf("ValueError kutilgan: %v", err)
		}
		if got := b.balances(); got != "" {
			b.t.Fatalf("qoldiq %s", got)
		}
	})
}

// PostgreSQL vaqtni mikrosekundgaça yaxlitlaydi: undan mayda farq u yerda bitta kalit, SQLite'da esa ikkita.
func TestRegisterKey_TimePrecisionOfBase(t *testing.T) {
	onBothBases(t, "", func(b keyBase) {
		b.mustMove(keyRow("receipt", keyItem, "A", "10", "2026-05-01T00:00:00Z"))
		err1, err2 := b.race(keyRow("expense", keyItem, "A", "7", "2026-05-01T00:00:00Z"), keyRow("expense", keyItem, "A", "7", "2026-05-01T00:00:00.0000001Z"))
		if err1 != nil {
			b.t.Fatal(err1)
		}
		if _, pg := b.store.(*postgres.Engine); pg {
			b.wantShort(err2, "A:4")
		} else {
			b.wantShort(err2, "A:7")
		}
		// Bitta hujjatda ikkala yozuv: kirim va çiqim bir kalitda yig'iladi, qoldiq esa minusga tuşmaydi.
		if _, pg := b.store.(*postgres.Engine); pg {
			b.mustMove(keyRow("expense", keyItem, "A", "5", "2026-05-01T00:00:00Z"), keyRow("receipt", keyItem, "A", "5", "2026-05-01T00:00:00.0000001Z"))
			if got := b.balances(); got != "A@00:00:00=3.000" {
				b.t.Fatalf("qoldiq %s", got)
			}
		}
	})
}

// SQLite vaqtni nanosekundgaça saqlaydi: 100 ns farq qiladigan ikki partiya - ikki kalit, birining qoldig'i ikkinçisining
// yetişmovçiligini yaşirmaydi. PostgreSQL'da bu ikki yozuv bitta kalit, qoldiq ham bitta.
func TestRegisterKey_NanosecondKeysApart(t *testing.T) {
	onBothBases(t, "", func(b keyBase) {
		const first, second = "2026-05-01T00:00:00.000000000Z", "2026-05-01T00:00:00.000000100Z"
		b.mustMove(keyRow("receipt", keyItem, "A", "10", first))
		_, err := b.move(keyRow("expense", keyItem, "A", "1", first), keyRow("expense", keyItem, "A", "2", second))
		if _, pg := b.store.(*postgres.Engine); pg {
			if err != nil {
				b.t.Fatal(err)
			}
			if got := b.balances(); got != "A@00:00:00=7.000" {
				b.t.Fatalf("qoldiq %s", got)
			}
			return
		}
		b.wantShort(err, "A:2")
	})
}

// Bitta sörovdagi UUID bölmagan kalit faqat öziniki uçun böş: töğri kalitning matn ölçovida şu yozuv bölsa ham uning
// qoldig'i qaytadi.
func TestRegisterKey_BadUUIDDropsOnlyItself(t *testing.T) {
	onBothBases(t, "", func(b keyBase) {
		ctx := context.Background()
		b.mustMove(keyRow("receipt", keyItem, "B1", "7"), keyRow("receipt", keyItem, "B3", "4"))
		dims := []map[string]any{{"item": keyItem, "lot": "B1"}, {"item": "B1", "lot": "B2"}, {"item": keyItem, "lot": "B3"}, {"item": "B3", "lot": "B1"}}
		q := storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"}}
		slice := storage.SliceLastQuery{Register: "Prices", Dimensions: []string{"item", "lot"}}
		for _, d := range dims {
			q.Keys = append(q.Keys, storage.BalanceKey{Dims: map[string]any{"item": d["item"], "lot": d["lot"], "at": nil}})
			slice.Keys = append(slice.Keys, storage.BalanceKey{Dims: d})
		}
		got, err := b.store.BatchGetBalances(ctx, q)
		if err != nil || len(got) != 2 || got[q.Keys[0].Hash()].Resources["quantity"] != "7.000" || got[q.Keys[2].Hash()].Resources["quantity"] != "4.000" {
			b.t.Errorf("qoldiq: %+v %v", got, err)
		}

		for i, lot := range []string{"B1", "B3"} {
			if err := b.store.Insert(ctx, storage.Record{Table: postgres.InfoRegisterTable("Prices"), Fields: map[string]any{
				"item": keyItem, "lot": lot, "period": time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), "price": fmt.Sprintf("%d.00", 10+i)}}); err != nil {
				b.t.Fatal(err)
			}
		}
		rows, err := b.store.SliceLast(ctx, slice)
		if err != nil || len(rows) != 2 || rows[0].Fields["price"] != "10.00" || rows[1].Fields["price"] != "11.00" {
			b.t.Errorf("kesim: %+v %v", rows, err)
		}
		slice.Keys = slice.Keys[1:2]
		if rows, err := b.store.SliceLast(ctx, slice); err != nil || len(rows) != 0 {
			b.t.Errorf("faqat buzuq kalit: %+v %v", rows, err)
		}
	})
}

// Butun sonli resurs: har harakat int64'ga sig'adi, yig'indisi esa yöq. Jamlanma jim notögri son saqlamaydi - SQLite'da
// harakat rad etiladi (qoldiq özgarmaydi), PostgreSQL'da jamlanma aniq (numeric).
func TestTotals_IntegerOverflow(t *testing.T) {
	whole := strings.NewReplacer("type: decimal, precision: 18, scale: 3, non_negative: true", "type: int", "type: decimal, precision: 18, scale: 3", "type: int")
	onBothBasesOf(t, whole.Replace(keyRegister), whole.Replace(keyDocument), func(b keyBase) {
		const big = int64(9_000_000_000_000_000_000)
		row := func(kind, lot string, n int64) map[string]any {
			return map[string]any{"kind": kind, "item": keyItem, "lot": lot, "quantity": n}
		}
		read := func(lot string) (string, error) {
			key := storage.BalanceKey{Dims: map[string]any{"item": keyItem, "lot": lot, "at": nil}}
			got, err := b.store.BatchGetBalances(context.Background(), storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{key}})
			return got[key.Hash()].Resources["quantity"], err
		}
		_, pg := b.store.(*postgres.Engine)
		for lot, kind := range map[string]string{"up": "receipt", "down": "expense"} {
			sign := map[string]string{"up": "", "down": "-"}[lot]
			b.mustMove(row(kind, lot, big))
			_, err := b.move(row(kind, lot, big))
			got, readErr := read(lot)
			var ve *storage.ValueError
			switch {
			case pg:
				if err != nil || readErr != nil || got != sign+"18000000000000000000" {
					b.t.Errorf("%s: %q, ötkaziş: %v, öqiş: %v", lot, got, err, readErr)
				}
			case b.totals:
				if !errors.As(err, &ve) || readErr != nil || got != sign+"9000000000000000000" {
					b.t.Errorf("%s: %q, ötkaziş: %v, öqiş: %v", lot, got, err, readErr)
				}
			default: // jamlanmasiz: yig'indi öqişda hisoblanadi va jim notögri son emas, xato beradi
				if err != nil || !errors.As(readErr, &ve) {
					b.t.Errorf("%s: %q, ötkaziş: %v, öqiş: %v", lot, got, err, readErr)
				}
			}
		}
	})
}
