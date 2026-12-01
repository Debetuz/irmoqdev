// Package benchdata — registr/buxgalteriya qoldiqlari uchun ishlash (tezlik)
// o'lchovi: sun'iy ma'lumot generatori va ikkala backend uchun UMUMIY
// benchmark to'plami (OneBase'dagi Go-mikrobenchmark yondashuvi: `go test
// -bench`, faqat so'ralganda ishlaydi, oddiy testlarga ta'sir qilmaydi).
//
// Ma'lumot storage.Engine interfeysi orqali yoziladi — Postgres ham, SQLite ham
// bir xil kod bilan. Har benchmark IKKI variantda o'lchanadi: "plain" (jamlanma
// yuritilmaydi — qoldiq provodkalardan "lyotda" hisoblanadi) va "totals"
// (ConfigureTotals yoqilgan). Natijalar `go test -bench` chiqishida ko'rinadi.
package benchdata

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// Names — backend'ning jadval nomlari (ikkala backend'da bir xil konvensiya,
// lekin paketlar bir-birini import qilmaydi, shuning uchun tashqaridan beriladi).
type Names struct {
	Warehouses, Items, Stock, Chart, Ledger string
}

// Dataset — generatsiya qilingan ma'lumot tavsifi.
type Dataset struct {
	Rows             int // registr harakatlari soni (provodkalar soni ham shuncha)
	Warehouses       []string
	Items            []string
	Cash, Recv, Inc  string // hisob ID'lari (Kassa, Debitorlar — "issiq", Daromad)
	Start, End       time.Time
	CounterpartyKeys int
}

const (
	warehouseCount = 10
	itemCount      = 1000
	counterparties = 500
	batchSize      = 5000
	spanSeconds    = 2 * 365 * 24 * 3600 // 2 yil
)

var baseTime = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

func at(n, total int) time.Time {
	return baseTime.Add(time.Duration(int64(n)*spanSeconds/int64(total)) * time.Second)
}

