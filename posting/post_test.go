package posting

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// ---------------------------------------------------------------------------
// Test sxemasi: Catalog.Items, Register.Stock (item+warehouse o'lchovlari,
// quantity resursi), Document.Sale (rows tabel qismi, Stock'ga harakat
// yozadigan skript).
// ---------------------------------------------------------------------------

const saleScript = `
for row in rows {
    movements.Stock.add({movement_kind: "receipt", 
        item:      row.item,
        warehouse: row.warehouse,
        quantity:  decimal(row.qty).neg()
    })
}
`

// saleScriptWithCheck — prefetch.Stock'dagi (yagona kalit deb faraz qilingan)
// qoldiqni ko'rib, yetarli bo'lmasa ATAYLAB error() bilan rad etadi (qarang:
// doc.go, "Nega storage.ErrInsufficientStock bu paketda Go kodida
// TEKSHIRILMAYDI" — bu tekshiruv SKRIPTNING o'zida).
const saleScriptWithCheck = `
available := decimal("0")
for k, v in prefetch.Stock {
    available = decimal(v.quantity)
}
needed := decimal(rows[0].qty)
if available < needed {
    reject("qoldiq yetarli emas")
}
movements.Stock.add({movement_kind: "receipt", 
    item:      rows[0].item,
    warehouse: rows[0].warehouse,
    quantity:  needed.neg()
})
`

const twoRegisterScript = `
for row in rows {
    movements.Stock.add({movement_kind: "receipt", item: row.item, warehouse: row.warehouse, quantity: decimal(row.qty).neg()})
    movements.Reserved.add({movement_kind: "receipt", item: row.item, warehouse: row.warehouse, quantity: decimal(row.qty)})
}
`

func testSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	fsys := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n",
		)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\n" +
				"name: Stock\n" +
				"type: balance\n" +
				"dimensions:\n" +
				"  - name: item\n" +
				"    type: ref\n" +
				"    ref: Catalog.Items\n" +
				"  - name: warehouse\n" +
				"    type: string\n" +
				"    length: 50\n" +
				"lock_order: [item, warehouse]\n" +
				"resources:\n" +
				"  - name: quantity\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 3\n",
		)},
		"registers/reserved.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\n" +
				"name: Reserved\n" +
				"type: balance\n" +
				"dimensions:\n" +
				"  - name: item\n" +
				"    type: ref\n" +
				"    ref: Catalog.Items\n" +
				"  - name: warehouse\n" +
				"    type: string\n" +
				"    length: 50\n" +
				"lock_order: [item, warehouse]\n" +
				"resources:\n" +
				"  - name: quantity\n" +
				"    type: decimal\n" +
				"    precision: 18\n" +
				"    scale: 3\n",
		)},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\n" +
				"name: Sale\n" +
				"header:\n" +
				"  - name: customer\n" +
				"    type: string\n" +
				"    length: 100\n" +
				"tabular_sections:\n" +
				"  rows:\n" +
				"    - name: item\n" +
				"      type: ref\n" +
				"      ref: Catalog.Items\n" +
				"    - name: warehouse\n" +
				"      type: string\n" +
				"      length: 50\n" +
				"    - name: qty\n" +
				"      type: decimal\n" +
				"      precision: 18\n" +
				"      scale: 3\n" +
				"post_registers: [Stock, Reserved]\n" +
				"script_inline: |\n" +
				indentScript(saleScript),
		)},
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("test sxemasi yuklanmadi: %v", err)
	}
	return reg
}

// indentScript — YAML block-scalar (`|`) ichiga to'g'ri kiritish uchun
// (bo'sh boshi/oxiri kesilgan) skriptning har qatorini 4 bo'sh joy bilan
// chuqurlashtiradi.
func indentScript(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	out := ""
	for _, l := range lines {
		out += "    " + l + "\n"
	}
	return out
}

