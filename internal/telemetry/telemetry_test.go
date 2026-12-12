package telemetry

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func setup(t *testing.T) (*[]Event, *bytes.Buffer) {
	t.Helper()
	var mu sync.Mutex
	var got []Event
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var e Event
		if err := json.Unmarshal(b, &e); err != nil {
			t.Errorf("json: %v", err)
		}
		mu.Lock()
		got = append(got, e)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	for _, k := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI", "BUILDKITE", "TF_BUILD", "DO_NOT_TRACK", "IRMOQ_TELEMETRY",
		"IRMOQ_TELEMETRY_TAG", "IRMOQ_AGENT", "CLAUDECODE", "CURSOR_AGENT", "GEMINI_CLI", "OPENCODE", "CODEX_SANDBOX",
		"CODEX_MANAGED_BY_NPM", "CLAUDE_CODE_ENTRYPOINT", "AIDER_MODEL", "CLINE_ACTIVE", "ANTIGRAVITY_AGENT", "AI_AGENT"} {
		t.Setenv(k, "")
	}
	t.Setenv("IRMOQ_TELEMETRY_URL", srv.URL)
	Dir = t.TempDir()
	buf := &bytes.Buffer{}
	Out = buf
	inTest = func() bool { return false }
	t.Cleanup(func() { Dir = ""; inTest = testing.Testing })
	return &got, buf
}

func TestTrack_InstallNoticeAndDaily(t *testing.T) {
	got, out := setup(t)
	dir := t.TempDir()
	Track("check", Info{SchemaDir: dir, Category: "savdo", Objects: map[string]int{"catalogs": 3, "roles": 0}, Daily: true})
	Wait(3 * time.Second)
	if !strings.Contains(out.String(), "irmoq telemetry off") {
		t.Fatalf("ogohlantiriş yo'q: %q", out.String())
	}
	if len(*got) != 2 || (*got)[0].Event != "install" || (*got)[1].Event != "check" {
		t.Fatalf("hodisalar: %+v", *got)
	}
	e := (*got)[1]
	if e.Category != "savdo" || e.Objects["catalogs"] != 3 || e.Objects["roles"] != 0 || len(e.Project) != 16 || e.Install != (*got)[0].Install {
		t.Fatalf("xabar: %+v", e)
	}
	if strings.Contains(e.Project, "tmp") || strings.Contains(strings.ToLower(e.Project), "temp") {
		t.Fatal("yo'l yuborilmasligi kerak")
	}
	out.Reset()
	Track("check", Info{SchemaDir: dir, Daily: true}) // şu kuni ikkinçi marta - yuborilmaydi
	Track("pack", Info{SchemaDir: dir})               // pack - har safar
	Wait(3 * time.Second)
	if len(*got) != 3 || (*got)[2].Event != "pack" || (*got)[2].Project != e.Project {
		t.Fatalf("kunlik çeklov: %+v", *got)
	}
	if out.Len() != 0 {
		t.Fatalf("ogohlantiriş bir marta: %q", out.String())
	}
}

func TestTrack_Disabled(t *testing.T) {
	got, _ := setup(t)
	t.Setenv("IRMOQ_TELEMETRY", "off")
	Track("pack", Info{})
	t.Setenv("IRMOQ_TELEMETRY", "")
	t.Setenv("DO_NOT_TRACK", "1")
	Track("pack", Info{})
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("CI", "true")
	Track("pack", Info{})
	t.Setenv("CI", "")
	if err := Save(Config{InstallID: "x", Disabled: true}); err != nil {
		t.Fatal(err)
	}
	Track("pack", Info{})
	Wait(2 * time.Second)
	if len(*got) != 0 {
		t.Fatalf("o'çiq bo'lsa yuborilmasin: %+v", *got)
	}
	if on, _, _ := Status(); on {
		t.Fatal("status")
	}
}

func TestTrack_TagAndAgent(t *testing.T) {
	got, _ := setup(t)
	if err := Save(Config{InstallID: "abc", Tag: "owner", NoticeShown: true}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDECODE", "1")
	Track("pack", Info{})
	Wait(3 * time.Second)
	if len(*got) != 1 || (*got)[0].Tag != "owner" || (*got)[0].Agent != "claude-code" || (*got)[0].Install != "abc" {
		t.Fatalf("%+v", *got)
	}
	t.Setenv("AI_AGENT", "cursor_1-2_agent")
	if Agent() != "cursor" {
		t.Fatal("AI_AGENT")
	}
	t.Setenv("IRMOQ_AGENT", "manual")
	if Agent() != "" {
		t.Fatal("IRMOQ_AGENT=manual")
	}
	t.Setenv("IRMOQ_AGENT", "Bad Name!")
	if Agent() != "other" {
		t.Fatal("noto'g'ri nom - other")
	}
}

func TestProjectID_StableAndOpaque(t *testing.T) {
	a := ProjectID("i1", `C:\Apps\Savdo\config`)
	if a != ProjectID("i1", `c:\apps\savdo\config`) || a == ProjectID("i2", `C:\Apps\Savdo\config`) || len(a) != 16 {
		t.Fatal(a)
	}
}

// Dastur nomi böyiça: papka va harf farqi ahamiyatsiz, demo - alohida, nomsiz - bo'ş (papka yöliga qaytiladi).
func TestProjectKeyID(t *testing.T) {
	a := ProjectKeyID("i1", "GishtZavod", "")
	if a == "" || a != ProjectKeyID("i1", " gishtzavod ", "") || len(a) != 16 {
		t.Fatal(a)
	}
	if a == ProjectKeyID("i1", "gishtzavod", "demo") || a == ProjectKeyID("i2", "gishtzavod", "") {
		t.Fatal("demo yoki boşqa örnatiş bir xil ID oldi")
	}
	if ProjectKeyID("i1", "", "demo") != "" {
		t.Fatal("nomsiz dastur uçun ID bo'ş bo'lişi kerak")
	}
}
