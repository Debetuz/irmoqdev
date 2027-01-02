package api

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/metadata"
)

// SI asbobi taşqi tizimga foydalanuvçi tasdig'isiz heç narsa yubormaydi (O143). Amal tayyorlanayotganda skript oxirigaça yurar va
// undagi http.post / http.call darhol ketardi: tölov "Tasdiqlaş" bosilmasdan yuborilib, bosilganda ikkinçi marta ketardi.
func TestSQLite_AIToolNoExternalBeforeConfirm(t *testing.T) {
	var mu sync.Mutex
	var got []string
	var rate atomic.Value
	rate.Store("12700")
	ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+string(b))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"rate":"` + rate.Load().(string) + `"}`))
	}))
	defer ext.Close()
	sent := func() string {
		mu.Lock()
		defer mu.Unlock()
		s := strings.Join(got, "; ")
		got = nil
		return s
	}
	proc := func(name, mode, extra, script string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("kind: processor\nname: " + name + "\nparams:\n  - {name: title, type: string, length: 100}\nai_tool:\n  description: \"d\"\n  mode: " + mode + "\n" + extra +
			"script_inline: |\n  " + strings.ReplaceAll(script, "\n", "\n  ") + "\n")}
	}
	const pay = "rate := http.call(\"bank\", \"GET\", \"/rate\")\nhttp.call(\"bank\", \"POST\", \"/pay?key=1\", {to: params.title, rate: rate.json.rate})\ncatalogs.Clients.add({title: params.title})\nlog(\"paid\")"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml":                 &fstest.MapFile{Data: []byte("kind: app\nhttp_endpoints:\n  - {name: bank}\n  - {name: soliq}\n  - {name: legacy, changes_data: true}\nmailboxes:\n  - {name: ORDERS}\nhttp_allowed_domains: [\"127.0.0.1\"]\n")},
		"catalogs/clients.yaml":    aiToolsFS["catalogs/clients.yaml"],
		"processors/pay.yaml":      proc("Pay", "write", "", pay),
		"processors/post.yaml":     proc("Post", "write", "", "http.post(\""+ext.URL+"/direct\", \"to=\" + params.title)"),
		"processors/readpay.yaml":  proc("ReadPay", "read", "", pay),
		"processors/rate.yaml":     proc("Rate", "read", "", "log(http.call(\"bank\", \"get\", \"/rate\").json.rate)"),
		"processors/order.yaml":    proc("Order", "write", "", "http.call(\"bank\", \"PUT\", \"/order/\" + http.call(\"bank\", \"GET\", \"/rate\").json.rate)\nhttp.call(\"bank\", \"POST\", \"/done\")"),
		"processors/legacyr.yaml":  proc("LegacyR", "read", "", "log(http.call(\"LEGACY\", \"GET\", \"/pay?sum=1\").status)"),
		"processors/legacyw.yaml":  proc("LegacyW", "write", "", "http.call(\"legacy\", \"GET\", \"/pay?sum=1\")"),
		"processors/transfer.yaml": proc("Transfer", "write", "", "http.call(\"legacy\", \"GET\", \"/pay?sum=\" + http.call(\"bank\", \"GET\", \"/rate\").json.rate)"),
		"processors/nowhere.yaml":  proc("Nowhere", "write", "", "http.call(\"soliq\", \"POST\", \"/x\")"),
		"processors/letters.yaml":  proc("Letters", "read", "", "mail.receive(\"ORDERS\", {mark_seen: true})"),
		"processors/inbox.yaml":    proc("Inbox", "read", "", "mail.receive(\"ORDERS\")"),
		"processors/staged.yaml":   proc("Staged", "write", "result:\n  - {name: title, type: string, length: 100}\n", "result.add(\"a\", {title: params.title})\nif !preview { http.call(\"bank\", \"POST\", \"/staged\", {}) }"),
		"processors/careless.yaml": proc("Careless", "write", "result:\n  - {name: title, type: string, length: 100}\n", "result.add(\"a\", {title: params.title})\nhttp.call(\"bank\", \"DELETE\", \"/careless\")"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	fake := &scriptedAI{}
	ts := testServerSQLiteReg(t, reg, func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC) },
		func(s *Server) { s.AIClient = func(llm.Config) (llm.Client, error) { return fake, nil } })
	base := ts.URL + "/api/v1"
	for path, body := range map[string]map[string]any{
		"/ai/settings":           {"enabled": true, "protocol": "anthropic", "model": "claude-opus-5-5", "api_key": "k"},
		"/http-endpoints/bank":   {"url": ext.URL},
		"/http-endpoints/legacy": {"url": ext.URL},
		"/mailboxes/ORDERS":      {"protocol": "imap", "host": "127.0.0.1", "port": 1, "security": "none", "user": "u", "password": "p", "timeout_sec": 2},
	} {
		if resp, b := doJSON(t, http.MethodPut, base+path, body); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, b)
		}
	}
	tool := func(name string) (string, []any) {
		t.Helper()
		fake.calls = [][2]string{{"proc_" + name, `{"title": "Karimov"}`}}
		resp, b := doJSON(t, http.MethodPost, base+"/ai/chat", map[string]any{"lang": "ru", "messages": []map[string]any{{"role": "user", "text": "?"}}})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("chat: %d %v", resp.StatusCode, b)
		}
		acts, _ := b["actions"].([]any)
		return b["text"].(string), acts
	}
	confirm := func(a any) {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPost, base+"/ai/actions/"+a.(map[string]any)["id"].(string)+"/confirm", nil); resp.StatusCode != http.StatusOK || b["status"] != "done" {
			t.Fatalf("confirm: %d %v", resp.StatusCode, b)
		}
	}

	// write: tayyorlaşda faqat öqiş; amalda foydalanuvçi nimani tasdiqlayotgani yozilgan (sörov qatorisiz).
	text, acts := tool("Pay")
	if s := sent(); s != "GET /rate " {
		t.Errorf("tasdiqdan oldin taşqi tizimga ketdi: %q", s)
	}
	if len(acts) != 1 || acts[0].(map[string]any)["summary"] != "POST bank /pay" || !strings.Contains(text, "POST bank") || !strings.Contains(text, "Nothing was sent") || strings.Contains(text, "/pay") {
		t.Fatalf("amal: %v %s", acts, text)
	}
	confirm(acts[0])
	if s := sent(); s != `GET /rate ; POST /pay?key=1 {"rate":"12700","to":"Karimov"}` {
		t.Errorf("tasdiqdan keyin: %q", s)
	}
	if _, list := doJSONArray(t, http.MethodGet, base+"/catalogs/Clients", nil); len(list) != 1 {
		t.Errorf("mijozlar: %v", list)
	}
	// http.post ham şunday; uning manzilida domen körinadi, yöli va kaliti yöq.
	if _, acts = tool("Post"); len(acts) != 1 || acts[0].(map[string]any)["summary"] != "POST 127.0.0.1" || sent() != "" {
		t.Fatalf("http.post: %v", acts)
	}
	confirm(acts[0])
	if s := sent(); s != "POST /direct to=Karimov" {
		t.Errorf("http.post tasdiqdan keyin: %q", s)
	}
	// read: taşqi tizimni özgartirolmaydi, öqiydi.
	if text, acts = tool("ReadPay"); len(acts) != 0 || sent() != "GET /rate " || !strings.Contains(text, "mode: read") || strings.Contains(text, "/pay") {
		t.Errorf("read: %s %v", text, acts)
	}
	if text, _ = tool("Rate"); !strings.Contains(text, "12700") {
		t.Errorf("read GET: %s", text)
	}
	// Natija jadvalli asbob: öqiş bosqiçida yubormasa - avvalgidek; yuborsa - amal tayyorlanmaydi va sababi aytiladi.
	sent()
	if _, acts = tool("Staged"); len(acts) != 1 || sent() != "" {
		t.Fatalf("staged: %v", acts)
	}
	confirm(acts[0])
	if s := sent(); s != "POST /staged {}" {
		t.Errorf("staged tasdiqdan keyin: %q", s)
	}
	if text, acts = tool("Careless"); len(acts) != 0 || sent() != "" || !strings.Contains(text, "!preview") || strings.Contains(text, "/careless") {
		t.Errorf("careless: %s %v", text, acts)
	}

	// Foydalanuvçi körgan sörov özgarmagan bölsa ketadi, keyingilari ham; özgargan bölsa heç narsa yuborilmaydi.
	if _, acts = tool("Order"); len(acts) != 1 || acts[0].(map[string]any)["summary"] != "PUT bank /order/12700" {
		t.Fatalf("order: %v", acts)
	}
	confirm(acts[0])
	if s := sent(); s != "GET /rate ; GET /rate ; PUT /order/12700 ; POST /done " {
		t.Errorf("order tasdiqdan keyin: %q", s)
	}
	_, acts = tool("Order")
	rate.Store("99999")
	sent()
	if _, b := doJSON(t, http.MethodPost, base+"/ai/actions/"+acts[0].(map[string]any)["id"].(string)+"/confirm", nil); b["status"] != "failed" || !strings.Contains(fmt.Sprint(b["error"]), "/order/99999") {
		t.Errorf("özgargan sörov: %v", b)
	}
	if s := sent(); s != "GET /rate " {
		t.Errorf("tasdiqlanmagan sörov ketdi: %q", s)
	}
	// changes_data manzilida GET ham özgartiradi (O241): read - rad, write - tasdiqdan keyin. Odam özi işga tuşirsa çeklov yöq.
	if text, acts = tool("LegacyR"); len(acts) != 0 || sent() != "" || !strings.Contains(text, "mode: read") || strings.Contains(text, "/pay") {
		t.Errorf("özgartiradigan manzil, read: %s %v", text, acts)
	}
	if text, acts = tool("LegacyW"); len(acts) != 1 || sent() != "" || acts[0].(map[string]any)["summary"] != "GET legacy /pay?sum=1" || strings.Contains(text, "sum=") {
		t.Fatalf("özgartiradigan manzil, write: %s %v", text, acts)
	}
	confirm(acts[0])
	if s := sent(); s != "GET /pay?sum=1 " {
		t.Errorf("özgartiradigan manzil, tasdiqdan keyin: %q", s)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/processors/LegacyR/run", map[string]any{"params": map[string]any{"title": "x"}}); resp.StatusCode != http.StatusOK || sent() != "GET /pay?sum=1 " {
		t.Errorf("qölda işga tuşiriş: %d %v", resp.StatusCode, b)
	}
	// Bunday manzilda maʼlumot sörov qatorida: foydalanuvçi uni köradi, tasdiqdan keyin özgarsa heç narsa ketmaydi.
	rate.Store("100")
	if text, acts = tool("Transfer"); len(acts) != 1 || acts[0].(map[string]any)["summary"] != "GET legacy /pay?sum=100" || strings.Contains(text, "sum=") {
		t.Fatalf("tölov summasi: %s %v", text, acts)
	}
	rate.Store("999999")
	sent()
	if _, b := doJSON(t, http.MethodPost, base+"/ai/actions/"+acts[0].(map[string]any)["id"].(string)+"/confirm", nil); b["status"] != "failed" || !strings.Contains(fmt.Sprint(b["error"]), "sum=999999") {
		t.Errorf("summa özgargan: %v", b)
	}
	if s := sent(); s != "GET /rate " {
		t.Errorf("tasdiqlanmagan summa ketdi: %q", s)
	}
	// Sozlanmagan manzil tasdiqqa taklif qilinmaydi.
	if text, acts = tool("Nowhere"); len(acts) != 0 || !strings.Contains(text, "sozlanmagan") {
		t.Errorf("nowhere: %s %v", text, acts)
	}
	// Xatni öqilgan deb belgilaş - özgariş: jim taşlanmaydi. Oddiy öqiş esa ulanişgaça boradi.
	if text, acts = tool("Letters"); len(acts) != 0 || !strings.Contains(text, "mode: read") || !strings.Contains(text, "mark_seen") {
		t.Errorf("letters: %s %v", text, acts)
	}
	if text, _ = tool("Inbox"); strings.Contains(text, "mode: read") {
		t.Errorf("inbox: %s", text)
	}
}