func testDocument(t *testing.T, reg *metadata.SchemaRegistry, script string) *metadata.DocumentDef {
	t.Helper()
	doc, ok := reg.Document("Sale")
	if !ok {
		t.Fatalf("Document.Sale topilmadi")
	}
	cp := *doc
	cp.TengoScript = script
	return &cp
}

// ---------------------------------------------------------------------------
// fakeStore / fakeTx — storage.Engine/storage.Tx'ning xotiradagi, Postgres'siz
// implementatsiyasi. Faqat posting orkestratsiyasi mantig'ini (retry, lock,
// micro-check, record shakllantirish) tekshirish uchun — real SQL/DDL
// bilan bog'liq narsalarni SINAMAYDI (ular storage/postgres'ning o'z
// integratsion testlari zimmasida).
// ---------------------------------------------------------------------------

type fakeStore struct {
	balances    map[string]map[string]storage.Balance // register -> hash -> Balance
	committed   map[string][]storage.Record           // table -> yozuvlar
	lockCalls   [][]storage.LockKey
	onLock      func() // Tx.Lock() chaqirilganda BIR MARTA (har chaqiriqda) ishga tushadi
	updateCalls []fakeUpdateCall
	docPosted   bool // Find hujjat jadvali uchun qaytaradigan "posted" (2026-09-14)
	docDeleted  bool // ... va "deleted" (o'chirish belgisi, 2026-09-18)
}

func (s *fakeStore) TimePrecision() time.Duration { return 0 }

// fakeUpdateCall — Tx.Update() chaqiruvini eslab qolish uchun (2026-09-05
// qarori: PostDocument muvaffaqiyatli Commit'dan OLDIN Document.posted=true
// deb belgilashi kerak — shu integratsiyani test qilish uchun kerak).
type fakeUpdateCall struct {
	Table         string
	ID            string
	Fields        map[string]any
	ExpectVersion int64
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		balances:  map[string]map[string]storage.Balance{},
		committed: map[string][]storage.Record{},
	}
}

func (s *fakeStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	return &fakeTx{store: s, pending: map[string][]storage.Record{}}, nil
}

func (s *fakeStore) Insert(ctx context.Context, rec storage.Record) error { return nil }

func (s *fakeStore) Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error {
	return storage.ErrAppendOnly
}

// Find — posting 0-qadamda hujjat holatini (posted/version) o'qiydi
// (2026-09-14): hujjat jadvali uchun version=1 va docPosted holatidagi
// yagona qator qaytariladi.
func (s *fakeStore) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	if len(q.Table) >= len("document_") && q.Table[:len("document_")] == "document_" {
		return []storage.Record{{Table: q.Table, ID: "doc-1", Fields: map[string]any{"posted": s.docPosted, "deleted": s.docDeleted, "version": int64(1)}}}, nil
	}
	return nil, nil
}

func (s *fakeStore) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	out := map[string]storage.Balance{}
	byHash := s.balances[q.Register]
	for _, k := range q.Keys {
		if b, ok := byHash[k.Hash()]; ok {
			out[k.Hash()] = b
		}
	}
	return out, nil
}

// BatchGetLedgerBalances — storage.Engine kontraktini qondirish uchun,
// lekin `posting` paketi ledger uchun prefetch/micro-check mexanizmini
// ATAYLAB ishlatmaydi (qarang: post.go, lockKeysForLedgers doc-izohi),
// shuning uchun bu metod bu testlarda hech qachon chaqirilmasligi kerak —
// chaqirilsa, bu kutilmagan yangi bog'liqlik degani, shuning uchun panic.
func (s *fakeStore) BatchGetLedgerBalances(ctx context.Context, q storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	panic("fakeStore.BatchGetLedgerBalances: posting paketi buni chaqirmasligi kerak edi")
}

func (s *fakeStore) Count(ctx context.Context, q storage.Query) (int64, error) {
	panic("posting Count'ni ishlatmasligi kerak")
}

func (s *fakeStore) ListBalances(ctx context.Context, q storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	panic("posting ListBalances'ni ishlatmasligi kerak")
}

