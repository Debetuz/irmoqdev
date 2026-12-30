package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Yaşirin maydonga skript qöygan qiymat boşqa yozuvda band bölsa, rol körmaydigan maydon nomi ham, qiymati ham javobda yöq
// (Codex 12-qism, 1-topilma). Maydonni köradigan foydalanuvçiga xabar avvalgidek töliq.
func TestUniqueError_HiddenField(t *testing.T) {
	const pw = "correct-horse-1"
	const attrs = "  - {name: title, type: string, length: 50}\n  - {name: vendor, type: string, length: 50, optional: true}\n"
	const rest = "indexes:\n  - {fields: [%], unique: true}\nbefore_write: |\n  set({vendor: \"MAXFIY-7\"})\n"
	uniq := func(fields string) string { return strings.Replace(rest, "%", fields, 1) }
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			reg := rvLoad(t, fstest.MapFS{
				"catalogs/items.yaml":  rvFile("kind: catalog\nname: Items\nattributes:\n" + attrs + uniq("vendor")),
				"catalogs/pairs.yaml":  rvFile("kind: catalog\nname: Pairs\nattributes:\n" + attrs + uniq("title, vendor")),
				"documents/order.yaml": rvFile("kind: document\nname: Order\nheader:\n" + attrs + uniq("vendor")),
				"processors/mk.yaml":   rvFile("kind: processor\nname: Mk\nscript_inline: |\n  catalogs.Items.add({title: \"p\", vendor: \"MAXFIY-7\"})\n"),
				"catalogs/dark.yaml":   rvFile("kind: catalog\nname: Dark\nattributes:\n  - {name: vendor, type: string, length: 50}\nindexes:\n  - {fields: [vendor], unique: true}\n"),
				"processors/dk.yaml":   rvFile("kind: processor\nname: Dk\nscript_inline: |\n  catalogs.Dark.add({vendor: \"MAXFIY-8\"})\n"),
				"roles/clerk.yaml": rvFile("kind: role\nname: Clerk\npermissions:\n  catalogs: {Items: [read, write], Pairs: [read, write]}\n  documents: {\"*\": [read, write]}\n  processors: {\"*\": [run]}\n  system: [ai]\nhidden_fields:\n" +
					"  catalogs: {Items: [vendor], Pairs: [vendor]}\n  documents: {Order: [vendor]}\n"),
			})
			path := filepath.Join(testutil.TempDir(t), "auth.json")
			var srv *Server
			base := b.open(t, reg, func(s *Server) { srv, s.AuthPath = s, path }).URL
			type M = map[string]any
			rbacCall(t, "POST", base+"/api/v1/users", "", M{"name": "huboss", "password": pw})
			admin := rbacLogin(t, base, "huboss", pw)
			rbacCall(t, "POST", base+"/api/v1/users", admin, M{"name": "huclerk", "password": pw, "roles": []string{"Clerk"}})
			clerk := rbacLogin(t, base, "huclerk", pw)
			call := func(token, method, p string, body any) (int, M, string) {
				t.Helper()
				code, m := rbacCall(t, method, base+"/api/v1/"+p, token, body)
				raw, _ := json.Marshal(m)
				return code, m, string(raw)
			}
			item, order := M{"title": "a"}, M{"header": M{"title": "a"}, "sections": M{}}
			for _, x := range []struct {
				p    string
				body M
			}{{"catalogs/Items", item}, {"catalogs/Pairs", item}, {"documents/Order", order}, {"catalogs/Dark", M{"vendor": "MAXFIY-8"}}} {
				if code, _, raw := call(admin, "POST", x.p, x.body); code != http.StatusCreated {
					t.Fatalf("%s: %d %s", x.p, code, raw)
				}
				code, m, raw := call(admin, "POST", x.p, x.body)
				if u, _ := m["unique"].(M); code != http.StatusConflict || u == nil || !strings.Contains(raw, "MAXFIY-") {
					t.Errorf("%s, administrator: %d %s", x.p, code, raw)
				}
			}
			closed := func(what, raw string) {
				t.Helper()
				if strings.Contains(raw, "MAXFIY") || strings.Contains(raw, "vendor") {
					t.Errorf("%s: yaşirin maydon javobda: %s", what, raw)
				}
			}
			for _, x := range []struct {
				p    string
				body M
			}{
				{"catalogs/Items", item}, {"catalogs/Pairs", item}, {"documents/Order", order}, {"processors/Mk/run", M{}}, {"processors/Dk/run", M{}},
			} {
				code, m, raw := call(clerk, "POST", x.p, x.body)
				if info, _ := m["info"].(M); code != http.StatusConflict || m["code"] != "unique_violation" || info["restricted"] != true {
					t.Errorf("%s: %d %s", x.p, code, raw)
				}
				closed(x.p, raw)
			}

			cfg, err := loadAuthConfig(srv.AuthPath)
			if err != nil {
				t.Fatal(err)
			}
			p := srv.newPrincipal("huclerk", cfg.Users["huclerk"])
			a := &aiAction{ID: uuid.NewString(), User: p.Name, UserID: p.id, Kind: "create", Object: "Catalog.Items", Status: aiActionPending, Body: item, CreatedAt: time.Now()}
			if err := srv.saveAIAction(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			a, _, err = srv.decideAIAction(context.Background(), a.ID, p, "confirm") // çat va Telegram tugmasi uçun umumiy
			if err != nil || a.Status != aiActionFailed || a.Error == "" {
				t.Fatalf("SI amali: %v %+v", err, a)
			}
			closed("SI amali", a.Error)
		})
	}
}
