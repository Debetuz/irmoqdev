package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Dastur hujjatni yaratib, darhol ötkazadigan amallar: oraliqda aloqa uzilsa hujjat qoralamada qolmaydi (tekşiruv, 7-topilma).

// cancelAfterCreate - birinçi doc hujjati yaratilib, ötkaziş uçun öqilayotganda uziladigan kontekst.
func (e *repostEnv) cancelAfterCreate(doc string) context.Context {
	ctx, cancel := context.WithCancel(e.t.Context())
	real, table := e.srv.Store, postgres.DocumentTable(doc)
	es := &earlyStore{Engine: real, SettingsStore: real.(storage.SettingsStore)}
	es.before = func(tbl string) {
		if tbl != table {
			return
		}
		if recs, err := real.Find(context.Background(), storage.Query{Table: table}); err != nil || len(recs) == 0 {
			return
		}
		es.before = nil
		cancel()
	}
	e.srv.Store = es
	e.t.Cleanup(cancel)
	return ctx
}

// all - bazadagi hamma doc hujjati: "posted" qiymatlari.
func (e *repostEnv) all(doc string) (posted []bool) {
	e.t.Helper()
	recs, err := e.srv.Store.Find(e.t.Context(), storage.Query{Table: postgres.DocumentTable(doc)})
	if err != nil {
		e.t.Fatal(err)
	}
	for _, r := range recs {
		posted = append(posted, r.Fields["posted"] == true)
	}
	return posted
}

func TestCreatePost_Processor(t *testing.T) {
	onRepostBases(t, func(t *testing.T, e *repostEnv) {
		e.doc("Receipt", "5", "2026-01-02T09:00:00Z", true)
		run := func(ctx context.Context) *httptest.ResponseRecorder {
			return e.direct(ctx, "POST", "processors/MakeSale/run", map[string]any{"params": map[string]any{"item": e.item}})
		}
		// Yoziş boşlanmasdan uzilsa heç narsa yaratilmaydi.
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		if run(gone); len(e.all("Sale")) != 0 {
			t.Fatalf("uzilgan sörov hujjat yaratdi: %v", e.all("Sale"))
		}
		ctx := e.cancelAfterCreate("Sale")
		rec := run(ctx)
		if ctx.Err() == nil {
			t.Fatal("aloqa uzilmadi - test eskirgan")
		}
		if got := fmt.Sprint(e.all("Sale")); got != "[true]" {
			t.Errorf("işlov yaratgan hujjat ötkazilganmi: %s, kutilgan [true]; javob %d %s", got, rec.Code, rec.Body)
		}
	})
}

func TestCreatePost_OneCSync(t *testing.T) {
	for name, open := range map[string]func(*testing.T, func(*Server)) *httptest.Server{"SQLite": testServerSQLiteSavdoWith, "PostgreSQL": testServerPostgresSavdoWith} {
		t.Run(name, func(t *testing.T) {
			e := &repostEnv{t: t}
			e.ts = open(t, func(s *Server) { e.srv = s })
			data := &fake1CData{rows: map[string][]map[string]any{}}
			bank := "Document_ПоступлениеНаРасчетныйСчет"
			data.set("Catalog_Контрагенты", el1C(20, "ООО Бухоро Савдо", map[string]any{"IsFolder": false, "ИНН": "200000001", "ПИНФЛ": ""}))
			doc := func(n int, date string) map[string]any {
				return map[string]any{"Ref_Key": g(n), "Number": fmt.Sprintf("0000-%06d", n), "Date": date, "Posted": true, "DeletionMark": false,
					"Контрагент": g(20), "Контрагент_Type": "StandardODATA.Catalog_Контрагенты", "СуммаДокумента": num("1000"), "НазначениеПлатежа": "x"}
			}
			data.set(bank, doc(300, "2026-02-01T15:00:00"), doc(301, "2026-02-15T10:00:00"))
			e.ok("PUT", "onec/sources/buh", map[string]any{"url": fake1CSync(t, data).URL + "/Buh"})
			mk := func(cat string, body map[string]any) string {
				return fmt.Sprint(e.ok("POST", "catalogs/"+cat, body)["id"])
			}
			body := map[string]any{"onec": "buh", "object": bank, "from": "2026-02-01", "to": "2026-02-28", "post": true, "defaults": map[string]any{
				"cash_account": mk("CashAccounts", map[string]any{"title": "Hisob raqam", "kind": "bank"}),
				"flow_item":    mk("CashFlowItems", map[string]any{"title": "Xaridordan tushum", "kind": "settlements"})}}
			ctx := e.cancelAfterCreate("CashIn")
			rec := e.direct(ctx, "POST", "documents/CashIn/onec-sync", body)
			if ctx.Err() == nil {
				t.Fatal("aloqa uzilmadi - test eskirgan")
			}
			if got := fmt.Sprint(e.all("CashIn")); got != "[true]" { // ikkinçisi boşlanmaydi
				t.Errorf("1C hujjati ötkazilganmi: %s, kutilgan [true]; javob %d %s", got, rec.Code, rec.Body)
			}
			// Keyingi sinxronlaş yaratilganini qayta olmaydi, demak qoralamada qolgani hamişa qolib ketardi.
			if code, b := e.call("POST", "documents/CashIn/onec-sync", body); code != http.StatusOK || fmt.Sprint(b["existing"], b["created"], b["posted"]) != "1 1 1" {
				t.Errorf("keyingi sinxronlaş: %d %v", code, b)
			}
			if got := fmt.Sprint(e.all("CashIn")); got != "[true true]" {
				t.Errorf("keyingi sinxronlaşdan keyin: %s", got)
			}
		})
	}
}