func (s *fakeStore) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	panic("posting ListLedgerTurnover'ni ishlatmasligi kerak")
}

func (s *fakeStore) ListRegisterTurnover(ctx context.Context, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	panic("posting ListRegisterTurnover'ni ishlatmasligi kerak")
}

func (s *fakeStore) RunQuery(ctx context.Context, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	panic("posting RunQuery'ni ishlatmasligi kerak")
}

func (s *fakeStore) ListRegisterPeriodTurnover(ctx context.Context, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	panic("posting ListRegisterPeriodTurnover'ni ishlatmasligi kerak")
}

type fakeTx struct {
	store          *fakeStore
	pending        map[string][]storage.Record
	pendingUpdates []fakeUpdateCall
	done           bool
}

func (t *fakeTx) Lock(ctx context.Context, keys []storage.LockKey) error {
	t.store.lockCalls = append(t.store.lockCalls, keys)
	if t.store.onLock != nil {
		t.store.onLock()
	}
	return nil
}

func (t *fakeTx) BatchGetLedgerBalances(ctx context.Context, q storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	return t.store.BatchGetLedgerBalances(ctx, q)
}

func (t *fakeTx) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	return t.store.ListLedgerTurnover(ctx, q)
}

func (t *fakeTx) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	return t.store.BatchGetBalances(ctx, q)
}

func (t *fakeTx) FirstNegative(ctx context.Context, q storage.NegativeQuery) (map[string]storage.Balance, error) {
	panic("fakeTx.FirstNegative: bu testlarda ogohlantiriş söralmaydi")
}

func (t *fakeTx) ListBalances(ctx context.Context, q storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	return t.store.ListBalances(ctx, q)
}

func (t *fakeTx) BulkInsert(ctx context.Context, table string, recs []storage.Record) error {
	t.pending[table] = append(t.pending[table], recs...)
	return nil
}

// Update — storage.Tx kontraktini qondiradi (2026-09-05 qo'shildi). Haqiqiy
// PostgreSQL semantikasini simulyatsiya qilmaydi (versiya tekshiruvi yo'q) —
// faqat chaqiruvni Commit'gacha "pending" sifatida eslab qoladi, keyin
// fakeStore.updateCalls'ga ko'chiradi (BulkInsert'dagi pending/committed
// naqshiga mos).
func (t *fakeTx) Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error {
	t.pendingUpdates = append(t.pendingUpdates, fakeUpdateCall{Table: table, ID: id, Fields: fields, ExpectVersion: expectVersion})
	return nil
}

// DeleteWhere — storage.Tx kontraktini qondiradi (2026-09-05 qo'shildi).
// `posting` paketining o'zi buni ishlatmaydi (Unpost — `document` paketida) —
// shunchaki interfeysni qondirish uchun no-op.
func (t *fakeTx) DeleteWhere(ctx context.Context, table string, where []storage.Condition) (int64, error) {
	return 0, nil
}

// HasLaterMovement — storage.Tx kontraktini qondiradi (2026-09-05 qo'shildi).
// `posting` paketining o'zi buni ishlatmaydi — no-op, hammasi "false".
func (t *fakeTx) HasLaterMovement(ctx context.Context, checks []storage.LaterMovementCheck) ([]storage.LaterMovement, error) {
	return make([]storage.LaterMovement, len(checks)), nil
}

// HasLaterLedgerEntry — storage.Tx kontraktini qondiradi (Bosqich B,
// 2026-09-05 qo'shildi). `posting`ning o'zi (Post() ichida) buni
// ishlatmaydi — Unpost xavfsizlik tekshiruvi `document` paketiga tegishli —
// no-op, hammasi "false".
func (t *fakeTx) HasLaterLedgerEntry(ctx context.Context, checks []storage.LaterLedgerEntryCheck) ([]storage.LaterMovement, error) {
	return make([]storage.LaterMovement, len(checks)), nil
}

