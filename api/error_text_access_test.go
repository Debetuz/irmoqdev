package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Xato matni javobning tuzilgan qismisiz (`info`) beriladigan joylarda ham foydalanuvçining öz huquqi bilan tuziladi (Codex
// topilmasi, 2026-12-27): işlovning `post_error` i, 1C sinxronlaş natijasi, SI amali. Avval u yerda registr nomi, begona
// qator ölçovi va qoldiq soni bilan xom err.Error() bor edi.
func errorTextFS() fstest.MapFS {
	fs := errInfoFS()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	proc := func(name, extra string) *fstest.MapFile {
		return f("kind: processor\nname: " + name + "\n" + extra + "params:\n  - {name: place, type: ref, ref: Catalog.Places}\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			"script_inline: |\n  documents.Sale.add({header: {place: params.place, secret: \"x\"}, sections: {rows: [{item: params.item, quantity: decimal(\"7777\")}]}, post: true})\n")
	}
	fs["app.yaml"] = f("kind: app\nonec_sources:\n  - {name: buh, synonyms: {en: Accounting}}\n")
	fs["processors/sell.yaml"] = proc("Sell", "")
	fs["processors/sellbg.yaml"] = proc("SellBg", "background: true\n")
	fs["roles/run.yaml"] = f("kind: role\nname: Run\npermissions:\n  processors: {\"*\": [run]}\n  documents:\n    Ship: [read, write, post]\n")
	fs["roles/plain.yaml"] = f("kind: role\nname: Plain\npermissions:\n  catalogs:\n    Items: [read]\n") // çeklovi yöq, lekin registrni öqiy olmaydi
	fs["documents/ship.yaml"] = f("kind: document\nname: Ship\nheader:\n  - {name: place, type: ref, ref: Catalog.Places}\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
		"  - {name: onec_id, type: string, length: 36, optional: true}\npost_registers: [Stock]\nbased_on:\n  - onec: buh\n    object: Document_Ship\n    list: {number: Number, date: Date}\n" +
		"    key: onec_id\n    script_inline: |\n      fill.header.set({place: source.Place, item: source.Item})\n" +
		"script_inline: |\n  movements.Stock.add({movement_kind: \"expense\", place: header.place, item: header.item, quantity: decimal(\"7777\")})\n")
	return fs
}

func TestErrorText_NoClosedDetails(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		reg, err := metadata.LoadFS(errorTextFS(), ".")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "auth.json")
		var srv *Server
		set := func(s *Server) { srv, s.AuthPath = s, path }
		e := &pastEnv{t: t}
		if pg {
			e.base = testServerPostgresReg(t, reg, nil, set).URL
		} else {
			e.base = testServerSQLiteReg(t, reg, nil, set).URL
		}
		e.place = e.mk("catalogs/Places", map[string]any{"title": "Asosiy"})
		un, sut := e.item("Un"), e.item("Sut")
		e.post("Receipt", "2026-03-01T10:00:00Z", un, "5")

		data := &fake1CData{rows: map[string][]map[string]any{}}
		data.set("Document_Ship", map[string]any{"Ref_Key": g(1), "Number": "1", "Date": "2026-02-01T10:00:00", "Posted": true, "DeletionMark": false, "Place": e.place, "Item": un})
		e.call("PUT", "onec/sources/buh", map[string]any{"url": fake1CSync(t, data).URL + "/Buh"}, http.StatusOK)

		const pw = "correct-horse-1"
		e.call("POST", "users", map[string]any{"name": "boss", "password": pw}, http.StatusCreated)
		admin := rbacLogin(t, e.base, "boss", pw)

		postError := func(b map[string]any) string {
			t.Helper()
			for _, x := range b["items"].([]any) {
				if s, _ := x.(map[string]any)["post_error"].(string); s != "" {
					return s
				}
			}
			t.Fatalf("post_error yöq: %v", b)
			return ""
		}
		for _, c := range []struct {
			role         string
			attrs        map[string]string
			sees, closed []string
		}{
			{"", nil, []string{"Stock", e.place, un, "7772"}, nil},
			{"Blind", nil, nil, []string{"Stock", "document_", e.place, un, "7772"}},
			{"Plain", nil, nil, []string{"Stock", "document_", e.place, un, "7772"}},
			{"Half", nil, []string{"Stock", un, "7772"}, []string{e.place}},
			{"Rowed", map[string]string{"item": sut}, nil, []string{"Stock", e.place, un, "7772"}},
		} {
			e.token = admin
			if c.role != "" {
				e.call("POST", "users", map[string]any{"name": "t" + c.role, "password": pw, "roles": []string{c.role, "Run"}, "attrs": c.attrs}, http.StatusCreated)
				e.token = rbacLogin(t, e.base, "t"+c.role, pw)
			}
			params := map[string]any{"params": map[string]any{"place": e.place, "item": un}}
			texts := map[string]string{"işlov": postError(e.call("POST", "processors/Sell/run", params, http.StatusOK))}

			job := e.call("POST", "processors/SellBg/run", params, http.StatusAccepted)["job"].(string)
			var j map[string]any
			for i := 0; i < 200; i++ {
				if j = e.call("GET", "background/"+job, nil, http.StatusOK); j["state"] != "running" {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			if j["state"] != "done" {
				t.Fatalf("%q: fon işi: %v", c.role, j)
			}
			texts["fon işi"] = postError(j["result"].(map[string]any))

			// 1C'dan ommaviy sinxronlaş qatori yoki maydoni çeklangan rolga umuman oçilmaydi.
			if c.role != "Rowed" && c.role != "Blind" {
				b := e.call("POST", "documents/Ship/onec-sync", map[string]any{"onec": "buh", "object": "Document_Ship", "from": "2026-02-01", "to": "2026-02-28", "post": true}, http.StatusOK)
				ds, _ := b["documents"].([]any)
				if len(ds) != 1 {
					t.Fatalf("%q: 1C sinxronlaş: %v", c.role, b)
				}
				d := ds[0].(map[string]any)
				texts["1C sinxronlaş"], _ = d["post_error"].(string)
				adm := e.token
				e.token = admin
				id := d["id"].(string)
				ver := e.call("GET", "documents/Ship/"+id, nil, 200)["header"].(map[string]any)["version"]
				e.call("PUT", "documents/Ship/"+id, map[string]any{"header": map[string]any{"onec_id": "-"}, "version": ver}, http.StatusOK) // keyingi rol uçun yana yangi
				e.token = adm
			}
			for what, s := range texts {
				if s == "" {
					t.Errorf("%q, %s: matn böş", c.role, what)
				}
				for _, x := range c.sees {
					if !strings.Contains(s, x) {
						t.Errorf("%q, %s: %q körinişi kerak edi: %s", c.role, what, x, s)
					}
				}
				for _, x := range c.closed {
					if strings.Contains(s, x) {
						t.Errorf("%q, %s: yopiq %q matnda: %s", c.role, what, x, s)
					}
				}
			}
		}

		// Yaşirin maydon nomi: javobning `error` i va SI amalining saqlangan xatosi (u yerda `info` yöq).
		noSecret := e.body("2026-03-20T10:00:00Z", un, "1")
		delete(noSecret["header"].(map[string]any), "secret")
		e.token = rbacLogin(t, e.base, "tBlind", pw)
		b := e.call("POST", "documents/Sale", noSecret, http.StatusBadRequest)
		if raw, _ := json.Marshal(b); strings.Contains(string(raw), "secret") || b["error"] == "" {
			t.Errorf("yaşirin maydon nomi javobda: %s", raw)
		}
		a := &aiAction{ID: uuid.NewString(), User: "tBlind", Kind: "create", Object: "Document.Sale", Status: aiActionPending, Body: noSecret, CreatedAt: time.Now()}
		if err := srv.saveAIAction(context.Background(), a); err != nil {
			t.Fatal(err)
		}
		if a, _, err := srv.decideAIAction(context.Background(), a.ID, "tBlind", "confirm"); err != nil || a.Status != aiActionFailed || a.Error == "" || strings.Contains(a.Error, "secret") {
			t.Errorf("SI amali: %v %+v", err, a)
		}
		// Administrator töliq matnni xatolar jurnalida köradi.
		e.token = admin
		if raw, _ := json.Marshal(e.call("GET", "support/info?incident="+b["incident"].(string), nil, 200)); !strings.Contains(string(raw), "secret") {
			t.Errorf("administrator töliq matnni körmaydi: %s", raw)
		}

		// Qayta ötkaziş ham, eski holatni tiklaş ham yiqilgan: ikkinçi sababning matni ham filtrlanadi, `reject` da `detail` ham.
		short := &storage.ShortageError{Register: "Stock", Resource: "quantity", Missing: decimal.RequireFromString("7772"),
			Dims: []storage.KeyValue{{Name: "place", Value: e.place}, {Name: "item", Value: un}}, Err: fmt.Errorf("%w: Stock, item=%s", storage.ErrInsufficientStock, un)}
		for what, cause := range map[string]error{"oddiy sabab": errors.New("sabab"), "reject": &businesslogic.RejectError{Message: "Muallif matni"}} {
			err := &repostRestoreError{cause: cause, restore: short}
			c := srv.errorCause(context.Background(), srv.newPrincipal("x", UserEntry{Roles: []string{"Blind"}}), err)
			if raw, _ := json.Marshal(c); strings.Contains(string(raw), "Stock") || strings.Contains(string(raw), un) || !c.Info.Unposted {
				t.Errorf("%s: tiklaş xatosi: %s", what, raw)
			}
			if c := srv.errorCause(context.Background(), nil, err); !strings.Contains(c.Error+c.Detail, "Stock") {
				t.Errorf("%s: administratorga töliq: %+v", what, c)
			}
		}
	})
}
