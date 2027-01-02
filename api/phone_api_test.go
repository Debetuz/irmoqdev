package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/sip"
	"github.com/Debetuz/irmoqdev/internal/vault"
	"github.com/Debetuz/irmoqdev/internal/ws"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// put - liniya sozlamasini saqlaydi; javob matni ham qaytadi (sir qidiriş uçun).
func (b *phoneBench) put(body map[string]any) (int, map[string]any, string) {
	b.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest("PUT", b.ts.URL+"/api/v1/phone/lines/sales", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	text, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(text, &out)
	return resp.StatusCode, out, string(text)
}

func (b *phoneBench) lines() map[string]any {
	b.t.Helper()
	resp, out := doJSON(b.t, "GET", b.ts.URL+"/api/v1/phone/lines", nil)
	if resp.StatusCode != 200 {
		b.t.Fatalf("%d %v", resp.StatusCode, out)
	}
	return out["lines"].([]any)[0].(map[string]any)
}

func infoPhone(out map[string]any) string {
	info, _ := out["info"].(map[string]any)
	return fmt.Sprint(info["phone"])
}

// TestPhoneAPI_Settings - sozlama saqlanadi, sirlar qaytarilmaydi va bazada oçiq turmaydi.
func TestPhoneAPI_Settings(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	if err := b.srv.phoneSaveConfig(context.Background(), "sales", phoneConfig{}); err != nil {
		t.Fatal(err)
	}
	if l := b.lines(); l["enabled"] != false || l["state"] != phoneOff || l["password_set"] != false || fmt.Sprint(l["limits"]) != fmt.Sprint(map[string]any{"call_minutes": 10, "day_minutes": 60, "number_minutes": 15, "number_calls": 5, "hidden_minutes": 20, "day_cost": "", "keep_days": 90}) {
		t.Fatalf("yangi liniya: %v", l)
	}
	full := map[string]any{"enabled": true, "host": "sip.example.uz", "user": "712000000", "password": "sir-parol", "key": "sir-kalit", "own": []string{"+998 71 200-00-01"}, "limits": map[string]any{"day_minutes": 30, "day_cost": "2.5"}}
	code, out, text := b.put(full)
	if code != 200 || out["password_set"] != true || out["key_set"] != true || fmt.Sprint(out["own"]) != "[+998712000001]" || strings.Contains(text, "sir-") {
		t.Fatalf("%d %s", code, text)
	}
	raw, _, _ := b.srv.Store.(storage.SettingsStore).Setting(context.Background(), settingPhonePrefix+"sales")
	if strings.Contains(raw, "sir-") || !strings.Contains(raw, "sip.example.uz") {
		t.Fatalf("bazadagi sozlama: %s", raw)
	}
	cfg, _ := b.srv.phoneConfig(context.Background(), "sales")
	if p, k, err := b.srv.phoneUnseal("sales", cfg); p != "sir-parol" || k != "sir-kalit" || err != nil {
		t.Fatalf("%q %q %v", p, k, err)
	}
	// Berilmagan maydon özgarmaydi (liniya yoqilgani ham), böş parol - öçiriladi.
	if code, out, text := b.put(map[string]any{"voice": "Kore"}); code != 200 || out["enabled"] != true || out["voice"] != "Kore" {
		t.Fatalf("%d %s", code, text)
	}
	if code, out, text := b.put(map[string]any{"enabled": false, "voice": "Puck"}); code != 200 || out["host"] != "sip.example.uz" || out["key_set"] != true || out["voice"] != "Puck" || out["limits"].(map[string]any)["day_cost"] != "2.5" {
		t.Fatalf("%d %s", code, text)
	}
	// Çeklov va narx ham maydonma-maydon.
	if code, out, text := b.put(map[string]any{"limits": map[string]any{"number_calls": 3}, "prices": map[string]any{"audio_in": "4"}}); code != 200 || fmt.Sprint(out["limits"]) != fmt.Sprint(map[string]any{"call_minutes": 10, "day_minutes": 30, "number_minutes": 15, "number_calls": 3, "hidden_minutes": 20, "day_cost": "2.5", "keep_days": 90}) {
		t.Fatalf("%d %s", code, text)
	}
	if code, out, text := b.put(map[string]any{"limits": map[string]any{"day_minute": 3}}); code != 400 || infoPhone(out) != "limits" {
		t.Fatalf("nomaʼlum çeklov: %d %s", code, text)
	}
	if code, out, text := b.put(map[string]any{"password": ""}); code != 200 || out["password_set"] != false || out["key_set"] != true {
		t.Fatalf("%d %s", code, text)
	}
}

// TestPhoneAPI_Refused - notöğri sozlama saqlanmaydi, sababi kod bilan aytiladi.
func TestPhoneAPI_Refused(t *testing.T) {
	b := newPhoneBench(t, false, func(fs fstest.MapFS) {
		fs["app.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(phoneApp, `    prices: {audio_in: "3", text_in: "0.75", audio_out: "12", text_out: "4.5"}`+"\n", "", 1))}
	})
	if err := b.srv.phoneSaveConfig(context.Background(), "sales", phoneConfig{}); err != nil {
		t.Fatal(err)
	}
	with := func(kv ...any) map[string]any {
		m := map[string]any{"enabled": true, "host": "sip.example.uz", "user": "712000000", "password": "p", "key": "k"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	lim := func(k string, v any) map[string]any { return map[string]any{k: v} }
	for _, c := range []struct {
		body map[string]any
		want string
	}{
		{with("host", "sip.example.uz/x"), "host"}, {with("host", "http://a"), "host"}, {with("user", "a b"), "user"}, {with("user", "a\r\nX: 1"), "user"}, {with("password", "a\r\nb"), "password"},
		{with("own", []string{"1"}), "own"}, {with("model", "a?key=1"), "model"}, {with("voice", "a b"), "voice"},
		{with("limits", lim("day_minutes", 1441)), "limits"}, {with("limits", lim("call_minutes", -1)), "limits"},
		{with("limits", lim("day_cost", "abc")), "day_cost"}, {with("limits", lim("day_cost", "-1")), "day_cost"}, {with("limits", lim("day_cost", "1")), "need_prices"},
		{with("prices", map[string]any{"audio_in": "x"}), "prices"}, {with("notify_to", "role:Nobody"), "notify_to"}, {with("notify_to", "nobody"), "notify_to"},
		{with("host", ""), "need_login"}, {with("password", ""), "need_login"}, {with("key", ""), "need_key"},
	} {
		code, out, text := b.put(c.body)
		if code != 400 || infoPhone(out) != c.want {
			t.Errorf("%v: %d %s", c.body, code, text)
		}
	}
	if cfg, _ := b.srv.phoneConfig(context.Background(), "sales"); cfg.Enabled || cfg.Host != "" {
		t.Fatalf("saqlanib qolgan: %+v", cfg)
	}
	if code, _, text := b.put(with("notify_to", "role:admin", "prices", map[string]any{"audio_in": "3", "text_in": "0.75", "audio_out": "12", "text_out": "4.5"}, "limits", lim("day_cost", "1"))); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	// Baza boşqa kompyuterga köçdi: sirlar oçilmaydi, qayta kiritişni söraydi.
	v, err := vault.Open(filepath.Join(t.TempDir(), "other.key"))
	if err != nil {
		t.Fatal(err)
	}
	b.srv.phone().vault = v
	if got := b.lines(); got["secrets_lost"] != true || got["secrets_why"] != "other_key" {
		t.Fatalf("secrets_lost = %v, secrets_why = %v", got["secrets_lost"], got["secrets_why"])
	}
	if code, out, text := b.put(map[string]any{"enabled": true}); code != 400 || infoPhone(out) != "secrets" {
		t.Fatalf("%d %s", code, text)
	}
	if code, _, text := b.put(with()); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
}

// TestPhoneAPI_Place - boşqa bazada yoqilgan liniya (nusxa) tasdiqsiz yoqilmaydi.
func TestPhoneAPI_Place(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.config(func(c *phoneConfig) { c.Place = "asosiy" })
	code, out, text := b.put(map[string]any{"enabled": true})
	if code != 409 || out["code"] != "confirm_required" || infoPhone(out) != "place" {
		t.Fatalf("%d %s", code, text)
	}
	if code, _, text := b.put(map[string]any{"enabled": true, "confirm_place": true}); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	place, _ := b.srv.Store.(storage.CallStore).BasePlace(context.Background())
	if cfg, _ := b.srv.phoneConfig(context.Background(), "sales"); cfg.Place != place {
		t.Fatalf("%q", cfg.Place)
	}
}

// TestPhoneAPI_Busy - suhbat paytida ulaniş maʼlumoti özgarmaydi, çeklov özgaradi, liniyani öçirsa böladi.
func TestPhoneAPI_Busy(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	o := newPhoneOperator(t)
	b.startLine(o, nil)
	waitLine(t, b.srv, sip.StateOK)
	rtp, status := o.call("busy1", "901234567")
	if status != 200 {
		t.Fatalf("%d", status)
	}
	stop := make(chan struct{})
	defer close(stop)
	go o.talk(rtp, stop)
	b.ai.Accept(t)
	if l := b.lines(); l["talking"] != true || l["state"] != sip.StateOK {
		t.Fatalf("%v", l)
	}
	before := b.srv.phoneLine("sales")
	if code, out, text := b.put(map[string]any{"enabled": true, "user": "boshqa"}); code != 409 || out["code"] != "phone_busy" {
		t.Fatalf("%d %s", code, text)
	}
	if code, _, text := b.put(map[string]any{"enabled": true, "limits": map[string]any{"day_minutes": 45}}); code != 200 || b.srv.phoneLine("sales") != before {
		t.Fatalf("çeklov liniyani uzdi: %d %s", code, text)
	}
	if code, out, text := b.put(map[string]any{"enabled": false}); code != 200 || out["state"] != phoneOff {
		t.Fatalf("%d %s", code, text)
	}
	waitLine(t, b.srv, phoneOff)
}

// TestPhoneAPI_Test - kalit tekşiruvi suhbatsiz.
func TestPhoneAPI_Test(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	resp, out := doJSON(t, "POST", b.ts.URL+"/api/v1/phone/lines/sales/test", nil)
	if resp.StatusCode != 200 || out["ok"] != true {
		t.Fatalf("%d %v", resp.StatusCode, out)
	}
	// Operator paroli oçilmasa ham (baza köçgan) kalitni sinaş mumkin.
	b.config(func(c *phoneConfig) { c.Password = strings.Replace(c.Password, "enc:v1:", "enc:v1:00", 1) })
	if resp, out := doJSON(t, "POST", b.ts.URL+"/api/v1/phone/lines/sales/test", nil); resp.StatusCode != 200 || out["ok"] != true {
		t.Fatalf("%d %v", resp.StatusCode, out)
	}
	b.srv.phone().liveURL = "ws://127.0.0.1:1"
	resp, out = doJSON(t, "POST", b.ts.URL+"/api/v1/phone/lines/sales/test", nil)
	if resp.StatusCode != 200 || out["ok"] != false || out["kind"] != "network" || strings.Contains(fmt.Sprint(out), "AIza-test") {
		t.Fatalf("%d %v", resp.StatusCode, out)
	}
}

// dialTalk - brauzer örniga: öz sahifasidan (Origin) ulanadi.
func (b *phoneBench) dialTalk(query, origin string) (*ws.Conn, error) {
	h := http.Header{}
	h.Set("Origin", origin)
	return ws.Dial(context.Background(), "ws"+strings.TrimPrefix(b.ts.URL, "http")+"/api/v1/phone/lines/sales/talk"+query, h)
}

// TestPhoneAPI_Microphone - operatorsiz sinov: ovoz ikki tomonga ötadi, qönğiroq jurnalga "sinov" bölib yoziladi.
func TestPhoneAPI_Microphone(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.config(func(c *phoneConfig) { c.Enabled = false })
	if c, err := b.dialTalk("", "http://evil.example"); err == nil {
		c.CloseNow()
		t.Fatal("boşqa sayt sahifasi ulandi")
	}
	c, err := b.dialTalk("?phone=%2B998901234567", b.ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	ai := b.ai.Accept(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if text, data, err := c.Read(ctx); !text || string(data) != "ok" || err != nil {
		t.Fatalf("%v %q %v", text, data, err)
	}
	if _, err := b.dialTalk("", b.ts.URL); err == nil {
		t.Fatal("ikkinçi sinov")
	}
	frame := make([]byte, 320)
	for i := range 160 {
		binary.LittleEndian.PutUint16(frame[2*i:], uint16(int16(8000-16000*(i/20%2))))
	}
	go func() {
		for ctx.Err() == nil && c.Write(ctx, false, frame) == nil {
			time.Sleep(20 * time.Millisecond)
		}
	}()
	pcm := make([]int16, 12000) // 0,5 s, 500 Hz
	for i := range pcm {
		pcm[i] = int16(8000 - 16000*(i/24%2))
	}
	ai.Say("Salom", pcm)
	loud := false
	for !loud || len(ai.Heard()) == 0 { // ikkala tomon ham eşitildi
		text, data, err := c.Read(ctx)
		if text || err != nil || len(data) != 320 {
			t.Fatalf("%v %d %v", text, len(data), err)
		}
		for i := 0; i < len(data); i += 2 {
			if v := int16(binary.LittleEndian.Uint16(data[i:])); v > 1000 || v < -1000 {
				loud = true
			}
		}
	}
	if b.srv.phoneLine("sales") != nil {
		t.Fatal("liniya işga tuşmagan bölişi kerak")
	}
	c.Close(ws.CodeNormal, "")
	deadline := time.Now().Add(10 * time.Second)
	for {
		list, err := b.srv.Store.(storage.CallStore).ListCalls(context.Background(), storage.PhoneCallFilter{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(list) == 1 && list[0].EndReason == sip.EndCaller {
			if !list[0].Test || list[0].Phone != "998901234567" {
				t.Fatalf("%+v", list[0])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("jurnal: %+v", list)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestPhoneAPI_Journal - jurnal: filtr, sahifa, suhbat matni; huquqlar.
func TestPhoneAPI_Journal(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	cs, now := b.srv.Store.(storage.CallStore), time.Now().UTC()
	for i := range 5 {
		if err := cs.SaveCall(context.Background(), storage.PhoneCallRecord{ID: fmt.Sprint("c", i), Line: "sales", Phone: fmt.Sprint("99890000000", i), StartedAt: now.Add(-time.Duration(i) * time.Hour), Seconds: 60, Cost: "0.05", EndReason: "robot",
			Detail: `{"trust":"network","texts":[{"at":1,"who":"robot","text":"Salom"}]}`}); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) (int, map[string]any) {
		t.Helper()
		resp, out := doJSON(t, "GET", b.ts.URL+"/api/v1/phone/calls"+path, nil)
		return resp.StatusCode, out
	}
	ids := func(out map[string]any) (s string) {
		for _, c := range out["calls"].([]any) {
			s += c.(map[string]any)["id"].(string) + " "
			if c.(map[string]any)["detail"] != nil {
				t.Fatal("röyxatda suhbat matni bor")
			}
		}
		return s + fmt.Sprint(out["more"])
	}
	for path, want := range map[string]string{"": "c0 c1 c2 c3 c4 false", "?limit=2": "c0 c1 true", "?limit=2&offset=4": "c4 false", "?phone=%2B998%2090%20000%2000%2003": "c3 false",
		"?line=sales&from=" + now.Add(-90*time.Minute).Format(time.RFC3339): "c0 c1 false", "?line=boshqa": "false"} {
		if code, out := get(path); code != 200 || ids(out) != want {
			t.Errorf("%s: %d %v", path, code, out)
		}
	}
	for _, path := range []string{"?limit=0", "?limit=100000", "?offset=-1", "?from=kecha"} {
		if code, _ := get(path); code != 400 {
			t.Errorf("%s: %d", path, code)
		}
	}
	code, out := get("/c1")
	if code != 200 || !strings.Contains(fmt.Sprint(out["detail"]), "Salom") || out["call"].(map[string]any)["phone"] != "998900000001" {
		t.Fatalf("%d %v", code, out)
	}
	if code, _ := get("/yoq"); code != 404 {
		t.Fatalf("%d", code)
	}
	if u := b.lines()["usage"].(map[string]any); fmt.Sprintf("%v %v %v", u["calls"], u["seconds"], u["cost"]) != "5 300 0.25" {
		t.Fatalf("%v", u)
	}
}

// TestPhoneAPI_Rights - sozlama faqat administratorga, jurnal phone_calls ruxsati borga.
func TestPhoneAPI_Rights(t *testing.T) {
	req := func(method, path string) *http.Request {
		r, _ := http.NewRequest(method, "http://x/api/v1/"+path, nil)
		return r
	}
	b := newPhoneBench(t, false, nil)
	who := func(role string) *principal {
		return &principal{Name: "u", Roles: []string{role}, defs: []*metadata.RoleDef{b.srv.reg().Roles[role]}}
	}
	for _, c := range []struct {
		method, path string
		ok           bool
	}{{"GET", "phone/calls", true}, {"GET", "phone/calls/c1", true}, {"GET", "phone/lines", false}, {"PUT", "phone/lines/sales", false}, {"POST", "phone/lines/sales/test", false}, {"GET", "phone/lines/sales/talk", false}} {
		if got := authorize(req(c.method, c.path), who("Listener")); got != c.ok {
			t.Errorf("Listener %s %s: %v", c.method, c.path, got)
		}
		if authorize(req(c.method, c.path), who("Outsider")) {
			t.Errorf("Outsider %s %s", c.method, c.path)
		}
	}
}

// TestPhoneAPI_KeyFile - kalit fayli oçilmay qolsa (Windows paroli almaştirilgan) sababi aytiladi, parol va kalit qayta kiritilsa
// fayl yangilanadi; faylni qölda öçiriş kerak emas (O208).
func TestPhoneAPI_KeyFile(t *testing.T) {
	b := newPhoneBench(t, false, nil)
	b.config(nil)
	file := b.srv.SecretFile
	if err := os.WriteFile(file, []byte("oçilmaydigan"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.srv.phone().vault = nil // dastur qayta oçildi
	if got := b.lines(); got["secrets_lost"] != true || got["secrets_why"] != "key_file" {
		t.Errorf("secrets_lost = %v, secrets_why = %v", got["secrets_lost"], got["secrets_why"])
	}
	if code, out, text := b.put(map[string]any{"enabled": true}); code != 400 || infoPhone(out) != "vault" {
		t.Errorf("%d %s", code, text)
	}
	if code, out, text := b.put(map[string]any{"password": "yangi"}); code != 400 || infoPhone(out) != "secrets" { // ikkinçisi hali eski
		t.Errorf("%d %s", code, text)
	}
	if code, _, text := b.put(map[string]any{"password": "yangi", "key": "AIza-yangi"}); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	b.srv.phone().vault = nil
	cfg, _ := b.srv.phoneConfig(context.Background(), "sales")
	if p, k, err := b.srv.phoneUnseal("sales", cfg); p != "yangi" || k != "AIza-yangi" || err != nil {
		t.Fatalf("%q %q %v", p, k, err)
	}
	if got := b.lines(); got["secrets_lost"] != false || got["secrets_why"] != nil {
		t.Errorf("sirlar oçildi, belgi qoldi: %v %v", got["secrets_lost"], got["secrets_why"])
	}
	// Eski qator fayldan öçirilmaydi.
	if now, _ := os.ReadFile(file); !bytes.HasPrefix(now, []byte("oçilmaydigan\n")) {
		t.Errorf("%s", now)
	}
}
