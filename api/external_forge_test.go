package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Taşqi tizim tasdig'i (post_external result_fields) faqat taşqi çaqiruvdan yoziladi: oddiy foydalanuvçi uni yaratişda, tahrirda,
// qayta ötkazişda yoki sörov tilida qölda yozib, provayderga bormagan çekni ötkaza olmaydi (O125).
func TestExternalResult_NotByHand(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		fp := newFakeProvider(t)
		open := strings.Replace(fmt.Sprintf(externalDocTpl, "ReceiptO", "server", fp.srv.URL), "  timeout: 1s\n", "  timeout: 1s\n  lock: false\n", 1)
		reg, err := metadata.LoadFS(fstest.MapFS{
			"documents/receipt.yaml":  &fstest.MapFile{Data: []byte(fmt.Sprintf(externalDocTpl, "Receipt", "server", fp.srv.URL))},
			"documents/receipto.yaml": &fstest.MapFile{Data: []byte(open)},
			"roles/till.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: Till\npermissions:\n  system: [query]\n  documents:\n" +
				"    Receipt: [read, write, post]\n    ReceiptO: [read, write, post]\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(testutil.TempDir(t), "auth.json")
		set := func(s *Server) { s.AuthPath = path }
		base := ""
		if pg {
			base = testServerPostgresReg(t, reg, nil, set).URL
		} else {
			base = testServerSQLiteReg(t, reg, nil, set).URL
		}
		call := func(method, p, token string, body any, want int) map[string]any {
			t.Helper()
			code, m := rbacCall(t, method, base+"/api/v1/"+p, token, body)
			if code != want {
				t.Fatalf("%s %s %v: %d %v, kutilgan %d", method, p, body, code, m, want)
			}
			return m
		}
		const pw = "correct-horse-1"
		call("POST", "users", "", map[string]any{"name": "fgboss", "password": pw}, http.StatusCreated)
		admin := rbacLogin(t, base, "fgboss", pw)
		call("POST", "users", admin, map[string]any{"name": "fgtill", "password": pw, "roles": []string{"Till"}}, http.StatusCreated)
		till := rbacLogin(t, base, "fgtill", pw)

		head := func(kv ...string) map[string]any {
			h := map[string]any{}
			for i := 0; i < len(kv); i += 2 {
				h[kv[i]] = kv[i+1]
			}
			return map[string]any{"header": h}
		}
		create := func(doc string) string {
			t.Helper()
			// Forma böş maydonlarni ham yuboradi: bu qölda yoziş emas.
			return "documents/" + doc + "/" + call("POST", "documents/"+doc, till, head("title", "a", "amount", "10", "fiscal_sign", "", "fiscal_qr", ""), http.StatusCreated)["id"].(string)
		}
		sign := func(doc string) string {
			t.Helper()
			h, _ := call("GET", doc, admin, nil, http.StatusOK)["header"].(map[string]any)
			s, _ := h["fiscal_sign"].(string)
			return s
		}
		refused := func(what string, m map[string]any) {
			t.Helper()
			if m["code"] != "external_result" {
				t.Errorf("%s: %v, external_result kutilgan", what, m)
			}
		}
		actions := func(doc string) string {
			t.Helper()
			_, ev := rbacCallList(t, base+"/api/v1/history/document/"+strings.TrimPrefix(doc, "documents/"), admin)
			b, _ := json.Marshal(ev)
			return string(b)
		}

		// Yaratiş va qoralama tahriri.
		refused("yaratiş", call("POST", "documents/Receipt", till, head("title", "a", "amount", "10", "fiscal_sign", "SOXTA"), http.StatusForbidden))
		doc := create("Receipt")
		refused("tahrir", call("PUT", doc, till, head("fiscal_sign", "SOXTA"), http.StatusForbidden))
		refused("bitta maydon", call("PUT", doc, till, head("title", "b", "fiscal_qr", "https://soxta"), http.StatusForbidden))
		call("PUT", doc, till, head("title", "b", "fiscal_sign", "", "fiscal_qr", ""), http.StatusNoContent)
		for who, token := range map[string]string{"kassir": till, "administrator": admin} {
			q := map[string]any{"query": "UPDATE Document.Receipt SET fiscal_sign = 'SOXTA'"}
			refused("sörov tili, "+who, call("POST", "query/exec", token, q, http.StatusForbidden))
		}
		// Taqiq qatorlar öqilişidan oldin: sörovning boşqa xatosi (bu yerda berilmagan parametr) uni yaşirmaydi.
		refused("sörov tili, öqişdan oldin", call("POST", "query/exec", till, map[string]any{"query": "UPDATE Document.Receipt SET fiscal_sign = 'SOXTA' WHERE title = &T"}, http.StatusForbidden))
		if s, n := sign(doc), fp.calls.Load(); s != "" || n != 0 {
			t.Fatalf("rad etilgan yozuv qolgan: %q, çaqiruvlar %d", s, n)
		}
		call("POST", doc+"/post", till, map[string]any{}, http.StatusOK)
		if s, n := sign(doc), fp.calls.Load(); s != "FS1" || n != 1 {
			t.Fatalf("ötkaziş: belgi %q, çaqiruvlar %d", s, n)
		}

		// Natija nomaʼlum: kassir uni na tahrir, na öylab topilgan "brauzer javobi" bilan hal qila oladi.
		fp.set("hang")
		doc = create("Receipt")
		call("POST", doc+"/post", till, map[string]any{}, http.StatusConflict)
		fp.set("ok")
		refused("nomaʼlum natija", call("PUT", doc, till, head("fiscal_sign", "SOXTA"), http.StatusForbidden))
		fake := map[string]any{"status": 200, "body": `{"error": false, "message": {"fiscalSign": "SOXTA", "qrCodeURL": "https://soxta"}}`}
		if code, m := rbacCall(t, "POST", base+"/api/v1/"+doc+"/external/finish", till, fake); code != http.StatusBadRequest {
			t.Errorf("server transportiga brauzer javobi: %d %v", code, m)
		}
		if st := call("GET", doc+"/external", till, nil, http.StatusOK); st["status"] != "pending" || sign(doc) != "" {
			t.Errorf("holat %v, belgi %q", st, sign(doc))
		}
		// Administrator natijani formada ham kirita oladi, tarixda körinadi.
		call("PUT", doc, admin, head("fiscal_sign", "QOL1"), http.StatusNoContent)
		if a := actions(doc); sign(doc) != "QOL1" || !strings.Contains(a, `"external_manual"`) || !strings.Contains(a, "QOL1") {
			t.Errorf("administrator: belgi %q, tarix %s", sign(doc), a)
		}

		// lock: false - tasdiqlangan hujjat tahrirlanadi, lekin tasdiqning özi özgarmaydi va öçmaydi.
		doc = create("ReceiptO")
		call("POST", doc+"/post", till, map[string]any{}, http.StatusOK)
		was, calls := sign(doc), fp.calls.Load()
		refused("qayta ötkaziş", call("POST", doc+"/repost", till, head("fiscal_sign", "SOXTA"), http.StatusForbidden))
		refused("qayta ötkazişda öçiriş", call("POST", doc+"/repost", till, head("fiscal_sign", ""), http.StatusForbidden))
		call("POST", doc+"/repost", till, head("title", "c", "fiscal_sign", was), http.StatusOK)
		call("POST", doc+"/unpost", till, nil, http.StatusNoContent)
		refused("öçiriş", call("PUT", doc, till, head("fiscal_sign", "", "fiscal_qr", ""), http.StatusForbidden))
		call("PUT", doc, till, head("title", "d", "fiscal_sign", was), http.StatusNoContent)
		// Forma tasdiqdan oldin oçilgan: huquq xatosi emas, versiya ziddiyati.
		old := map[string]any{"header": map[string]any{"title": "e", "fiscal_sign": ""}, "version": 1}
		if m := call("PUT", doc, till, old, http.StatusConflict); m["code"] != "stale_state" {
			t.Errorf("eskirgan forma: %v", m)
		}
		if s := sign(doc); was == "" || s != was || fp.calls.Load() != calls {
			t.Errorf("lock: false: belgi %q -> %q, çaqiruvlar %d -> %d", was, s, calls, fp.calls.Load())
		}

		// Forma: kassirda maydon yopiq, administratorda oçiq.
		for who, u := range map[string]struct {
			token  string
			locked bool
		}{"kassir": {till, true}, "administrator": {admin, false}} {
			for _, d := range call("GET", "metadata", u.token, nil, http.StatusOK)["documents"].([]any) {
				for _, f := range d.(map[string]any)["header"].([]any) {
					f := f.(map[string]any)
					want := u.locked && strings.HasPrefix(f["name"].(string), "fiscal_")
					if got := f["locked"] == true; got != want {
						t.Errorf("%s, %v: locked %v, kutilgan %v", who, f["name"], got, want)
					}
				}
			}
		}
	})
}

