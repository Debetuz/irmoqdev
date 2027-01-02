package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ruxsat tekşirilgandan keyin hujjat boşqa doiraga ötdi (O233): kelişuv, kutilayotgan kelişuvlar röyxati, taşqi tizim natijasi va
// "hozir falonçi tahrirlamoqda" yangi doiradagi maʼlumotni eski doiradagi odamga bermaydi.

// movedStore - boundStore va kelişuvlar röyxati uçun hamma sozlamalar.
type movedStore struct {
	*boundStore
	storage.SettingsLister
}

func TestRowMoved_ApprovalAndExternal(t *testing.T) {
	type M = map[string]any
	const scope = "      - {field: region, user_attr: region}\n"
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			ext := strings.Replace(fmt.Sprintf(externalDocTpl, "Receipt", "server", "http://127.0.0.1:1"), "header:\n", "header:\n  - {name: region, type: string, length: 5}\n", 1)
			reg := rvLoad(t, fstest.MapFS{
				"documents/purchase.yaml": rvFile("kind: document\nname: Purchase\nnumbering:\n  prefix: \"P-\"\nheader:\n  - {name: region, type: string, length: 5}\napproval:\n  steps:\n    - {name: head, role: North}\nscript_inline: |\n  x := 1\n"),
				"documents/receipt.yaml":  rvFile(ext),
				"documents/receiptc.yaml": rvFile(strings.NewReplacer("Receipt\n", "ReceiptC\n", "transport: server", "transport: client").Replace(ext)),
				"roles/north.yaml": rvFile("kind: role\nname: North\npermissions:\n  documents: {Purchase: [read], Receipt: [read], ReceiptC: [read, post]}\nrow_access:\n  documents:\n" +
					"    Purchase:\n" + scope + "    Receipt:\n" + scope + "    ReceiptC:\n" + scope),
			})
			ms := movedStore{boundStore: &boundStore{}}
			base := b.open(t, reg, func(s *Server) {
				ms.Engine, ms.SettingsStore, ms.EventPreparer, ms.SettingsLister = s.Store, s.Store.(storage.SettingsStore), s.Store.(storage.EventPreparer), s.Store.(storage.SettingsLister)
				s.Store, s.AuthPath = ms, filepath.Join(testutil.TempDir(t), "auth.json")
			}).URL
			must := func(method, p, token string, body any, want int) M {
				t.Helper()
				code, m := rbacCall(t, method, base+"/api/v1/"+p, token, body)
				if code != want {
					t.Fatalf("%s %s: %d %v", method, p, code, m)
				}
				return m
			}
			const pw = "correct-horse-1"
			must("POST", "users", "", M{"name": "rmboss", "password": pw}, http.StatusCreated)
			boss := rbacLogin(t, base, "rmboss", pw)
			must("POST", "users", boss, M{"name": "rmnorth", "password": pw, "roles": []string{"North"}, "attrs": map[string]string{"region": "N"}}, http.StatusCreated)
			north := rbacLogin(t, base, "rmnorth", pw)
			doc := func(name string, header M) string {
				header["region"], header["date"] = "N", boundDate
				return must("POST", "documents/"+name, boss, M{"header": header}, http.StatusCreated)["id"].(string)
			}
			for _, c := range []struct{ what, name, path string }{
				{"kelişuv", "Purchase", "documents/Purchase/%s/approval"},
				{"kelişuvlar röyxati", "Purchase", "approvals"},
				{"taşqi natija", "Receipt", "documents/Receipt/%s/external"},
			} {
				for at := 0; at < 3; at++ { // hujjat neçançi öqişdan keyin köçdi; 0 - köçmadi
					header := M{}
					if c.name == "Receipt" {
						header = M{"title": "a", "amount": "1"}
					}
					id := doc(c.name, header)
					if c.name == "Purchase" {
						must("POST", "documents/Purchase/"+id+"/approval/submit", boss, M{}, http.StatusOK)
					}
					table, reads := postgres.DocumentTable(c.name), 0
					ms.onFind = func(tb string, recs []storage.Record) {
						if tb != table || len(recs) == 0 || recs[0].ID != id {
							return
						}
						if reads++; reads != at {
							return
						}
						patch := M{"region": "S", "fiscal_sign": "SIR"}
						if c.name == "Purchase" {
							patch = M{"region": "S", "number": fmt.Sprintf("SIR-%d-%d", len(c.path), at)}
							if err := ms.Engine.(storage.SettingsStore).SetSetting(t.Context(), approvalKey(c.name, id),
								`{"round":1,"status":"pending","steps":[{"name":"head","role":"North","state":"waiting","comment":"SIR"}]}`); err != nil {
								t.Error(err)
							}
						}
						if err := ms.Engine.Update(t.Context(), table, id, patch, -1); err != nil {
							t.Error(err)
						}
					}
					path := c.path
					if strings.Contains(path, "%s") {
						path = fmt.Sprintf(path, id)
					}
					code, body := rbacRaw(t, base+"/api/v1/"+path, north)
					ms.onFind = nil
					if strings.Contains(body, "SIR") {
						t.Errorf("%s, %d-öqişdan keyin köçdi: begona doiradagi maʼlumot: %d %s", c.what, at, code, body)
					}
					if at == 1 && reads == 0 {
						t.Errorf("%s: hujjat öqilmadi, sinov köçirmadi", c.what)
					}
					if at == 0 && (code != http.StatusOK || c.path == "approvals" && !strings.Contains(body, id)) {
						t.Errorf("%s, köçmagan: %d %s", c.what, code, body)
					}
				}
			}

			// Brauzer olgan javob: hujjat orada boşqa doiraga ötgan bölsa natija yozilmaydi, sörov "natijasi nomaʼlum" bölib qoladi.
			for _, moved := range []bool{false, true} {
				id := doc("ReceiptC", M{"title": "a", "amount": "1"})
				must("POST", "documents/ReceiptC/"+id+"/external/prepare", north, M{}, http.StatusOK)
				if moved {
					ms.onFind = func(tb string, recs []storage.Record) {
						if tb == postgres.DocumentTable("ReceiptC") && len(recs) > 0 {
							ms.onFind = nil
							if err := ms.Engine.Update(t.Context(), tb, id, M{"region": "S"}, -1); err != nil {
								t.Error(err)
							}
						}
					}
				}
				want, sign, status := http.StatusOK, any("FS77"), "done"
				if moved {
					want, sign, status = http.StatusNotFound, "", "pending"
				}
				must("POST", "documents/ReceiptC/"+id+"/external/finish", north, M{"status": 200, "body": `{"error": false, "message": {"fiscalSign": "FS77", "qrCodeURL": "https://qr"}}`}, want)
				if st := must("GET", "documents/ReceiptC/"+id+"/external", boss, nil, http.StatusOK); st["status"] != status || st["result"].(M)["fiscal_sign"] != sign {
					t.Errorf("finiş, köçgan=%v: %v", moved, st)
				}
			}
		})
	}
}

