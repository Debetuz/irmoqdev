package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
)

// O16: login öçirilib şu nom bilan yangisi oçilsa, eskisining şaxsiy sozlamasi, SI qoralamasi va takroriy sörovga saqlangan
// javobi yangi hisobga ötmaydi.
func TestAccountKey_ReusedLogin(t *testing.T) {
	const pw = "correct-horse-1"
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/items.yaml": rvFile("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"),
				"roles/clerk.yaml":    rvFile("kind: role\nname: Clerk\npermissions:\n  catalogs: {Items: [read, write]}\n  system: [ai]\n"),
			})
			fake := &scriptedAI{}
			path := filepath.Join(testutil.TempDir(t), "auth.json")
			var srv *Server
			ts := b.open(t, reg, func(s *Server) {
				srv, s.AuthPath = s, path
				s.AIClient = func(llm.Config) (llm.Client, error) { return fake, nil }
			})
			base := ts.URL + "/api/v1/"
			call := func(method, p, token string, body map[string]any, want int) map[string]any {
				t.Helper()
				var in any
				if body != nil {
					in = body
				}
				code, m := rbacCall(t, method, base+p, token, in)
				if code != want {
					t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
				}
				return m
			}
			create := func(token, key string) (id any, replay bool) {
				t.Helper()
				raw, _ := json.Marshal(map[string]any{"title": "a"})
				req, _ := http.NewRequest("POST", base+"catalogs/Items", bytes.NewReader(raw))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set(idemHeader, key)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				var m map[string]any
				if err := json.NewDecoder(resp.Body).Decode(&m); err != nil || resp.StatusCode != http.StatusCreated {
					t.Fatalf("yaratiş: %d %v %v", resp.StatusCode, m, err)
				}
				return m["id"], resp.Header.Get(idemReplayHeader) == "true"
			}
			const setting = "settings/user/report/Debts"
			ctx := context.Background()
			ss := srv.Store.(storage.SettingsStore)
			set := func(key, v string) {
				t.Helper()
				if err := ss.SetSetting(ctx, key, v); err != nil {
					t.Fatal(err)
				}
			}

			// Kiriş öçirilgan paytdan qolgan login yozuvi birinçi hisobga ham tegişli emas.
			set("user:akboss:report:Debts", `{"old":1}`)
			call("POST", "users", "", map[string]any{"name": "akboss", "password": pw}, http.StatusCreated)
			admin := rbacLogin(t, ts.URL, "akboss", pw)
			if m := call("GET", setting, admin, nil, http.StatusOK); len(m) != 0 {
				t.Errorf("birinçi hisob begona sozlamani oldi: %v", m)
			}
			call("PUT", "ai/settings", admin, map[string]any{"enabled": true, "protocol": "anthropic", "model": "m", "api_key": "k"}, http.StatusOK)
			hire := func() string {
				t.Helper()
				call("POST", "users", admin, map[string]any{"name": "akclerk", "password": pw, "roles": []string{"Clerk"}}, http.StatusCreated)
				return rbacLogin(t, ts.URL, "akclerk", pw)
			}

			old := hire()
			// 0.63 yozuvi (login böyiça) yangilangandan keyin yöqolmaydi.
			set("user:akclerk:report:Debts", `{"a":"1"}`)
			if m := call("GET", setting, old, nil, http.StatusOK); m["a"] != "1" {
				t.Errorf("eski sozlama: %v", m)
			}
			set("user:akclerk:list:Items", `{"b":"1"}`)
			call("PUT", setting, old, map[string]any{"a": "2"}, http.StatusOK)
			if m := call("GET", setting, old, nil, http.StatusOK); m["a"] != "2" {
				t.Errorf("yangi sozlama: %v", m)
			}
			first, _ := create(old, "k1") // takror himoyasi jadvali birinçi sörovda oçiladi
			// 0.63 yozuvida faqat login bor, kimniki ekani nomaʼlum: sörov aynan bir xil bölsa ham javobi berilmaydi.
			sum := sha256.Sum256([]byte("POST /api/v1/catalogs/Items\n" + `{"title":"a"}`))
			for key, hash := range map[string]string{"k0": hex.EncodeToString(sum[:]), "k2": "boşqa"} {
				if err := srv.inTx(ctx, func(tx storage.Tx) error {
					return tx.(storage.IdempotencyTx).PutIdempotency(ctx, "akclerk", key, storage.IdemRecord{Hash: hash, Status: http.StatusCreated, Body: `{"id":"eski"}`})
				}); err != nil {
					t.Fatal(err)
				}
			}
			for _, key := range []string{"k0", "k2"} {
				if id, replay := create(old, key); id == "eski" || replay {
					t.Errorf("%s: egasi nomaʼlum eski javob: %v, %v", key, id, replay)
				}
			}
			if again, replay := create(old, "k1"); again != first || !replay {
				t.Errorf("öz takrori: %v, %v", again, replay)
			}
			fake.calls = [][2]string{{"create_draft", `{"object":"Catalog.Items","fields":{"title":"SI"}}`}}
			chat := call("POST", "ai/chat", old, map[string]any{"messages": []map[string]any{{"role": "user", "text": "?"}}}, http.StatusOK)
			acts, _ := chat["actions"].([]any)
			if len(acts) != 1 {
				t.Fatalf("SI qoralamasi: %v", chat)
			}
			action := "ai/actions/" + acts[0].(map[string]any)["id"].(string)
			call("GET", action, old, nil, http.StatusOK)

			call("DELETE", "users/akclerk", admin, nil, http.StatusNoContent)
			fresh := hire()
			for _, p := range []string{setting, "settings/user/list/Items"} {
				if m := call("GET", p, fresh, nil, http.StatusOK); len(m) != 0 {
					t.Errorf("%s yangi hisobga ötdi: %v", p, m)
				}
			}
			call("GET", action, fresh, nil, http.StatusNotFound)
			for _, d := range []string{"/confirm", "/cancel"} {
				if code, m := rbacCall(t, "POST", base+action+d, fresh, nil); code < 400 {
					t.Errorf("begona qoralama%s: %d %v", d, code, m)
				}
			}
			if id, replay := create(fresh, "k1"); id == first || replay {
				t.Errorf("begona saqlangan javob: %v, %v", id, replay)
			}
		})
	}
}