// Natija maydoni öqişda yaşirin, yozişda esa oçiq rol: javob yaşirin qiymat töğri topilganini aytib qöymaydi.
func TestExternalResult_HiddenNotGuessed(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/receipt.yaml": &fstest.MapFile{Data: []byte(fmt.Sprintf(externalDocTpl, "Receipt", "server", "http://127.0.0.1:1"))},
		"roles/reader.yaml":      &fstest.MapFile{Data: []byte("kind: role\nname: Reader\npermissions:\n  documents:\n    Receipt: [read]\nhidden_fields:\n  documents:\n    Receipt: [fiscal_sign]\n")},
		"roles/narrow.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: Narrow\npermissions:\n  documents:\n    Receipt: [read, write]\n" +
			"row_access:\n  documents:\n    Receipt:\n      - {field: title, user_attr: t}\n")},
		"roles/writer.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: Writer\npermissions:\n  documents:\n    Receipt: [write]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := reg.Document("Receipt")
	p := &principal{Name: "u", defs: []*metadata.RoleDef{reg.Roles["Reader"], reg.Roles["Writer"]}}
	stored := map[string]any{"fiscal_sign": "FS1", "fiscal_qr": "https://qr"}
	said := map[string]bool{}
	for _, v := range []string{"FS1", "FS2", ""} {
		_, err := externalResultInput(p, doc, stored, map[string]any{"fiscal_sign": v})
		said[fmt.Sprint(err)] = true
	}
	if len(said) != 1 || said["<nil>"] {
		t.Errorf("javoblar farq qiladi: %v", said)
	}
	if _, err := externalResultInput(p, doc, stored, map[string]any{"fiscal_qr": "https://qr"}); err != nil {
		t.Errorf("körinadigan maydonning özgarmagan qiymati: %v", err)
	}
	// Hujjatning özi öqilmaydi: öqiş huquqi yöq yoki u boşqa qator doirasida.
	for who, role := range map[string]string{"faqat yozadi": "Writer", "öqiş doirasi boşqa": "Narrow"} {
		p := &principal{Name: "u", defs: []*metadata.RoleDef{reg.Roles[role]}, Attrs: map[string]string{"t": "b"}}
		if _, err := externalResultInput(p, doc, map[string]any{"title": "a", "fiscal_sign": "FS1"}, map[string]any{"fiscal_sign": "FS1"}); err == nil {
			t.Errorf("%s: öqib bölmaydigan qiymat töğri topilgani aytildi", who)
		}
	}
}