// NextNumber — storage.Tx kontraktini qondiradi, lekin `posting` hujjat
// YARATMAYDI (raqam document.Create'da beriladi) — chaqirilsa bu kutilmagan
// yangi bog'liqlik, shuning uchun BatchGetLedgerBalances bilan bir xil
// intizom: panic.
func (t *fakeTx) NextNumber(ctx context.Context, docType, periodKey string) (int64, error) {
	panic("fakeTx.NextNumber: posting paketi hujjat raqamini ajratmasligi kerak edi")
}

func (t *fakeTx) Commit(ctx context.Context) error {
	if t.done {
		return errors.New("fakeTx: allaqachon tugatilgan")
	}
	for table, recs := range t.pending {
		t.store.committed[table] = append(t.store.committed[table], recs...)
	}
	t.store.updateCalls = append(t.store.updateCalls, t.pendingUpdates...)
	t.done = true
	return nil
}

func (t *fakeTx) Rollback(ctx context.Context) error {
	t.done = true
	return nil
}

// setBalance — test qulayligi uchun: berilgan registr+o'lchovlar uchun
// joriy qoldiqni to'g'ridan-to'g'ri o'rnatadi (haqiqiy Insert/BulkInsert
// orqali emas — bu fayl faqat orkestratsiya mantig'ini sinaydi).
func (s *fakeStore) setBalance(register string, dims map[string]any, resources map[string]string) {
	if s.balances[register] == nil {
		s.balances[register] = map[string]storage.Balance{}
	}
	key := storage.BalanceKey{Dims: dims}
	s.balances[register][key.Hash()] = storage.Balance{Resources: resources}
}

// countingEngine — businesslogic.Engine'ni o'raydi, Run() necha marta
// chaqirilganini sanaydi (Smart Retry / "script xatosi retry qilinmaydi"
// da'volarini tekshirish uchun).
type countingEngine struct {
	inner businesslogic.Engine
	calls int
}

func (e *countingEngine) Run(reg *metadata.SchemaRegistry, script string, ctx businesslogic.ScriptContext) (*businesslogic.RunResult, error) {
	e.calls++
	return e.inner.Run(reg, script, ctx)
}

// RunFill — posting "asosida kiritish"ni ishlatmaydi; chaqirilsa bu kutilmagan
// yangi bog'liqlik degani (fakeStore'dagi panic stub'lar bilan bir xil sabab).
func (e *countingEngine) RunFill(reg *metadata.SchemaRegistry, script string, ctx businesslogic.FillContext) (*businesslogic.FillResult, error) {
	panic("posting: RunFill chaqirilmasligi kerak")
}

func newCountingEngine() *countingEngine {
	return &countingEngine{inner: businesslogic.NewTengoEngine()}
}

// ---------------------------------------------------------------------------
// Happy path
// ---------------------------------------------------------------------------

