package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/pack"
	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// B48d: Konfiguratorda "Dastur yig'ish" - faqat universal irmoq.exe rejimida (PackBase).
func TestConfigurator_Pack(t *testing.T) {
	// PackBase'siz (alohida irmoqapi) - 501.
	ts0, _ := testConfiguratorServer(t)
	if resp, _ := doJSON(t, http.MethodPost, ts0.URL+"/api/v1/configurator/pack", map[string]any{"out": "X.exe"}); resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("PackBase'siz: %d", resp.StatusCode)
	}
	_, meta := doJSON(t, http.MethodGet, ts0.URL+"/api/v1/metadata", nil)
	if meta["can_pack"] != false {
		t.Fatalf("can_pack: %v", meta["can_pack"])
	}

	tmp := testutil.TempDir(t)
	base := filepath.Join(tmp, "irmoq.exe")
	if err := os.WriteFile(base, []byte("sinov-asos-dastur"), 0o755); err != nil {
		t.Fatal(err)
	}
	ts, _ := testConfiguratorServerWith(t, func(s *Server) { s.PackBase = base })
	_, meta = doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if meta["can_pack"] != true {
		t.Fatalf("can_pack: %v", meta["can_pack"])
	}
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/pack", map[string]any{"out": "Demo", "lock": true})
	if resp.StatusCode != http.StatusOK || body["locked"] != true {
		t.Fatalf("pack: %d %v", resp.StatusCode, body)
	}
	out := body["path"].(string)
	if filepath.Dir(out) != filepath.Join(tmp, "dist") || !strings.HasSuffix(out, "Demo.exe") {
		t.Fatalf("natija yo'li: %s", out)
	}
	if _, info, ok, c, err := pack.Open(out); err != nil || !ok || !info.Locked {
		t.Fatalf("qadoq: %v %v %+v", ok, err, info)
	} else {
		c.Close()
	}
	for _, bad := range []string{"../x.exe", `C:\x.exe`, "a/b.exe", ""} {
		if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/pack", map[string]any{"out": bad}); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%q: %d", bad, resp.StatusCode)
		}
	}
}