func rbacRaw(t *testing.T, url, token string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func TestRowMoved_Editing(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			bs, step := &boundStore{}, atomic.Pointer[findStep]{}
			base := b.open(t, editingSchema(t), func(s *Server) {
				bs.Engine, bs.SettingsStore, bs.EventPreparer = s.Store, s.Store.(storage.SettingsStore), s.Store.(storage.EventPreparer)
				s.Store, s.AuthPath = findStepStore{bs, &step}, filepath.Join(testutil.TempDir(t), "auth.json")
			}).URL
			const pw = "correct-horse-1"
			user := func(tok, name string, extra map[string]any) string {
				t.Helper()
				extra["name"], extra["password"] = name, pw
				if code, b := rbacCall(t, "POST", base+"/api/v1/users", tok, extra); code != http.StatusCreated {
					t.Fatalf("%s: %d %v", name, code, b)
				}
				return rbacLogin(t, base, name, pw)
			}
			boss := user("", "boss", map[string]any{})
			ali := openTab(t, base, user(boss, "ali", map[string]any{"roles": []string{"Writer"}}), "tab-ali")
			north := openTab(t, base, user(boss, "north", map[string]any{"roles": []string{"North"}, "attrs": map[string]string{"branch": "N"}}), "tab-north")
			id := newNote(t, base, boss, "bir", "N")
			move := func(branch string) {
				t.Helper()
				if err := bs.Engine.Update(t.Context(), postgres.DocumentTable("Note"), id, map[string]any{"branch": branch}, -1); err != nil {
					t.Fatal(err)
				}
			}
			north.form(id, "open", "")
			ali.form(id, "edit", "")
			north.sees(id, "ali")
			move("S")
			ali.form(id, "open", "")
			ali.form(id, "edit", "")
			north.quiet()
			move("N")
			ali.form(id, "open", "")
			north.sees(id, "")

			// Ruxsat tekşirilgandan keyin köçdi: javobda yangi doiradagi odam yöq, yorliq uning hodisalarini ham olmaydi.
			north.form(id, "open", "")
			ali.form(id, "edit", "")
			north.sees(id, "ali")
			once := findStep(func() error {
				step.Store(nil)
				move("S")
				return nil
			})
			step.Store(&once)
			code, out := north.call(id, "edit")
			if code != http.StatusNotFound || out["editors"] != nil {
				t.Errorf("tekşiruvdan keyin köçdi: %d %v", code, out)
			}
			ali.sees(id, "north")
			ali.sees(id, "") // rad etilgani hisobdan çiqdi
			move("N")
			ali.form(id, "open", "")

			// Ruxsat öqilmadi: tahrir belgisi qabul qilinmaydi.
			fail := findStep(func() error { return errors.New("sinov: baza javob bermadi") })
			step.Store(&fail)
			code, out = north.call(id, "edit")
			step.Store(nil)
			if code == http.StatusOK {
				t.Errorf("ruxsat öqilmadi: %d %v", code, out)
			}
			ali.quiet()
		})
	}
}

// findStep - hujjat öqilgaç bajariladigan qadam; xatosi öqişning xatosi böladi.
type findStep func() error

// findStepStore - qadam atomic: uni test bilan bir vaqtda tellEditors ning fondagi huquq tekşiruvi ham öqiydi.
type findStepStore struct {
	*boundStore
	step *atomic.Pointer[findStep]
}

func (s findStepStore) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	recs, err := s.boundStore.Find(ctx, q)
	if fn := s.step.Load(); fn != nil && err == nil && q.Table == postgres.DocumentTable("Note") && len(recs) > 0 {
		if err := (*fn)(); err != nil {
			return nil, err
		}
	}
	return recs, err
}