func TestPost_HappyPath_NoPrefetch(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScript)
	store := newFakeStore()
	engine := newCountingEngine()

	in := Input{
		Document:   doc,
		DocumentID: "doc-1",
		Period:     time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC),
		Sections: map[string][]map[string]interface{}{
			"rows": {
				{"item": "item-1", "warehouse": "wh-1", "qty": "3.5"},
			},
		},
	}

	res, err := Post(context.Background(), reg, store, engine, in)
	if err != nil {
		t.Fatalf("Post xato qaytardi: %v", err)
	}
	if res.Attempts != 1 {
		t.Fatalf("Attempts = %d, kutilgan 1", res.Attempts)
	}
	if len(res.Movements) != 1 {
		t.Fatalf("Movements soni = %d, kutilgan 1", len(res.Movements))
	}
	if engine.calls != 1 {
		t.Fatalf("engine.Run %d marta chaqirildi, kutilgan 1", engine.calls)
	}

	table := postgres.RegisterTable("Stock")
	recs := store.committed[table]
	if len(recs) != 1 {
		t.Fatalf("committed[%q] uzunligi = %d, kutilgan 1", table, len(recs))
	}
	rec := recs[0]
	if rec.ID == "" {
		t.Fatalf("Record.ID bo'sh bo'lmasligi kerak (UUIDv7)")
	}
	if rec.Fields["recorder_id"] != "doc-1" {
		t.Fatalf("recorder_id = %v, kutilgan doc-1", rec.Fields["recorder_id"])
	}
	if rec.Fields["recorder_type"] != "Sale" {
		t.Fatalf("recorder_type = %v, kutilgan Sale", rec.Fields["recorder_type"])
	}
	if rec.Fields["line_no"] != int64(1) {
		t.Fatalf("line_no = %v, kutilgan 1", rec.Fields["line_no"])
	}
	if rec.Fields["quantity"] != "-3.5" {
		t.Fatalf("quantity = %v, kutilgan -3.5", rec.Fields["quantity"])
	}
	if p, ok := rec.Fields["period"].(time.Time); !ok || !p.Equal(in.Period) {
		t.Fatalf("period = %v, kutilgan %v", rec.Fields["period"], in.Period)
	}

	// 2026-09-05 qarori: Movement'lar bilan BIR XIL tranzaksiyada, Commit'dan
	// OLDIN, hujjatning o'zi "posted=true" deb belgilanishi SHART (qarang:
	// ROADMAP.md §2.1, band 3 — avval "ЕТИШМАЙДИГАН боғлаш" deb topilgan).
	if len(store.updateCalls) != 1 {
		t.Fatalf("Tx.Update chaqiruvlari soni = %d, kutilgan 1 (posted=true)", len(store.updateCalls))
	}
	upd := store.updateCalls[0]
	if upd.Table != postgres.DocumentTable("Sale") {
		t.Errorf("Update table = %q, kutilgan %q", upd.Table, postgres.DocumentTable("Sale"))
	}
	if upd.ID != "doc-1" {
		t.Errorf("Update id = %q, kutilgan doc-1", upd.ID)
	}
	if upd.Fields["posted"] != true {
		t.Errorf("Update fields[posted] = %v, kutilgan true", upd.Fields["posted"])
	}
}

func TestPost_MultipleRegisters_LineNoPerRegister(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, twoRegisterScript)
	store := newFakeStore()
	engine := newCountingEngine()

	in := Input{
		Document:   doc,
		DocumentID: "doc-2",
		Period:     time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC),
		Sections: map[string][]map[string]interface{}{
			"rows": {
				{"item": "item-1", "warehouse": "wh-1", "qty": "1"},
				{"item": "item-2", "warehouse": "wh-1", "qty": "2"},
			},
		},
	}

	res, err := Post(context.Background(), reg, store, engine, in)
	if err != nil {
		t.Fatalf("Post xato qaytardi: %v", err)
	}
	if len(res.Movements) != 4 {
		t.Fatalf("Movements soni = %d, kutilgan 4", len(res.Movements))
	}

	for _, regName := range []string{"Stock", "Reserved"} {
		table := postgres.RegisterTable(regName)
		recs := store.committed[table]
		if len(recs) != 2 {
			t.Fatalf("committed[%q] uzunligi = %d, kutilgan 2", table, len(recs))
		}
		seen := map[int64]bool{}
		for _, r := range recs {
			seen[r.Fields["line_no"].(int64)] = true
		}
		if !seen[1] || !seen[2] {
			t.Fatalf("registr %q uchun line_no {1,2} kutilgan edi, olindi: %v", regName, seen)
		}
	}
}

// ---------------------------------------------------------------------------
// Prefetch + micro-check
// ---------------------------------------------------------------------------

