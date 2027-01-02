package launcher

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Launcher oçiq turganda foydalanuvçi kirgan boşqa sayt uni boşqara olmasin (O142): baza qöşiş, işga tuşiriş va Launcher parolini
// qöyiş - hammasi brauzer orqali yuborilişi mumkin edi.

func originServer(t *testing.T) (*httptest.Server, *Store, string) {
	t.Helper()
	home := testutil.TempDir(t)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	store := NewStore(filepath.Join(home, "bases.json"))
	ts := httptest.NewServer(NewServer(store, NewManager()).Routes())
	t.Cleanup(ts.Close)
	schema := filepath.Join(home, "schema")
	if err := os.MkdirAll(schema, 0o755); err != nil {
		t.Fatal(err)
	}
	return ts, store, schema
}

func originDo(t *testing.T, ts *httptest.Server, method, path, host string, hdr map[string]string, body any) (int, string, http.Header) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, err := http.NewRequest(method, ts.URL+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw), resp.Header
}

func TestLauncher_RefusesOtherSites(t *testing.T) {
	ts, store, schema := originServer(t)
	self := strings.TrimPrefix(ts.URL, "http://")
	base := map[string]any{"name": "B", "schema_dir": schema, "backend": "sqlite", "db": "b.db", "addr": "127.0.0.1:18099"}
	for _, c := range []struct {
		name string
		host string
		hdr  map[string]string
	}{
		{"boşqa sayt", "", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site", "Content-Type": "text/plain"}},
		{"eski brauzer", "", map[string]string{"Origin": "https://evil.example"}},
		{"sandbox sahifa", "", map[string]string{"Origin": "null"}},
		{"boşqa port", "", map[string]string{"Origin": "http://127.0.0.1:8081", "Sec-Fetch-Site": "same-site"}},
		{"DNS almaştiriş", "evil.example", map[string]string{"Origin": "http://evil.example", "Sec-Fetch-Site": "same-origin"}},
	} {
		for _, call := range []struct {
			method, path string
			body         any
		}{{"POST", "/api/bases", base}, {"POST", "/api/auth/setup", map[string]string{"password": "begona-parol"}}, {"POST", "/api/bases/x/start", nil}} {
			if code, body, _ := originDo(t, ts, call.method, call.path, c.host, c.hdr, call.body); code != http.StatusForbidden {
				t.Errorf("%s: %s %s = %d %s, kutilgan 403", c.name, call.method, call.path, code, body)
			}
		}
	}
	if list, err := store.Load(); err != nil || len(list) != 0 {
		t.Errorf("begona baza qöşildi: %v %v", list, err)
	}
	if cfg, err := loadAuthConfig(); err != nil || cfg != nil {
		t.Errorf("begona sayt parol qöydi: %v %v", cfg, err)
	}
	// DNS almaştirilganda öqiş ham yopiq: röyxatda baza yöllari va ulaniş satri bor.
	if code, _, _ := originDo(t, ts, "GET", "/api/bases", "evil.example", nil, nil); code != http.StatusForbidden {
		t.Errorf("begona nom bilan röyxat: %d", code)
	}
	// Launcher'ning öz sahifasi, manzil satri va brauzersiz dastur avvalgidek.
	for name, hdr := range map[string]map[string]string{
		"öz sahifasi": {"Origin": "http://" + self, "Sec-Fetch-Site": "same-origin"},
		"brauzersiz":  nil,
	} {
		base["name"], base["addr"] = name, "127.0.0.1:1"+map[string]string{"öz sahifasi": "8101", "brauzersiz": "8102"}[name]
		if code, body, _ := originDo(t, ts, "POST", "/api/bases", "", hdr, base); code != http.StatusCreated {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	for _, host := range []string{"localhost:9000", "[::1]:9000", "192.168.1.5:9000"} {
		if code, _, _ := originDo(t, ts, "GET", "/", host, map[string]string{"Sec-Fetch-Site": "none"}, nil); code != http.StatusOK {
			t.Errorf("%s: %d", host, code)
		}
	}
	// Launcher boşqa sayt içiga joylanmaydi: kuzatuvsiz bosilgan tugma öz sahifasidan yuborilgan bölardi.
	if _, _, h := originDo(t, ts, "GET", "/", "", nil, nil); h.Get("X-Frame-Options") == "" || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors") {
		t.Errorf("sahifani boşqa sayt içiga joylaş taqiqlanmagan: %v", h)
	}
}

func TestLauncher_HidesDSNPassword(t *testing.T) {
	ts, store, schema := originServer(t)
	for i, dsn := range []string{
		"host=db user=irmoq password=S3cret dbname=savdo sslmode=disable",
		"host=db user=irmoq password = 'S3 \\'cret' dbname=savdo",
		"postgres://irmoq:S3cret@db:5432/savdo?sslmode=disable",
		"postgres://db/savdo?user=irmoq&password=S3cret",
		"postgres://irmoq:S3@cret@db:5432/savdo",
		"postgres://db/savdo?user=irmoq&%70assword=S3cret&sslpassword=x%63ret",
		"host=db dbname=savdo\u00a0password\u2003=\u00a0S3cret application_name='a***b'",
		"host=db dbname=savdo password=S3cret password='yana cret'",
	} {
		name := string(rune('A' + i))
		in := map[string]any{"name": name, "schema_dir": schema, "backend": "postgres", "db": dsn, "addr": fmt.Sprint("127.0.0.1:", 18100+i)}
		code, body, _ := originDo(t, ts, "POST", "/api/bases", "", nil, in)
		if code != http.StatusCreated || strings.Contains(body, "cret") {
			t.Fatalf("%s: %d %s", dsn, code, body)
		}
		var added Base
		_ = json.Unmarshal([]byte(body), &added)
		if _, body, _ = originDo(t, ts, "GET", "/api/bases", "", nil, nil); strings.Contains(body, "cret") || !strings.Contains(added.DB, "savdo") {
			t.Errorf("röyxatda parol: %s", body)
		}
		// Forma yaşirilgan satrni özgartirmay qaytaradi: saqlangan parol qoladi.
		in["db"], in["lang"] = added.DB, "en"
		if code, body, _ := originDo(t, ts, "PUT", "/api/bases/"+added.ID, "", nil, in); code != http.StatusOK || strings.Contains(body, "cret") {
			t.Errorf("PUT: %d %s", code, body)
		}
		if b, _ := store.Get(added.ID); b.DB != dsn || b.Lang != "en" {
			t.Errorf("saqlangan satr buzildi: %q", b.DB)
		}
		// Satr özgargan, parol esa yulduzça: eski parol boşqa serverga yuborilmaydi, yulduzça ham parol bölib yozilmaydi.
		in["db"] = strings.Replace(added.DB, "db", "boshqa", 1)
		if code, body, _ := originDo(t, ts, "PUT", "/api/bases/"+added.ID, "", nil, in); code != http.StatusBadRequest {
			t.Errorf("parolsiz özgariş: %d %s", code, body)
		}
		if b, _ := store.Get(added.ID); b.DB != dsn {
			t.Errorf("rad etilgan özgariş yozildi: %q", b.DB)
		}
	}
	in := map[string]any{"name": "S", "schema_dir": schema, "backend": "sqlite", "db": `D:\baza\password=x.db`, "addr": "127.0.0.1:18150"}
	if _, body, _ := originDo(t, ts, "POST", "/api/bases", "", nil, in); !strings.Contains(body, "password=x.db") {
		t.Errorf("SQLite fayl yöli özgardi: %s", body)
	}
}

// Tahlil qilib bölmaydigan yoki paroli qaysiligi noaniq satr butunlay yaşiriladi; yulduzça esa faqat parol örnida rad etiladi (O142).
func TestBase_PublicAndKeep(t *testing.T) {
	pg := func(dsn string) Base { return Base{Backend: "postgres", DB: dsn} }
	for _, dsn := range []string{"postgres://u:12/cret@db/savdo", "postgres://u:12?cret@db/savdo", "postgres://u:x%zzcret@db/savdo", "postgres://u:a#cret@db/savdo",
		"postgres://db/savdo?password=a;cret", "postgres://db/savdo?password=a#cret", "host=db password='cret", "host=db cret"} {
		b := pg(dsn).public()
		if b.DB != secretMask {
			t.Errorf("%s: %q", dsn, b.DB)
		}
		if err := b.keepPassword(pg(dsn)); err != nil || b.DB != dsn {
			t.Errorf("%s: özgarmagan satr %q %v", dsn, b.DB, err)
		}
		b = pg(secretMask)
		if err := b.keepPassword(pg("host=boshqa")); err == nil {
			t.Errorf("%s: yulduzça satr bölib yozildi", dsn)
		}
	}
	for dsn, want := range map[string]string{
		"host=db password= dbname=a": "host=db password= ***", // lib/pq: böşliqdan keyingi söz - parol
		"host=db password=''":        "host=db password=''",
		"postgres://u:@db/a":         "postgres://u:@db/a",
		"postgres://u@db/a?x=b@c":    "postgres://u@db/a?x=b@c",
		"":                           "",
	} {
		if got := pg(dsn).public().DB; got != want {
			t.Errorf("%q: %q, kutilgan %q", dsn, got, want)
		}
	}
	saved := pg("host=db password=eski")
	for dsn, bad := range map[string]bool{
		"host=db application_name='a *** b'":          false,
		"host=db password=yangi application_name=***": false,
		"host=db password=*** dbname=b":               true,
		"host=db password=yangi password=***":         true,
		"host=db password=*** password=yangi":         true,
		"postgres://u:%2A%2A%2A@db/a":                 true,
		"postgres://u:yangi@db/a?password=***":        true,
	} {
		b := pg(dsn)
		if err := b.keepPassword(saved); (err != nil) != bad || b.DB != dsn {
			t.Errorf("%q: %v %q", dsn, err, b.DB)
		}
	}
}

// -addr da yozilgan nom bilan Launcher oçiladi, boşqa nom bilan yöq (O142).
func TestLauncher_ConfiguredHost(t *testing.T) {
	srv := NewServer(NewStore(filepath.Join(testutil.TempDir(t), "bases.json")), NewManager())
	srv.Addr = "launcher.firma.local:9000"
	for host, want := range map[string]int{"launcher.firma.local:9000": http.StatusOK, "evil.example:9000": http.StatusForbidden} {
		r := httptest.NewRequest("GET", "http://"+host+"/", nil)
		w := httptest.NewRecorder()
		srv.Routes().ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d, kutilgan %d", host, w.Code, want)
		}
	}
}