// Generate — kataloglar, hisoblar va `rows` ta registr harakati + `rows` ta
// provodka yozadi (2 yil bo'yicha tekis). Jamlanma YURITILMAYDI: e — jamlanmasiz
// Engine bo'lishi kerak (keyin RebuildTotals bilan quriladi).
func Generate(ctx context.Context, e storage.Engine, n Names, rows int) (Dataset, error) {
	ds := Dataset{Rows: rows, Start: baseTime, End: baseTime.Add(spanSeconds * time.Second), CounterpartyKeys: counterparties}
	for i := 0; i < warehouseCount; i++ {
		id := uuid.NewString()
		if err := e.Insert(ctx, storage.Record{Table: n.Warehouses, ID: id, Fields: map[string]any{"code": fmt.Sprintf("W%d", i), "title": fmt.Sprintf("Ombor %d", i)}}); err != nil {
			return ds, fmt.Errorf("ombor: %w", err)
		}
		ds.Warehouses = append(ds.Warehouses, id)
	}
	for i := 0; i < itemCount; i++ {
		id := uuid.NewString()
		if err := e.Insert(ctx, storage.Record{Table: n.Items, ID: id, Fields: map[string]any{"code": fmt.Sprintf("P%d", i), "title": fmt.Sprintf("Tovar %d", i)}}); err != nil {
			return ds, fmt.Errorf("tovar: %w", err)
		}
		ds.Items = append(ds.Items, id)
	}
	acc := func(name, code string) (string, error) {
		id := uuid.NewString()
		err := e.Insert(ctx, storage.Record{Table: n.Chart, ID: id, Fields: map[string]any{"name": name, "code": code, "title": name, "is_group": false, "is_active": true, "parent_id": nil}})
		return id, err
	}
	var err error
	if ds.Cash, err = acc("acc_cash", "50"); err != nil {
		return ds, err
	}
	if ds.Recv, err = acc("acc_recv", "62"); err != nil {
		return ds, err
	}
	if ds.Inc, err = acc("acc_income", "90"); err != nil {
		return ds, err
	}

	flush := func(table string, recs []storage.Record) error {
		if len(recs) == 0 {
			return nil
		}
		tx, err := e.BeginTx(ctx)
		if err != nil {
			return err
		}
		if err := tx.BulkInsert(ctx, table, recs); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		return tx.Commit(ctx)
	}

	// Registr harakatlari: 10 ta ombor x 1000 tovar = 10 000 kalit, har kalitda ~rows/10000 harakat.
	var batch []storage.Record
	var doc string
	for i := 0; i < rows; i++ {
		if i%10 == 0 {
			doc = uuid.NewString()
		}
		kind, qty := "receipt", (i%17)+1
		if i%3 == 0 {
			kind = "expense"
		}
		batch = append(batch, storage.Record{Table: n.Stock, ID: uuid.NewString(), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "GoodsReceipt", "line_no": int64(i % 10), "period": at(i, rows),
			"warehouse": ds.Warehouses[i%warehouseCount], "product": ds.Items[(i/10)%itemCount],
			"movement_kind": kind, "quantity": fmt.Sprintf("%d.000", qty), "amount": fmt.Sprintf("%d.00", qty*100),
		}})
		if len(batch) == batchSize {
			if err := flush(n.Stock, batch); err != nil {
				return ds, fmt.Errorf("registr harakatlari: %w", err)
			}
			batch = batch[:0]
		}
	}
	if err := flush(n.Stock, batch); err != nil {
		return ds, err
	}

	// Provodkalar: "Debitorlar" (62) har provodkada qatnashadi — ataylab "issiq" hisob;
	// subconto — 500 ta kontragent.
	batch = batch[:0]
	for i := 0; i < rows; i++ {
		if i%4 == 0 {
			doc = uuid.NewString()
		}
		sub := fmt.Sprintf(`{"Counterparties":"c%d"}`, i%counterparties)
		dt, ct, sdt, sct := ds.Recv, ds.Inc, sub, `{}` // sotuv: Dt 62 / Kt 90
		if i%2 == 1 {
			dt, ct, sdt, sct = ds.Cash, ds.Recv, `{}`, sub // to'lov: Dt 50 / Kt 62
		}
		batch = append(batch, storage.Record{Table: n.Ledger, ID: uuid.NewString(), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "Sale", "line_no": int64(i % 4), "period": at(i, rows),
			"debit_account": dt, "credit_account": ct, "subconto_dt": sdt, "subconto_ct": sct,
			"amount": fmt.Sprintf("%d.%02d", (i%9000)+1, i%100),
		}})
		if len(batch) == batchSize {
			if err := flush(n.Ledger, batch); err != nil {
				return ds, fmt.Errorf("provodkalar: %w", err)
			}
			batch = batch[:0]
		}
	}
	return ds, flush(n.Ledger, batch)
}