func TestPost_PrefetchAndMicroCheck_Success(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScriptWithCheck)
	store := newFakeStore()
	dims := map[string]any{"item": "item-1", "warehouse": "wh-1"}
	store.setBalance("Stock", dims, map[string]string{"quantity": "10"})
	engine := newCountingEngine()

	in := Input{
		Document:   doc,
		DocumentID: "doc-3",
		Period:     time.Now(),
		Sections: map[string][]map[string]interface{}{
			"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": "4"}},
		},
		Prefetch: []storage.BalanceQuery{
			{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{{Dims: dims}}},
		},
	}

	res, err := Post(context.Background(), reg, store, engine, in)
	if err != nil {
		t.Fatalf("Post xato qaytardi: %v", err)
	}
	if res.Attempts != 1 {
		t.Fatalf("Attempts = %d, kutilgan 1", res.Attempts)
	}
	if len(store.lockCalls) != 1 || len(store.lockCalls[0]) != 1 {
		t.Fatalf("Lock() 1 marta, 1 ta kalit bilan chaqirilishi kutilgan edi: %v", store.lockCalls)
	}
}

func TestPost_PrefetchInsufficient_ScriptRejects_NotRetried(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScriptWithCheck)
	store := newFakeStore()
	dims := map[string]any{"item": "item-1", "warehouse": "wh-1"}
	store.setBalance("Stock", dims, map[string]string{"quantity": "1"}) // yetarli emas
	engine := newCountingEngine()

	in := Input{
		Document:   doc,
		DocumentID: "doc-4",
		Period:     time.Now(),
		Sections: map[string][]map[string]interface{}{
			"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": "4"}},
		},
		Prefetch: []storage.BalanceQuery{
			{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{{Dims: dims}}},
		},
	}

	_, err := Post(context.Background(), reg, store, engine, in)
	if err == nil {
		t.Fatalf("xato kutilgan edi (yetarli emas), lekin Post muvaffaqiyatli qaytdi")
	}
	if engine.calls != 1 {
		t.Fatalf("engine.Run %d marta chaqirildi, kutilgan 1 (business xato RETRY qilinmasligi kerak)", engine.calls)
	}
	if len(store.lockCalls) != 0 {
		t.Fatalf("Lock() umuman chaqirilmasligi kerak edi (skript BeginTx'dan OLDIN muvaffaqiyatsiz tugadi), lekin %d marta chaqirildi", len(store.lockCalls))
	}
	if len(store.committed) != 0 {
		t.Fatalf("hech narsa Commit qilinmasligi kerak edi, lekin: %v", store.committed)
	}
}

// ---------------------------------------------------------------------------
// Smart Retry
// ---------------------------------------------------------------------------

func TestPost_SmartRetry_StaleBalance_RetriesAndSucceeds(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScriptWithCheck)
	store := newFakeStore()
	dims := map[string]any{"item": "item-1", "warehouse": "wh-1"}
	store.setBalance("Stock", dims, map[string]string{"quantity": "10"})

	// Lock() BIRINCHI marta chaqirilganda (ya'ni birinchi urinishning
	// micro-check bosqichida) boshqa "parallel tranzaksiya" qoldiqni
	// o'zgartirgandek qilib ko'rsatamiz — bu prefetchSnapshot (Lock'dan OLDIN
	// o'qilgan) bilan mos kelmay qoladi, demak Smart Retry ishga tushishi
	// kerak. Ikkinchi urinishda mutatsiya QAYTA bo'lmaydi — barqarorlashadi.
	mutated := false
	store.onLock = func() {
		if !mutated {
			store.setBalance("Stock", dims, map[string]string{"quantity": "3"})
			mutated = true
		}
	}
	engine := newCountingEngine()

	in := Input{
		Document:   doc,
		DocumentID: "doc-5",
		Period:     time.Now(),
		Sections: map[string][]map[string]interface{}{
			"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": "3"}},
		},
		Prefetch: []storage.BalanceQuery{
			{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{{Dims: dims}}},
		},
	}

	res, err := Post(context.Background(), reg, store, engine, in)
	if err != nil {
		t.Fatalf("Post xato qaytardi: %v", err)
	}
	if res.Attempts != 2 {
		t.Fatalf("Attempts = %d, kutilgan 2 (1-marta eskirgan holat, 2-marta muvaffaqiyat)", res.Attempts)
	}
	if engine.calls != 2 {
		t.Fatalf("engine.Run %d marta chaqirildi, kutilgan 2", engine.calls)
	}
	table := postgres.RegisterTable("Stock")
	if len(store.committed[table]) != 1 {
		t.Fatalf("faqat BITTA muvaffaqiyatli urinish natijasi Commit qilinishi kerak, olindi: %d", len(store.committed[table]))
	}
}

