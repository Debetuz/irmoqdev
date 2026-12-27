package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// ---- notify(...) ----

func notifyBindReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml":             &fstest.MapFile{Data: []byte("kind: app\ntelegram_bots:\n  - {name: staff, link: users, notify: true}\n")},
		"processors/tell.yaml": &fstest.MapFile{Data: []byte("kind: processor\nname: Tell\nparams:\n  - {name: who, type: string, length: 20}\nscript_inline: |\n  notify(params.who, \"salom\")\n")},
		"processors/send.yaml": &fstest.MapFile{Data: []byte("kind: processor\nname: Send\nparams:\n  - {name: who, type: string, length: 20}\nscript_inline: |\n  telegram.send(\"staff\", params.who, \"salom\")\n")},
		"roles/keeper.yaml":    &fstest.MapFile{Data: []byte("kind: role\nname: Keeper\npermissions:\n  processors: {\"*\": [run]}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_NotifyAccount(t *testing.T) {
	e := newBindEnv(t, func(mod func(*Server)) *httptest.Server { return testServerSQLiteReg(t, notifyBindReg(t), nil, mod) })
	ali, big, vali := e.user("ali", "Keeper"), e.user("Ali", "Keeper"), e.user("vali", "Keeper")
	names := []string{"ali", "Ali", "vali"}
	var chs []<-chan sseEvent
	for _, tok := range []string{ali, big, vali} {
		ch, closeFn := sseOpen(t, e.ts.URL, tok)
		defer closeFn()
		chs = append(chs, ch)
	}
	for _, c := range []struct {
		to   string
		want []string
	}{
		{"ali", []string{"ali"}},
		{"Ali", []string{"Ali"}},
		{"VALI", nil}, // bunday login yöq: öxşaşiga ham bormaydi
		{"role:keeper", names},
		{"*", names},
	} {
		e.call("POST", "processors/Tell/run", e.admin, map[string]any{"params": map[string]any{"who": c.to}}, http.StatusOK)
		var got []string
		for i, ch := range chs {
			if sseKinds(ch, "notify") > 0 {
				got = append(got, names[i])
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("notify(%q): %v oldi, kutilgan %v", c.to, got, c.want)
		}
	}
}

// Telegram çati ham hisobga bog'langan: begona, töxtatilgan yoki qayta yaratilgan hisob nomidan heç narsa olmaydi.
func TestSQLite_TelegramAccount(t *testing.T) {
	e := newBindEnv(t, func(mod func(*Server)) *httptest.Server { return testServerSQLiteReg(t, notifyBindReg(t), nil, mod) })
	ctx := context.Background()
	def := e.srv.reg().TelegramBot("staff")
	ali, big := e.user("ali", "Keeper"), e.user("Ali", "Keeper")
	e.legacy("vali", "Keeper")
	link := func(chat, token string) {
		t.Helper()
		code, _ := e.call("POST", "telegram/me/link-code", token, map[string]any{"bot": "staff"}, http.StatusOK)["code"].(string)
		e.srv.tgLinkByCode(ctx, def, chat, tgUser{FirstName: "Chat " + chat}, code)
	}
	link("1", ali)
	link("2", big)
	if err := e.srv.tgLinkPut(ctx, &tgLink{Bot: "staff", Chat: "3", Target: "vali"}); err != nil { // eski versiyada bog'langan
		t.Fatal(err)
	}
	seen := map[string]bool{}
	chats := func() []string {
		t.Helper()
		list, err := e.srv.Store.(storage.OutboxStore).ListOutbox(ctx, storage.OutboxFilter{Limit: 500})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range list {
			var p tgPayload
			if err := json.Unmarshal([]byte(m.Body), &p); err != nil {
				t.Fatal(err)
			}
			if !seen[m.ID] && len(p.Text) > 0 {
				out = append(out, p.Chat)
			}
			seen[m.ID] = true
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	check := func(what, proc, to string, want ...string) {
		t.Helper()
		chats()
		e.call("POST", "processors/"+proc+"/run", e.admin, map[string]any{"params": map[string]any{"who": to}}, http.StatusOK)
		if got := chats(); !slices.Equal(got, want) {
			t.Errorf("%s: %s(%q) %v çatlariga ketdi, kutilgan %v", what, proc, to, got, want)
		}
	}
	broadcast := func(what string, all bool, to []string, want ...string) {
		t.Helper()
		msgs, _, _, err := e.srv.tgBroadcastPlan(ctx, businesslogic.TelegramBroadcast{ID: "b", Bot: "staff", All: all, To: to,
			Message: businesslogic.TelegramSend{Bot: "staff", Text: "x"}}, "test")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range msgs {
			var p tgPayload
			_ = json.Unmarshal([]byte(m.Body), &p)
			got = append(got, p.Chat)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: ommaviy yuboriş %v ga ketdi, kutilgan %v", what, got, want)
		}
	}
	mine := func(what, token string, want int) {
		t.Helper()
		b := e.call("GET", "telegram/me", token, nil, http.StatusOK)["bots"].([]any)[0].(map[string]any)
		if n := len(b["links"].([]any)); n != want {
			t.Errorf("%s: %d ta çat körinadi, kutilgan %d", what, n, want)
		}
	}
	for _, proc := range []string{"Tell", "Send"} {
		check("ikki nom", proc, "ali", "1")
		check("ikki nom", proc, "Ali", "2")
		check("eski bog'laniş", proc, "vali", "3")
		check("yöq login", proc, "VALI")
	}
	check("hamma", "Tell", "*", "1", "2", "3")
	check("rol", "Tell", "role:keeper", "1", "2", "3")
	broadcast("ikki nom", false, []string{"ali", "vali"}, "1", "3")
	broadcast("hamma", true, nil, "1", "2", "3")
	mine("ali", ali, 1)
	mine("Ali", big, 1)

	// Töxtatilgan hisob xabar olmaydi, qayta yoqilsa oladi.
	e.call("PUT", "users/Ali", e.admin, map[string]any{"disabled": true}, http.StatusOK)
	check("töxtatilgan", "Tell", "*", "1", "3")
	check("töxtatilgan", "Send", "Ali")
	broadcast("töxtatilgan", true, nil, "1", "3")
	e.call("PUT", "users/Ali", e.admin, map[string]any{"disabled": false}, http.StatusOK)
	check("qayta yoqilgan", "Tell", "Ali", "2")

	// Bog'laniş tozalanmay qolsa ham (auth.json qölda özgartirilgan) yangi hisobga ötmaydi.
	for _, c := range []struct{ name, chat string }{{"ali", "1"}, {"vali", "3"}} {
		l, err := e.srv.tgLinkGet(ctx, "staff", c.chat)
		if err != nil || l == nil {
			t.Fatal(c, l, err)
		}
		if _, ok := e.srv.tgPrincipal(l); !ok {
			t.Errorf("%s: öz çati tanilmadi", c.name)
		}
		tok := e.again(c.name, "Keeper")
		if err := e.srv.tgLinkPut(ctx, l); err != nil {
			t.Fatal(err)
		}
		if _, ok := e.srv.tgPrincipal(l); ok {
			t.Errorf("yangi %s: eski çat uning huquqini oldi", c.name)
		}
		check("yangi "+c.name, "Tell", c.name)
		check("yangi "+c.name, "Send", c.name)
		mine("yangi "+c.name, tok, 0)
	}
	check("hamma, eski çatlarsiz", "Tell", "*", "2")
}