// Run — o'lchov to'plami: har senariy "plain" va "totals" variantida.
func Run(b *testing.B, plain, totals storage.Engine, n Names, ds Dataset) {
	ctx := context.Background()
	mid := ds.Start.Add(spanSeconds / 2 * time.Second)
	monthFrom := time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)
	monthTo := time.Date(2025, 9, 30, 23, 59, 59, 0, time.UTC)
	key := storage.BalanceKey{Dims: map[string]any{"warehouse": ds.Warehouses[3], "product": ds.Items[42]}}
	res := []string{"quantity", "amount"}
	dims := []string{"warehouse", "product"}

	variants := []struct {
		name string
		e    storage.Engine
	}{{"plain", plain}, {"totals", totals}}
	scenario := func(name string, fn func(b *testing.B, e storage.Engine)) {
		for _, v := range variants {
			v := v
			b.Run(name+"/"+v.name, func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()
				fn(b, v.e)
			})
		}
	}
	must := func(b *testing.B, err error) {
		b.Helper()
		if err != nil {
			b.Fatal(err)
		}
	}

	scenario("Register_Balance_OneKey", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: res, Keys: []storage.BalanceKey{key}})
			must(b, err)
		}
	})
	scenario("Register_Balance_OneKey_AsOf", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: res, Keys: []storage.BalanceKey{key}, AsOf: &mid})
			must(b, err)
		}
	})
	scenario("Register_ListBalances_Page50", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: dims, Resources: res, Limit: 50})
			must(b, err)
		}
	})
	scenario("Register_ListBalances_Page50_AsOf", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: dims, Resources: res, Limit: 50, AsOf: &mid})
			must(b, err)
		}
	})
	scenario("Register_ListBalances_FilterWarehouse", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: dims, Resources: res, Limit: 50, Filter: map[string]any{"warehouse": ds.Warehouses[3]}})
			must(b, err)
		}
	})
	scenario("Register_Balance_Filter_SecondDim", func(b *testing.B, e storage.Engine) {
		// Ikkinchi o'lchov bo'yicha filtr — PK/indeks prefiksiga tushmaydi (tahlil hujjati 4-band).
		for i := 0; i < b.N; i++ {
			_, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: dims, Resources: res, Limit: 50, Filter: map[string]any{"product": ds.Items[42]}})
			must(b, err)
		}
	})
	scenario("Register_Turnover_Month_Page50", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{
				Register: "Stock", Dimensions: dims, Resources: res, From: &monthFrom, To: &monthTo, HideZero: true, Limit: 50,
			})
			must(b, err)
		}
	})
	scenario("Register_Turnover_OneKey_Month", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{
				Register: "Stock", Dimensions: dims, Resources: res, From: &monthFrom, To: &monthTo,
				Filter: map[string]any{"warehouse": ds.Warehouses[3], "product": ds.Items[42]},
			})
			must(b, err)
		}
	})
	scenario("Register_Post_10rows", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			doc := uuid.NewString()
			recs := make([]storage.Record, 10)
			for j := range recs {
				recs[j] = storage.Record{Table: n.Stock, ID: uuid.NewString(), Fields: map[string]any{
					"recorder_id": doc, "recorder_type": "GoodsReceipt", "line_no": int64(j), "period": ds.End,
					"warehouse": ds.Warehouses[j%warehouseCount], "product": ds.Items[(i*10+j)%itemCount],
					"movement_kind": "receipt", "quantity": "1.000", "amount": "100.00",
				}}
			}
			tx, err := e.BeginTx(ctx)
			must(b, err)
			must(b, tx.BulkInsert(ctx, n.Stock, recs))
			must(b, tx.Commit(ctx))
			b.StopTimer() // tozalash o'lchovga kirmaydi: hajm o'zgarmasin
			tx, err = e.BeginTx(ctx)
			must(b, err)
			_, err = tx.DeleteWhere(ctx, n.Stock, []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: doc}})
			must(b, err)
			must(b, tx.Commit(ctx))
			b.StartTimer()
		}
	})

	scenario("Ledger_Balance_HotAccount", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{ds.Recv}})
			must(b, err)
		}
	})
	scenario("Ledger_Balance_HotAccount_AsOf", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{ds.Recv}, AsOf: &mid})
			must(b, err)
		}
	})
	scenario("Ledger_Turnover_HotAccount_BySubconto_Month", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{
				Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{ds.Recv},
				SubcontoBy: []string{"Counterparties"}, From: &monthFrom, To: &monthTo, HideZero: true, Limit: 50,
			})
			must(b, err)
		}
	})
	scenario("Ledger_Turnover_AllAccounts_Page50", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			_, err := e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{
				Ledger: "JournalEntry", Resources: []string{"amount"}, From: &monthFrom, To: &monthTo, Limit: 50,
			})
			must(b, err)
		}
	})
	scenario("Ledger_Post_10entries", func(b *testing.B, e storage.Engine) {
		for i := 0; i < b.N; i++ {
			doc := uuid.NewString()
			recs := make([]storage.Record, 10)
			for j := range recs {
				sub := fmt.Sprintf(`{"Counterparties":"c%d"}`, (i*10+j)%counterparties)
				recs[j] = storage.Record{Table: n.Ledger, ID: uuid.NewString(), Fields: map[string]any{
					"recorder_id": doc, "recorder_type": "Sale", "line_no": int64(j), "period": ds.End,
					"debit_account": ds.Recv, "credit_account": ds.Inc, "subconto_dt": sub, "subconto_ct": `{}`, "amount": "100.00",
				}}
			}
			tx, err := e.BeginTx(ctx)
			must(b, err)
			must(b, tx.BulkInsert(ctx, n.Ledger, recs))
			must(b, tx.Commit(ctx))
			b.StopTimer()
			tx, err = e.BeginTx(ctx)
			must(b, err)
			_, err = tx.DeleteWhere(ctx, n.Ledger, []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: doc}})
			must(b, err)
			must(b, tx.Commit(ctx))
			b.StartTimer()
		}
	})
}