func TestPost_SmartRetry_ExhaustsMaxAttempts(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScriptWithCheck)
	store := newFakeStore()
	dims := map[string]any{"item": "item-1", "warehouse": "wh-1"}
	store.setBalance("Stock", dims, map[string]string{"quantity": "10"})

	mutation := 0
	store.onLock = func() {
		// HAR safar (doimiy raqobat) qoldiqni BOSHQA qiymatga o'zgartiramiz —
		// hech qachon barqarorlashmaydi (bir xil qiymatga qaytarish
		// micro-check'ni "o'zgarmadi" deb noto'g'ri xulosaga olib kelardi).
		mutation++
		store.setBalance("Stock", dims, map[string]string{"quantity": fmt.Sprintf("%d", 10+mutation)})
	}
	engine := newCountingEngine()

	in := Input{
		Document:    doc,
		DocumentID:  "doc-6",
		Period:      time.Now(),
		MaxAttempts: 3,
		Sections: map[string][]map[string]interface{}{
			"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": "3"}},
		},
		Prefetch: []storage.BalanceQuery{
			{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{{Dims: dims}}},
		},
	}

	_, err := Post(context.Background(), reg, store, engine, in)
	if err == nil {
		t.Fatalf("xato kutilgan edi (Smart Retry chegarasi), lekin Post muvaffaqiyatli qaytdi")
	}
	if !errors.Is(err, storage.ErrStaleState) {
		t.Fatalf("xato storage.ErrStaleState'ni o'rashi kerak edi: %v", err)
	}
	if engine.calls != 3 {
		t.Fatalf("engine.Run %d marta chaqirildi, kutilgan 3 (MaxAttempts)", engine.calls)
	}
	if len(store.committed) != 0 {
		t.Fatalf("hech narsa Commit qilinmasligi kerak edi, lekin: %v", store.committed)
	}
}

// ---------------------------------------------------------------------------
// validateInput
// ---------------------------------------------------------------------------