// Administrator qölda kiritgan natija tarixga bazaga tuşgan qiymati (before_write almaştirgan bölişi mumkin) va yozuvning yozilgan
// paytdagi hududi bilan tuşadi.
func TestExternalResult_ManualEvent(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		y := strings.Replace(fmt.Sprintf(externalDocTpl, "Receipt", "server", "http://127.0.0.1:1"), "header:\n",
			"before_write: |\n  if object.fiscal_sign == \"kiçik\" { set({fiscal_sign: \"KATTA\"}) }\n  if object.fiscal_sign == \"bekor\" { set({fiscal_sign: \"\"}) }\n"+
				"header:\n  - {name: region, type: string, length: 5}\n", 1)
		reg, err := metadata.LoadFS(fstest.MapFS{
			"documents/receipt.yaml": &fstest.MapFile{Data: []byte(y)},
			"roles/north.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: North\npermissions:\n  documents:\n    Receipt: [read]\n" +
				"row_access:\n  documents:\n    Receipt: [{field: region, user_attr: region}]\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		var fs *findStore
		var log storage.EventLog
		var srv *Server
		path := filepath.Join(testutil.TempDir(t), "auth.json")
		set := func(s *Server) {
			srv, log = s, s.Store.(storage.EventLog)
			fs = wrapFind(s, path)
			s.Store = struct {
				*findStore
				storage.EventLog
			}{fs, log}
		}
		ts := testServerSQLiteReg
		if pg {
			ts = testServerPostgresReg
		}
		base := ts(t, reg, nil, set).URL + "/api/v1/documents/Receipt"
		create := func(sign string) string {
			t.Helper()
			code, m := rbacCall(t, "POST", base, "", map[string]any{"header": map[string]any{"title": "a", "amount": "1", "region": "S", "fiscal_sign": sign}})
			if code != http.StatusCreated {
				t.Fatalf("create: %d %v", code, m)
			}
			return m["id"].(string)
		}
		manual := func(id string) (out []storage.ObjectEvent) {
			t.Helper()
			ev, err := log.ListEvents(t.Context(), "document", "Receipt", id, 0)
			if err != nil {
				t.Fatal(err)
			}
			return slices.DeleteFunc(ev, func(e storage.ObjectEvent) bool { return e.Action != "external_manual" })
		}
		if ev := manual(create("kiçik")); len(ev) != 1 || ev[0].Detail != "fiscal_sign=KATTA" {
			t.Errorf("skript almaştirgan qiymat: %+v", ev)
		}
		if ev := manual(create("bekor")); len(ev) != 0 {
			t.Errorf("skript olib taşlagan qiymat tarixga tuşdi: %+v", ev)
		}

		// Mijoz yozuvdan keyin uzildi: tahrir saqlangan, tarixda ham qoladi.
		id := create("")
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		doc, _ := reg.Document("Receipt")
		r := httptest.NewRequest("PUT", "/", nil).WithContext(ctx)
		srv.externalManual(r, doc, id, []string{"fiscal_sign"}, map[string]any{"region": "S"}, map[string]any{"fiscal_sign": "QOL2"})
		if ev := manual(id); len(ev) != 1 || ev[0].Detail != "fiscal_sign=QOL2" {
			t.Errorf("uzilgan sörov tarixi: %+v", ev)
		}

		// Hujjat n-öqişdan keyin, yozişdan oldin boşqa hududga ötdi.
		table, moved := postgres.DocumentTable("Receipt"), 0
		for n := 1; n <= 4; n++ {
			id := create("")
			fs.table, fs.left = table, n
			fs.fire = func() {
				recs, err := fs.Engine.Find(t.Context(), storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
				if err != nil || len(recs) != 1 {
					t.Fatalf("%v %v", recs, err)
				}
				if recs[0].Fields["fiscal_sign"] == "QOL1" {
					return // allaqaçon yozilgan
				}
				if err := fs.Engine.Update(t.Context(), table, id, map[string]any{"region": "N"}, recordVersion(recs[0])); err != nil {
					t.Fatal(err)
				}
				moved++
			}
			was := moved
			code, m := rbacCall(t, "PUT", base+"/"+id, "", map[string]any{"header": map[string]any{"fiscal_sign": "QOL1"}})
			fs.fire = nil
			if moved == was || code == http.StatusConflict {
				continue // köçmadi yoki yoziş özi öqigandan keyin köçdi: rad etildi
			}
			if ev := manual(id); code != http.StatusNoContent || len(ev) != 1 || fmt.Sprint(ev[0].Scope["region"]) != "N" {
				t.Errorf("%d-öqişdan keyin: %d %v, hodisa %+v, hudud N kutilgan", n, code, m, ev)
			}
		}
		if moved == 0 {
			t.Error("hujjat köçirilmadi, test hududni tekşirmadi")
		}
	})
}

// 1C bilan ommaviy sinxronlaşda foydalanuvçi beradigan standart qiymatlar orqali ham tasdiq yozilmaydi.
func TestExternalResult_NotByOneCDefaults(t *testing.T) {
	doc, _ := externalSchema(t, "http://127.0.0.1:1").Document("Receipt")
	def := &metadata.OneCBasedOn{Key: "onec_id"}
	if _, err := onecDocSyncDefaults(doc, def, map[string]any{"title": "a", "fiscal_sign": ""}); err != nil {
		t.Errorf("böş qiymat: %v", err)
	}
	if _, err := onecDocSyncDefaults(doc, def, map[string]any{"fiscal_sign": "SOXTA"}); err == nil {
		t.Error("tasdiq maydoni qabul qilindi")
	} else if _, code := classify(err); code != "external_result" {
		t.Errorf("kod %s: %v", code, err)
	}
}