func TestPost_ValidateInput(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScript)
	validPeriod := time.Now()

	cases := []struct {
		name string
		reg  *metadata.SchemaRegistry
		in   Input
	}{
		{"nil reg", nil, Input{Document: doc, DocumentID: "x", Period: validPeriod}},
		{"nil Document", reg, Input{DocumentID: "x", Period: validPeriod}},
		{"bo'sh DocumentID", reg, Input{Document: doc, Period: validPeriod}},
		{"nol Period", reg, Input{Document: doc, DocumentID: "x"}},
		{"noma'lum Prefetch registri", reg, Input{
			Document: doc, DocumentID: "x", Period: validPeriod,
			Prefetch: []storage.BalanceQuery{{Register: "YoqRegistr"}},
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			engine := newCountingEngine()
			_, err := Post(context.Background(), tc.reg, store, engine, tc.in)
			if err == nil {
				t.Fatalf("xato kutilgan edi")
			}
			if engine.calls != 0 {
				t.Fatalf("validatsiya muvaffaqiyatsiz bo'lganda engine.Run UMUMAN chaqirilmasligi kerak, chaqirildi %d marta", engine.calls)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// lockKeysFor
// ---------------------------------------------------------------------------

func TestLockKeysFor_UnknownRegister(t *testing.T) {
	reg := testSchema(t)
	_, err := lockKeysFor(reg, storage.KeysOf(nil), []businesslogic.Movement{{Register: "YoqRegistr", Fields: map[string]interface{}{}}})
	if err == nil {
		t.Fatalf("xato kutilgan edi (noma'lum registr)")
	}
}

func TestLockKeysFor_MissingDimension(t *testing.T) {
	reg := testSchema(t)
	_, err := lockKeysFor(reg, storage.KeysOf(nil), []businesslogic.Movement{{
		Register: "Stock",
		Fields:   map[string]interface{}{"item": "item-1"}, // "warehouse" yetishmayapti
	}})
	if err == nil {
		t.Fatalf("xato kutilgan edi (o'lchov yetishmayapti)")
	}
}

func TestLockKeysFor_Valid(t *testing.T) {
	reg := testSchema(t)
	keys, err := lockKeysFor(reg, storage.KeysOf(nil), []businesslogic.Movement{{
		Register: "Stock",
		Fields:   map[string]interface{}{"item": "item-1", "warehouse": "wh-1", "quantity": "5"},
	}})
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err)
	}
	if len(keys) != 1 || keys[0].Register != "Stock" {
		t.Fatalf("kutilmagan natija: %+v", keys)
	}
	if keys[0].Key.Dims["item"] != "item-1" || keys[0].Key.Dims["warehouse"] != "wh-1" {
		t.Fatalf("kutilmagan dims: %+v", keys[0].Key.Dims)
	}
	if _, ok := keys[0].Key.Dims["quantity"]; ok {
		t.Fatalf("quantity (resurs) LockKey.Dims'da bo'lmasligi kerak edi")
	}
}

// ---------------------------------------------------------------------------
// balancesEqual / balancesToScriptValue
// ---------------------------------------------------------------------------

func TestBalancesEqual(t *testing.T) {
	a := map[string]storage.Balance{"k1": {Resources: map[string]string{"quantity": "5"}}}
	b := map[string]storage.Balance{"k1": {Resources: map[string]string{"quantity": "5"}}}
	if !balancesEqual(a, b) {
		t.Fatalf("bir xil xaritalar teng emas deb topildi")
	}

	c := map[string]storage.Balance{"k1": {Resources: map[string]string{"quantity": "6"}}}
	if balancesEqual(a, c) {
		t.Fatalf("boshqa qiymat teng deb topildi")
	}

	d := map[string]storage.Balance{"k2": {Resources: map[string]string{"quantity": "5"}}}
	if balancesEqual(a, d) {
		t.Fatalf("boshqa kalit teng deb topildi")
	}

	e := map[string]storage.Balance{}
	if balancesEqual(a, e) {
		t.Fatalf("turli uzunlikdagi xaritalar teng deb topildi")
	}
}

func TestBalancesToScriptValue(t *testing.T) {
	bal := map[string]storage.Balance{"k1": {Resources: map[string]string{"quantity": "5"}}}
	out := balancesToScriptValue(bal)
	inner, ok := out["k1"].(map[string]interface{})
	if !ok {
		t.Fatalf("k1 map[string]interface{} bo'lishi kerak edi, olindi: %T", out["k1"])
	}
	if inner["quantity"] != "5" {
		t.Fatalf("quantity = %v, kutilgan \"5\"", inner["quantity"])
	}
}

// ---------------------------------------------------------------------------
// PostDocument (qulaylik wrapper'i)
// ---------------------------------------------------------------------------

func TestPostDocument_ConvenienceWrapper(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScript)
	store := newFakeStore()

	in := Input{
		Document:   doc,
		DocumentID: "doc-7",
		Period:     time.Now(),
		Sections: map[string][]map[string]interface{}{
			"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": "1"}},
		},
	}

	res, err := PostDocument(context.Background(), reg, store, in)
	if err != nil {
		t.Fatalf("PostDocument xato qaytardi: %v", err)
	}
	if len(res.Movements) != 1 {
		t.Fatalf("Movements soni = %d, kutilgan 1", len(res.Movements))
	}
}
